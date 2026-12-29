"""Check ordinal matching with small synthetic Toolkit and registry excerpts."""

import struct
import unittest

import os2_coverage as coverage


# Build the example independently from the parser constants. The OMF record
# length counts the checksum but excludes the type and size prefix.
PAGE_SIZE = 16
LENGTH_OFFSET = 1  # Byte after the record type.
LENGTH_WIDTH = 2  # Unsigned little-endian byte count.
HEADER_BYTES = LENGTH_OFFSET + LENGTH_WIDTH
ORDINAL_BYTES = 2  # DLL ordinal in an IMPDEF comment.
IMPDEF_PREFIX = b'\x00\xa0\x01\x01'  # Attributes, class, subtype, ordinal flag.
CHECKSUM_BYTES = 1


def fixture_library(entries):
    """Build a small OS/2 OMF fixture with a 16-byte page and zero checksums."""
    library = bytearray(PAGE_SIZE)

    for name, module, ordinal in entries:
        body = IMPDEF_PREFIX + bytes([len(name)]) + name + bytes([len(module)]) + module
        body += ordinal.to_bytes(ORDINAL_BYTES, 'little') + b'\x00'
        library += struct.pack('<BH', 0x88, len(body)) + body
        library += b'\x8a\x02\x00\x00\x00'  # MODEND.
        library += bytes(-len(library) % PAGE_SIZE)

    library += b'\xf1\x01\x00\x00'  # LIBEND immediately before the dictionary.
    struct.pack_into('<BHI', library, 0, 0xf0, PAGE_SIZE - HEADER_BYTES, len(library))

    return bytes(library)


class ToolkitTests(unittest.TestCase):
    """Exercise the audit without requiring an IBM Toolkit installation."""

    def test_flat_slots(self):
        """Ignore 16-bit and private slots and keep similarly named modules separate."""
        source = """
            /* PMWIN */
            #define ORD_WINCREATEWINDOW 6
            #define ORD_WIN32COPYRECT 710
            #define ORD_WIN32PRIVATE 711
            /* PMSTDDLG */
            #define ORD_WINFILEDLG 4
            /* PMGPI */
            #define ORD_GPI32DELETEELEMENTSBETWEENLABE 374
            /* OTHER */
            #define ORD_WIN32COPYRECT 710
        """
        declarations = """
            BOOL APIENTRY
                WinCopyRect(HAB hab, PRECTL target, PRECTL source);
            /* BOOL APIENTRY WinPrivate(void); */
            HWND APIENTRY WinFileDlg(HWND parent, HWND owner, PFILEDLG dialog);
            BOOL APIENTRY GpiDeleteElementsBetweenLabels(HPS ps, LONG first, LONG last);
        """
        catalog = """
            win := c.module("PMWIN")
            win.add(710, "WinCopyRect", (*Machine).winCopyRect)
            // win.add(711, "WinPrivate", (*Machine).winPrivate)
            files := c.module("PMCTLS")
            slot := files.add(4, "WrongAPI", (*Machine).other)
        """

        rows = coverage.compare(coverage.toolkit(source), [declarations], coverage.registry(catalog))

        self.assertEqual(list(rows), [
            ('PMCTLS', 4, 'WinFileDlg', 'WrongAPI', 'conflict'),
            ('PMGPI', 374, 'GpiDeleteElementsBetweenLabels', '', 'missing'),
            ('PMWIN', 710, 'WinCopyRect', 'WinCopyRect', 'mapped'),
            ('PMWIN', 711, 'WINPRIVATE', '', 'unconfirmed'),
        ])

    def test_reject_incomplete_or_duplicate_catalog(self):
        """A future change in Go syntax must not make known slots silently disappear."""
        module = 'win := c.module("PMWIN")'
        call = 'win.add(710, "WinCopyRect", (*Machine).winCopyRect)'

        for last in (call, 'win.add(newOrdinal, "Other", (*Machine).other)'):
            with self.subTest(last=last), self.assertRaises(ValueError):
                coverage.registry('\n'.join((module, call, last)))

    def test_verified_imports(self):
        """Keep one flat API per slot and ignore old aliases and ambiguous names."""
        library = fixture_library([
            (b'Win32CopyRect', b'pmwin', 710),
            (b'WINCOPYRECT', b'PMWIN', 6),
            (b'WinStoreWindowPos', b'PMWP', 207),
            (b'WINSTOREWINDOWPOS', b'PMWP', 207),
            (b'mciSendString', b'mdm', 2),
            (b'Unknown', b'EXTRA', 1),
            (b'Unknown', b'ALIAS', 2),
        ])
        headers = ['BOOL APIENTRY WinCopyRect(); BOOL APIENTRY WinStoreWindowPos();',
                   'ULONG APIENTRY mciSendString(); BOOL APIENTRY Unknown();']
        original = [('PMWIN', 710, 'WINCOPYRECT')]

        result = list(coverage.verified_slots(original, headers, [library]))

        self.assertCountEqual(result, original + [
            ('PMWP', 207, 'WINSTOREWINDOWPOS'),
            ('MDM', 2, 'MCISENDSTRING'),
        ])

        with self.assertRaisesRegex(ValueError, 'PMWIN.711'):
            list(coverage.verified_slots([('PMWIN', 711, 'WINCOPYRECT')], headers, [library]))

    def test_library_boundaries(self):
        """Reject a truncated table, bad record length, checksum or IMPDEF name."""
        sample = fixture_library([(b'WinRestoreWindowPos', b'PMWP', 208)])
        record = PAGE_SIZE  # First module follows the library header.
        length_byte = record + LENGTH_OFFSET
        body = record + HEADER_BYTES
        first_name = body + len(IMPDEF_PREFIX)
        length = int.from_bytes(sample[length_byte:body], 'little')
        checksum = body + length - CHECKSUM_BYTES

        for offset, value in [(length_byte, 0xff), (first_name, 0xff), (checksum, 1)]:
            damaged = bytearray(sample)
            damaged[offset] = value

            with self.subTest(offset=offset), self.assertRaises(ValueError):
                list(coverage.ordinal_imports(bytes(damaged)))

        with self.assertRaises(ValueError):
            list(coverage.ordinal_imports(sample[:-1]))

    def test_distinct_ordinals(self):
        """Duplicate slots in one header section must not inflate either total."""
        item = ('PMWIN', 710, 'WINCOPYRECT')

        with self.assertRaises(ValueError):
            list(coverage.compare([item, item], [], {}))


if __name__ == '__main__':
    unittest.main()
