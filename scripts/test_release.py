"""Exercise the privacy checks with synthetic inputs, without a private application kit."""

import base64
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import package
from offline import OPTIONAL_DOWNLOADS, offline_page
from release_checks import (
    ARCHIVES, DESKTOP_APPS, OFFLINE_PREFIX, PUBLIC_MANIFEST,
    check_archive, check_binary, check_offline, check_source_name,
)


class ReleaseChecks(unittest.TestCase):
    """Keep the public archive, demo and upload directory independent of the build host."""

    def test_profiles(self):
        """Reject absolute paths in diagnostics and debug data without echoing the path."""
        windows = '\\'.join(('D:', 'Users', 'example', 'build', 'sample.c'))
        unix = '/'.join(('', 'home', 'example', 'project', 'cc'))
        mac = '/'.join(('', 'Users', 'example', 'build', 'main.go'))

        for path in (windows, windows.replace('\\', '\\\\'), unix, mac):
            for encoding in ('utf-8', 'utf-16-le', 'utf-16-be'):
                with self.subTest(path=path, encoding=encoding):
                    with self.assertRaises(ValueError) as caught:
                        check_binary('app', path.encode(encoding))

                    self.assertNotIn('example', str(caught.exception))

        check_binary('app', b'qemu/accel/tcg/translate-all.c\0')

    def test_source_tree(self):
        """Keep only the listed guest archives, icons, sample images and Pascal assets."""
        for name in (
            *ARCHIVES,
            'apps/README.md',
            'apps/JULIA.BMP',
            'apps/SPIRAL.BMP',
            'web/demos/pascal/COAST.EXE',
            'web/pascal/vp21b279.zip',
        ):
            check_source_name(name)

        for name in (
            'apps/other.bmp',
            'apps/other.zip',
            'apps/vp21-local.zip',
            'apps/sysb095d.zip',
            'apps/pmvos2e_323.exe',
            'demo/LOCAL/vp',
            'demo/WarpSans.bin',
            'desktop/.env.local',
            'trial.exe',
            'private/notes.txt',
            'image.vdi',
            'keys/host.pem',
            'data/../note.txt',
        ):
            with self.subTest(name=name), self.assertRaises(ValueError):
                check_source_name(name)

    def test_originals(self):
        """Require every published archive and reject a one-byte change to any ZIP."""
        self.assertEqual(set(DESKTOP_APPS), {'bitmapViewer', 'fileBrowser', 'editor', 'mixomat'})
        files = package.bundled_files()

        for name in ARCHIVES:
            with self.subTest(name=name):
                data = files[name].read_bytes()

                with self.assertRaises(ValueError):
                    check_archive(name, data[:-1] + bytes([data[-1] ^ 1]))

    def test_optional_downloads(self):
        """Keep archive access on the desktop and reject extra download origins."""
        web = package.ROOT / 'web'
        page = offline_page(web / 'index.html', '')

        self.assertIn('connect-src ' + ' '.join(OPTIONAL_DOWNLOADS) + ';', page)

        for file in ('session.html', 'playground/index.html'):
            self.assertIn("connect-src 'none';", offline_page(web / file))

        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'index.html'
            source = (web / 'index.html').read_text(encoding='utf-8')

            for url in OPTIONAL_DOWNLOADS:
                with self.subTest(url=url):
                    path.write_text(source.replace(url, url + ' https://example.invalid'), encoding='utf-8')

                    with self.assertRaises(ValueError):
                        offline_page(path, '')

    def test_offline_manifest(self):
        """Reject a private launcher, local compiler kit or changed VP distribution."""
        key = 'demos/index.json'
        assets = {key: base64.b64encode(json.dumps(PUBLIC_MANIFEST).encode()).decode('ascii')}

        for name in DESKTOP_APPS.values():
            data = (package.ROOT / package.DESKTOP_FILES[name]).read_bytes()
            assets[name] = base64.b64encode(data).decode('ascii')

        expected = set(assets)
        demo = dict(session='', preview='', worker='', files=assets, ide=False)

        def encoded():
            """Encode the same assignment as the standalone file generator."""
            return (OFFLINE_PREFIX + json.dumps(demo) + ';\n').encode('utf-8')

        check_offline(encoded(), expected)
        sample = DESKTOP_APPS['editor']
        original = assets.pop(sample)

        with self.assertRaises(ValueError):
            check_offline(encoded(), set(assets))

        assets[sample] = ''

        with self.assertRaises(ValueError):
            check_offline(encoded(), expected)

        assets[sample] = original
        demo['ide'] = True

        with self.assertRaises(ValueError):
            check_offline(encoded(), expected)

        demo['ide'] = False
        assets['local/vp'] = ''

        with self.assertRaises(ValueError):
            check_offline(encoded(), expected)

        del assets['local/vp']
        assets['pascal/vp21b279.zip'] = ''

        with self.assertRaises(ValueError):
            check_offline(encoded(), set(assets))

        del assets['pascal/vp21b279.zip']
        for manifest in (b'{}', b'{"editor":true}', b'{"sysbench":true}'):
            assets[key] = base64.b64encode(manifest).decode('ascii')

            with self.assertRaises(ValueError):
                check_offline(encoded(), expected)

    def test_upload_directory(self):
        """A stale private archive must stop a build before the upload step."""
        with tempfile.TemporaryDirectory() as temp, patch.object(package, 'PACKAGES', Path(temp)):
            (Path(temp) / 'SHA256SUMS').touch()
            package.check_package_directory(True)
            (Path(temp) / 'pm-anywhere-windows-amd64.zip').touch()
            package.check_package_directory(False)

            with self.assertRaises(ValueError):
                package.check_package_directory(True)

            (Path(temp) / 'private.zip').touch()

            with self.assertRaises(ValueError):
                package.check_package_directory(False)
