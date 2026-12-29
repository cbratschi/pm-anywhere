"""Compare IBM's 32-bit OS/2 Toolkit declarations with the flat LX registry."""

import argparse
import collections
import csv
import pathlib
import re
import struct
import sys


ROOT = pathlib.Path(__file__).resolve().parent.parent
CATALOG = ROOT / 'runtime' / 'ordinals.go'
HEADERS = ('bsedos.h', 'pmdev.h', 'pmgpi.h', 'pmhelp.h',
           'pmsei.h', 'pmshl.h', 'pmstddlg.h', 'pmwin.h')

# bseord.h mixes 16-bit and 32-bit exports. The five PMSTDDLG functions
# are flat PMCTLS entry points even though their names omit the 32 marker.
MODULES = frozenset(('DOSCALLS', 'HELPMGR', 'MSG', 'NLS', 'PMDRAG', 'PMGPI',
                     'PMSHAPI', 'PMSTDDLG', 'PMWIN', 'QUECALLS', 'SESMGR'))
SECTION = re.compile(r'/\* ([A-Z0-9_]+) \*/')
ORDINAL = re.compile(r'#define\s+ORD_(\w+)\s+(\d+)\b')
FLAT = re.compile(r'([A-Z]+)32([A-Z]\w*)')
COMMENT = re.compile(r'/\*.*?\*/|//[^\n]*', re.DOTALL)
DECLARATION = re.compile(r'\b(?:APIENTRY|EXPENTRY)\s+([A-Za-z]\w*)\s*\(')
MODULE = re.compile(r'(\w+)\s*:=\s*c\.module\("(\w+)"\)')
EXPORT = re.compile(r'(\w+)\.add\(\s*(\d+),\s*"(\w+)",')

# The Toolkit shortens these identifiers. Never match arbitrary prefixes.
LONG_NAMES = {
    'DOSSETSIGNALEXCEPTIONFOC': 'DOSSETSIGNALEXCEPTIONFOCUS',
    'DOSACKNOWLEDGESIGNALEXC': 'DOSACKNOWLEDGESIGNALEXCEPTION',
    'GPIDELETEELEMENTSBETWEENLABE': 'GPIDELETEELEMENTSBETWEENLABELS',
    'GPIQUERYSEGMENTTRANSFORMMATR': 'GPIQUERYSEGMENTTRANSFORMMATRIX',
    'GPIQUERYVIEWINGTRANSFORMMATR': 'GPIQUERYVIEWINGTRANSFORMMATRIX',
}


# IBM OS/2 OMF library record types and byte layout. The total length of
# LIBHDR defines a page. Each module after MODEND starts on a page boundary.
LIBHDR = 0xf0
LIBEND = 0xf1
COMENT = 0x88
MODEND = (0x8a, 0x8b)
RECORD_HEADER = struct.Struct('<BH')  # Record type and byte count, including the checksum.
DICTIONARY = struct.Struct('<I')  # Absolute file offset in LIBHDR.
ORDINAL_WORD = struct.Struct('<H')  # DLL ordinals are unsigned 16-bit values.
NAME_LENGTH_BYTES = 1  # OMF symbol and module names use a one-byte count.
CHECKSUM_BYTES = 1
NO_CHECKSUM = 0
CHECKSUM_MASK = 0xff  # Sum all record bytes modulo 256.
COMMENT_FLAGS_BYTES = 1  # The comment attributes precede the class and subtype.
IMPORT_BY_ORDINAL = bytes((0xa0, 0x01, 0x01))  # OMF extension, IMPDEF, ordinal flag.

# Use the 32-bit toolkit import libraries only. Exact public spellings from
# the prototypes distinguish flat functions from older uppercase aliases.
IMPORT_LIBRARIES = ('os2386.lib', 'mmpm2.lib')
IMPORT_HEADERS = ('dive.h', 'mciapi.h', 'mcios2.h', 'mmio.h', 'pmspl.h', 'pmwp.h')


def counted_name(data):
    """Split an ASCII OMF length-prefixed name from the remaining record."""
    if not data or not data[0] or data[0] >= len(data):
        raise ValueError('Invalid import name length')

    end = NAME_LENGTH_BYTES + data[0]

    return data[NAME_LENGTH_BYTES:end].decode('ascii'), data[end:]


def ordinal_imports(data):
    """Yield the public symbol, DLL and ordinal from each IMPDEF without linking code."""
    if len(data) < RECORD_HEADER.size + DICTIONARY.size:
        raise ValueError('Truncated OMF library header')

    kind, length = RECORD_HEADER.unpack_from(data)
    page = RECORD_HEADER.size + length
    limit, = DICTIONARY.unpack_from(data, RECORD_HEADER.size)

    if kind != LIBHDR or length < DICTIONARY.size or not page < limit <= len(data):
        raise ValueError('Invalid OMF library header')

    position = page

    while position + RECORD_HEADER.size <= limit:
        kind, length = RECORD_HEADER.unpack_from(data, position)

        if kind == LIBEND:
            if position + RECORD_HEADER.size + length != limit:
                raise ValueError('Invalid OMF end marker')

            return

        start = position + RECORD_HEADER.size
        end = start + length

        if length < CHECKSUM_BYTES or end > limit:
            raise ValueError('OMF record overlaps the dictionary')

        checksum = data[end - CHECKSUM_BYTES]

        if checksum != NO_CHECKSUM and sum(data[position:end]) & CHECKSUM_MASK:
            raise ValueError('Invalid OMF record checksum')

        if kind == COMENT:
            body = data[start + COMMENT_FLAGS_BYTES:end - CHECKSUM_BYTES]

            if body.startswith(IMPORT_BY_ORDINAL):
                name, body = counted_name(body[len(IMPORT_BY_ORDINAL):])
                module, body = counted_name(body)

                if len(body) != ORDINAL_WORD.size:
                    raise ValueError('Invalid IMPDEF ordinal')

                ordinal, = ORDINAL_WORD.unpack(body)

                yield name, module.upper(), ordinal

        position = end

        if kind in MODEND:
            position += -position % page

    raise ValueError('Missing OMF library end marker')


