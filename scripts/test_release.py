"""Exercise the privacy checks with synthetic inputs, without a private application kit."""

import base64
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import native_cpu
import package
import unix_runtime
from offline import OPTIONAL_DOWNLOADS, offline_page
from release_checks import (
    ARCHIVES, DESKTOP_APPS, OFFLINE_PREFIX, PUBLIC_MANIFEST,
    check_archive, check_binary, check_offline, check_source_name,
)


class ReleaseChecks(unittest.TestCase):
    """Keep the public archive, demo and upload directory independent of the build host."""

    def test_windows_entry_points(self):
        """Ship a single native program, with working command shortcuts."""
        executables = {name for name in package.WINDOWS if name.endswith('.exe')}

        self.assertEqual(executables, {'PMAnywhere.exe'})
        self.assertTrue({'pm', 'CommandPrompt', 'BitmapViewer', 'Controls', 'VirtualPascal'} <= set(package.LAUNCHERS))

        for name in package.LAUNCHERS:
            with self.subTest(launcher=name):
                script = (package.ROOT / 'examples' / f'{name}.cmd').read_bytes()

                self.assertNotIn(b'\n', script.replace(b'\r\n', b''))
                self.assertNotRegex(script.lower(), rb'\\(?:pm|vpide|vpc)\.exe\b')

        for name, mode in {
            'pm': '-console',
            'CommandPrompt': '-cmd',
            'BitmapViewer': '-bitmap',
            'VirtualPascal': '-vpc',
            'VPAfterglow': '-vpc',
        }.items():
            script = (package.ROOT / 'examples' / f'{name}.cmd').read_text()

            self.assertIn('PMAnywhere.exe', script)
            self.assertIn(mode, script)

    def test_hosted_build_links(self):
        """Changing only a dependency must invalidate every page's script URLs."""
        pages = {
            'index.html': '<script src="transport.js"></script><a href="https://example.org/">Web</a>',
            'session.html': '<script src="menus.js"></script><link href="style.css">',
            'playground/index.html': '<script src="../transport.js"></script>',
            'style.css': "@import 'dialog.css';",
            'dialog.css': 'body {}',
            'transport.js': 'function transport() {}',
        }

        def build(directory, menu):
            """Stage a private copy and extract its common revision from the root script."""
            files = {}

            for name, content in (pages | {'menus.js': menu}).items():
                path = Path(directory) / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(content, encoding='utf-8')
                files[name] = path

            package.version_site(files)

            data = {name: path.read_text(encoding='utf-8') for name, path in files.items()}
            revision = data['index.html'].split('?build=')[1].split('"')[0]

            self.assertTrue(revision)
            self.assertIn(f'menus.js?build={revision}"', data['session.html'])
            self.assertIn(f'style.css?build={revision}"', data['session.html'])
            self.assertIn(f"dialog.css?build={revision}'", data['style.css'])
            self.assertIn(f'../transport.js?build={revision}"', data['playground/index.html'])
            self.assertIn('href="https://example.org/"', data['index.html'])
            self.assertEqual(data['menus.js'], menu)

            return revision

        with tempfile.TemporaryDirectory() as directory:
            original = build(directory, '')

            self.assertEqual(original, build(directory, ''))
            self.assertNotEqual(original, build(directory, 'function discardInput() {}'))

    def test_native_engine(self):
        """Catch stale binaries, archives, patches and recipes before an upload."""
        target = 'linux-amd64'
        name = 'libunicorn.so.2'

        # Minimal ELF64 identification and an x86-64 shared object header.
        data = bytes.fromhex('7f454c46 02010100 00000000 00000000 03003e00')

        with tempfile.TemporaryDirectory() as temp:
            folder = Path(temp)
            library = folder / name
            record = folder / native_cpu.RECORD
            library.write_bytes(data)

            build = {
                'target': target,
                'library': name,
                'version': native_cpu.VERSION,
                'source_sha256': native_cpu.SOURCE['sha256'],
                'patch_sha256': package.digest(native_cpu.PATCH),
                'recipe_sha256': package.digest(native_cpu.RECIPE),
                'library_sha256': package.digest(library),
            }

            record.write_text(json.dumps(build), encoding='utf-8')

            self.assertEqual(native_cpu.native_cpu(target, folder), {name: library, record.name: record})

            for key in build:
                with self.subTest(key=key), self.assertRaises(ValueError):
                    record.write_text(json.dumps(build | {key: 'stale'}), encoding='utf-8')
                    native_cpu.native_cpu(target, folder)

            record.write_text(json.dumps(build), encoding='utf-8')
            library.write_bytes(data + b'changed')

            with self.assertRaises(ValueError):
                native_cpu.native_cpu(target, folder)

    def test_native_architectures(self):
        """An incorrect cross compiler must not produce a mislabeled release."""
        # Each fixture contains just the header bytes needed to identify the host.
        pe = b'MZ'.ljust(60, b'\0') + bytes.fromhex('40000000 50450000 6486')
        headers = {
            'windows-amd64': pe,
            'linux-amd64': bytes.fromhex('7f454c46 02010100 00000000 00000000 03003e00'),
            'linux-arm64': bytes.fromhex('7f454c46 02010100 00000000 00000000 0300b700'),
            'darwin-amd64': bytes.fromhex('cffaedfe 07000001'),
            'darwin-arm64': bytes.fromhex('cffaedfe 0c000001'),
        }

        for target in headers:
            for actual, data in headers.items():
                with self.subTest(target=target, actual=actual):
                    self.assertEqual(native_cpu.matches_host(target, data), target == actual)
                    self.assertEqual(native_cpu.matches_host(target, data, executable=True), target == actual)

    def test_native_launchers(self):
        """Verify each launcher header before creating an Apple silicon tarball."""
        target = 'darwin-arm64'
        apple = bytes.fromhex('cffaedfe 0c000001')
        intel = bytes.fromhex('cffaedfe 07000001')

        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            host = root / 'hosts' / target
            host.mkdir(parents=True)
            tools = [host / 'pm']

            for tool in tools:
                tool.write_bytes(apple)

            with (
                patch.multiple(package, BUILD=root, PACKAGES=root),
                patch.object(package, 'native_cpu', return_value={}),
                patch.object(package, 'runtime_files', return_value={}),
            ):
                archive = package.make_unix(target, {})

                self.assertEqual(archive.name, 'pm-anywhere-macos-arm64.tar.gz')
                self.assertTrue(archive.is_file())

                for tool in tools:
                    tool.write_bytes(intel)

                    with self.subTest(name=tool.name), self.assertRaises(ValueError):
                        package.make_unix(target, {})

                    tool.write_bytes(apple)

                # Windows runners may lack permission to create a symlink.
                original = Path.is_symlink

                def linked(path):
                    """Simulate a symlink to a matching binary omitted from the tarball."""
                    return path == tools[0] or original(path)

                with patch.object(Path, 'is_symlink', linked), self.assertRaises(ValueError):
                    package.make_unix(target, {})

    def test_linux_launcher_headers(self):
        """Accept both Go ELF executable formats without relaxing library checks."""
        # Linux Go builds emit ET_EXEC or ET_DYN for position-independent code.
        ident = bytes.fromhex('7f454c46 02010100 00000000 00000000')
        fixed = ident + bytes.fromhex('02003e00')
        position_independent = ident + bytes.fromhex('03003e00')

        self.assertFalse(native_cpu.matches_host('linux-amd64', fixed))

        for header in (fixed, position_independent):
            self.assertTrue(native_cpu.matches_host('linux-amd64', header, executable=True))
            self.assertFalse(native_cpu.matches_host('linux-arm64', header, executable=True))

    def test_unix_libraries(self):
        """Keep stock CPU wheels out of the Tcl/Tk dependency set."""
        dependencies = json.loads(unix_runtime.LOCK.read_text(encoding='utf-8'))

        self.assertEqual(set(dependencies), set(package.TARGETS))
        self.assertEqual(set(package.TARGETS), {'linux-amd64', 'linux-arm64', 'darwin-arm64'})
        self.assertNotIn('darwin-amd64', dependencies)

        for target, inputs in dependencies.items():
            with self.subTest(target=target):
                self.assertNotIn('unicorn', inputs)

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
            'apps/dmos219s.zip',
            'demo/offline-data.js',
            'web/demos/launcher/dmos219s.zip',
            'apps/pmvos2e_323.exe',
            'demo/LOCAL/vp',
            'demo/WarpSans.bin',
            'desktop/.env.local',
            'trial.exe',
            'private/notes.txt',
            'image.vdi',
            'data/game.WAD',
            'keys/host.pem',
            'data/../note.txt',
        ):
            with self.subTest(name=name), self.assertRaises(ValueError):
                check_source_name(name)

    def test_private_workspace_files(self):
        """Block native profile data even when it has an ordinary file extension."""
        for name in (
            'workspace.db', 'workspace.db-journal', 'workspace.db-wal', 'workspace.db-shm',
            'workspace.lock', 'workspace.json', 'legacy-workspace.backup.gz',
            'launcher-activity.json', 'launcher-activity.lock', 'launcher-settings.json',
            'launcher-programs.json', '.workspace-123', '.launcher-123',
            '.recovery-EXAMPLE/base/note.txt', '.recovery-EXAMPLE/desired/note.txt',
            'workspaces/editor/C/letter.txt',
        ):
            with self.subTest(name=name), self.assertRaises(ValueError):
                check_source_name('my-folder/' + name)

        for name in ('internal/workspace/database.go', 'cmd/pm/launcher_settings.go', 'docs/workspace.md'):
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
        demo = dict(
            session='',
            preview='',
            worker='',
            processor='processor()',
            unpack='worker()',
            files=assets,
            ide=False,
        )

        def encoded():
            """Encode the same assignment as the standalone file generator."""
            return (OFFLINE_PREFIX + json.dumps(demo) + ';\n').encode('utf-8')

        check_offline(encoded(), expected)

        for name in ('processor', 'unpack'):
            worker = demo.pop(name)

            with self.subTest(missing=name), self.assertRaises(ValueError):
                check_offline(encoded(), expected)

            demo[name] = ''

            with self.subTest(empty=name), self.assertRaises(ValueError):
                check_offline(encoded(), expected)

            demo[name] = worker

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

    def test_unix_archive_names(self):
        """Publish only the current macOS and Linux download names."""
        with tempfile.TemporaryDirectory() as temp, patch.object(package, 'PACKAGES', Path(temp)):
            for name in (
                'pm-anywhere-linux-amd64.tar.gz',
                'pm-anywhere-linux-arm64.tar.gz',
                'pm-anywhere-macos-arm64.tar.gz',
            ):
                (Path(temp) / name).touch()

            package.check_package_directory()

            (Path(temp) / 'pm-anywhere-darwin-arm64.tar.gz').touch()

            with self.assertRaisesRegex(ValueError, 'darwin-arm64'):
                package.check_package_directory()

    def test_upload_directory(self):
        """A stale private archive must stop a build before the upload step."""
        with tempfile.TemporaryDirectory() as temp, patch.object(package, 'PACKAGES', Path(temp)):
            for name in ('SHA256SUMS', 'pm-anywhere-source.zip', 'pm-anywhere-windows-amd64.zip'):
                (Path(temp) / name).touch()

            package.check_package_directory()

            for name in ('pm-anywhere-web.zip', 'pm-anywhere-offline.zip', 'private.zip'):
                with self.subTest(name=name):
                    (Path(temp) / name).touch()

                    with self.assertRaises(ValueError):
                        package.check_package_directory()

                    (Path(temp) / name).unlink()

    def test_native_data(self):
        """Ship the compiler, notices and native samples without website or source archives."""
        files = package.native_files()

        for name in (
            'web/pascal/vp21b279.zip', 'examples/pascal/PMCMD.PAS', 'web/demos/pascal/UTF8.PAS',
            'third_party/go-license.txt', 'third_party/unicorn/COPYING', 'third_party/sqlite/LICENSE',
        ):
            self.assertTrue(files[name].is_file(), name)

        self.assertFalse({'WebDesktop', 'PascalPlayground'} & set(package.LAUNCHERS))
        self.assertFalse(any(name.startswith(('web/vendor/', 'web/source/')) for name in files))
        self.assertFalse(any(name.endswith(('.wasm', '.js', '.html')) for name in files))
        self.assertEqual(package.TOOLS, ('pm',))
