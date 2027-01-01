"""Check Mac packaging on any host, without a signing identity or uploads."""

import io
import json
import plistlib
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import macos
import macos_dmg


class MacPackageChecks(unittest.TestCase):
    """Verify archive handling, app structure and the hardened signing order."""

    def setUp(self):
        """Keep each synthetic package, signature and Finder layout isolated."""
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.package = self.root / 'package'
        self.app = self.root / 'PM Anywhere.app'

    def test_archive(self):
        """A different hash, link, duplicate or non-canonical name stops unpacking."""
        archive = self.root / 'host.tar.gz'
        payload = b'example'

        for name in ('regular', 'link', 'PM', '../escape', '/absolute', 'foo/../bar', 'a\\b', 'a:b'):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as output:
                with tarfile.open(archive, 'w:gz') as writer:
                    tool = tarfile.TarInfo('pm')
                    tool.size = len(payload)
                    writer.addfile(tool, io.BytesIO(payload))
                    entry = tarfile.TarInfo(name)

                    if name == 'link':
                        entry.type = tarfile.SYMTYPE
                        entry.linkname = 'pm'

                    writer.addfile(entry)

                folder = Path(output) / 'contents'

                with self.assertRaisesRegex(ValueError, 'SHA-256'):
                    macos.unpack(archive, 'unexpected', folder)

                self.assertFalse(folder.exists())
                digest = macos.sha256(archive)

                if name == 'regular':
                    macos.unpack(archive, digest, folder)
                    self.assertEqual((folder / 'pm').read_bytes(), payload)
                else:
                    with self.assertRaisesRegex(ValueError, 'entry'):
                        macos.unpack(archive, digest, folder)

    def test_stale_tools(self):
        """Do not sign obsolete helpers or an embedded website from a previous release."""
        for name in ('pmweb', 'vpc', 'web/source', 'web/vendor', 'stray.wasm'):
            with self.subTest(name=name):
                file = self.package / name
                file.parent.mkdir(parents=True, exist_ok=True)
                file.touch()

                with self.assertRaisesRegex(ValueError, 'developer tools'):
                    macos.check_input(self.package)

                file.unlink()

    def prepare_app(self):
        """Supply one launcher, five libraries and a representative resource."""
        private = self.package / 'lib/pm-anywhere'
        private.mkdir(parents=True)
        (private / 'unicorn-build.json').write_text('{}', encoding='utf-8')
        (self.package / 'README.md').write_bytes(b'guide')

        (self.package / 'pm').write_bytes(b'executable')

        for name in macos.FRAMEWORKS:
            (private / name).write_bytes(b'library')

        macos.layout(self.package, self.app, '1.4', 17)

        return self.app / 'Contents'

    def test_layout(self):
        """The app root exposes one default executable and keeps code out of Resources."""
        contents = self.prepare_app()
        info = plistlib.loads((contents / 'Info.plist').read_bytes())
        resources = contents / 'Resources'
        libraries = {file.name for file in (contents / 'Frameworks').iterdir()}

        self.assertEqual(info['CFBundleExecutable'], 'pm')
        self.assertEqual(info['CFBundleDisplayName'], 'PM Anywhere')
        self.assertEqual(info['CFBundleShortVersionString'], '1.4')
        self.assertEqual(info['CFBundleVersion'], '17')
        self.assertEqual(info['LSMinimumSystemVersion'], '26.0')
        self.assertEqual({file.name for file in (contents / 'MacOS').iterdir()}, {'pm'})
        self.assertEqual(libraries, {
            'libunicorn.2.dylib', 'libtcl9.0.dylib', 'libtcl9tk9.0.dylib',
            'libtommath.1.dylib', 'libz.1.dylib',
        })
        self.assertEqual((resources / 'README.md').read_bytes(), b'guide')
        self.assertFalse(list(resources.rglob('*.dylib')))

        view = macos_dmg.layout(self.app, self.root / 'background.png')
        self.assertEqual(view['files'], [str(self.app)])
        self.assertEqual(view['symlinks'], {'Applications': '/Applications'})
        self.assertLess(view['icon_locations'][self.app.name][0], view['icon_locations']['Applications'][0])

    def test_signing(self):
        """Rehash signed Unicorn and grant JIT only to the emulator host."""
        contents = self.prepare_app()
        engine = contents / 'Frameworks/libunicorn.2.dylib'
        identity = 'Developer ID Application: Example'
        calls = []

        def record(command, *, check):
            """Simulate the signature changing the library before sealing its hash."""
            self.assertTrue(check)

            if '--sign' in command:
                calls.append(command)

                if command[-1] == engine:
                    engine.write_bytes(b'signed library')

        with patch.object(macos.subprocess, 'run', side_effect=record):
            with self.assertRaises(ValueError):
                macos.sign(self.app, '-', self.root)

            macos.sign(self.app, identity, self.root)

        self.assertEqual([call[-1].name for call in calls], [
            *sorted(macos.FRAMEWORKS), 'PM Anywhere.app',
        ])

        for call in calls:
            self.assertEqual(call[call.index('--sign') + 1], identity)
            self.assertEqual(call[call.index('--options') + 1], 'runtime')
            self.assertIn('--timestamp', call)
            self.assertNotIn('--deep', call)
            self.assertEqual('--entitlements' in call, call[-1].name == 'PM Anywhere.app')

        rights = plistlib.loads((self.root / 'jit.plist').read_bytes())
        record = json.loads((contents / 'Resources/lib/pm-anywhere/unicorn-build.json').read_bytes())

        self.assertEqual(rights, {'com.apple.security.cs.allow-jit': True})
        self.assertEqual(record['library_sha256'], macos.sha256(engine))