def verified_slots(slots, headers, libraries):
    """Cross-check the published ordinal list and add unambiguous flat declarations."""
    names = collections.defaultdict(set)

    for data in libraries:
        for name, module, number in ordinal_imports(data):
            names[module, number].add(name)

    assigned = set()
    symbols = set()

    for module, number, symbol in slots:
        key = (module, number)
        aliases = {name.upper() for name in names[key]}

        for name in names[key]:
            flat = FLAT.fullmatch(name.upper())

            if flat:
                aliases.add(''.join(flat.groups()))

        if symbol not in aliases:
            raise ValueError(f'No matching import for {module}.{number} {symbol}')

        assigned.add(key)
        symbols.add(symbol)

        yield module, number, symbol

    declared = set()

    for source in headers:
        declared.update(DECLARATION.findall(COMMENT.sub(' ', source)))

    candidates = collections.defaultdict(set)

    for key, aliases in names.items():
        if key in assigned:
            continue

        matches = aliases & declared

        if len(matches) == 1:
            symbol = next(iter(matches)).upper()

            if symbol not in symbols:
                candidates[symbol].add(key)

    for symbol, locations in candidates.items():
        if len(locations) == 1:
            module, number = next(iter(locations))

            yield module, number, symbol


def registry(source):
    """Read module bindings and verify every add call has a literal name and ordinal."""
    code = COMMENT.sub(' ', source)
    modules = dict(MODULE.findall(code))
    entries = {}

    for variable, number, name in EXPORT.findall(code):
        key = (modules[variable], int(number))

        if key in entries:
            raise ValueError(f'Duplicate export {key}')

        entries[key] = name

    if not entries or len(entries) != len(re.findall(r'\.add\s*\(', code)):
        raise ValueError('Check the export declarations in runtime/ordinals.go')

    return entries


def toolkit(source):
    """Read published flat slots by module, excluding 16-bit aliases and ranges."""
    section = ''

    for line in source.splitlines():
        heading = SECTION.fullmatch(line.strip())

        if heading:
            section = heading.group(1)
            continue

        match = ORDINAL.match(line.strip())

        if not match or section not in MODULES:
            continue

        symbol, number = match.groups()
        flat = FLAT.fullmatch(symbol)

        if section == 'PMSTDDLG':
            yield 'PMCTLS', int(number), symbol
        elif flat:
            name = ''.join(flat.groups())

            yield section, int(number), LONG_NAMES.get(name, name)


def compare(slots, headers, exports):
    """Keep undeclared ordinals and conflicting names out of the coverage counts."""
    declarations = {}

    for text in headers:
        for name in DECLARATION.findall(COMMENT.sub(' ', text)):
            declarations[name.upper()] = name

    seen = set()

    for module, ordinal, symbol in sorted(slots):
        key = (module, ordinal)

        if key in seen:
            raise ValueError(f'Duplicate Toolkit ordinal {key}')

        seen.add(key)
        name = declarations.get(symbol)
        handler = exports.get(key, '')

        if not name:
            status = 'unconfirmed'
        elif not handler:
            status = 'missing'
        elif handler.upper() == symbol:
            status = 'mapped'
        else:
            status = 'conflict'

        yield module, ordinal, name or symbol, handler, status


def main():
    """Report names and ordinals without loading headers into a compiler or running guests."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('headers', type=pathlib.Path, help='OS/2 Toolkit 4.5 H directory')
    parser.add_argument('--csv', action='store_true', help='list every slot and its status')
    parser.add_argument('--libraries', type=pathlib.Path,
                        help='cross-check and expand the survey using the Toolkit 4.5 LIB directory')
    args = parser.parse_args()

    try:
        exports = registry(CATALOG.read_text(encoding='utf-8'))
        slots = toolkit((args.headers / 'bseord.h').read_text(encoding='latin-1'))
        filenames = HEADERS + IMPORT_HEADERS if args.libraries else HEADERS
        headers = [(args.headers / name).read_text(encoding='latin-1') for name in filenames]

        if args.libraries:
            libraries = ((args.libraries / name).read_bytes() for name in IMPORT_LIBRARIES)
            slots = verified_slots(slots, headers, libraries)

        rows = list(compare(slots, headers, exports))
    except (OSError, KeyError, ValueError) as error:
        parser.error(str(error))

    if not rows or not any(row[-1] == 'mapped' for row in rows):
        parser.error('No matching flat APIs. Check the Toolkit version and header directory.')

    counts = collections.defaultdict(collections.Counter)

    for module, _, _, _, status in rows:
        counts[module][status] += 1
        counts['Total'][status] += 1

    if args.csv:
        writer = csv.writer(sys.stdout, lineterminator='\n')
        writer.writerow(('module', 'ordinal', 'toolkit', 'runtime', 'status'))
        writer.writerows(rows)
    else:
        print('Module      Mapped   Missing  Conflict  Unconfirmed')

        for module, count in sorted(counts.items()):
            print(f"{module:<10} {count['mapped']:>7} {count['missing']:>9} "
                  f"{count['conflict']:>9} {count['unconfirmed']:>12}")

    return int(bool(counts['Total']['conflict']))


if __name__ == '__main__':
    sys.exit(main())
