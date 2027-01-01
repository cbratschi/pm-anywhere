"""Build local PM Anywhere archives from a reviewed Git tree and explicit inputs."""

import argparse
import hashlib
import json
import posixpath
import re
import shutil
import subprocess
import tarfile
import tempfile
import urllib.request
import zipfile
from pathlib import Path
from urllib.parse import urlsplit, urlunsplit

from native_cpu import SOURCE, VERSION, check_launcher, native_cpu
from offline import offline_files
from release_checks import (
    ARCHIVES, DESKTOP_APPS, PUBLIC_MANIFEST, SAMPLES, VP_SHA256,
    check_archive, check_binary, check_offline, check_source_name,
)
from unix_runtime import PREFIX, TOOLS, package_mode, runtime_files


ROOT = Path(__file__).resolve().parents[1]
BUILD = ROOT / 'release'
SITE = BUILD / 'site'
PACKAGES = BUILD / 'packages'
# Build directories and engine manifests use Go targets. Downloads use platform names.
TARGETS = {
    'linux-amd64': 'pm-anywhere-linux-amd64.tar.gz',
    'linux-arm64': 'pm-anywhere-linux-arm64.tar.gz',
    'darwin-arm64': 'pm-anywhere-macos-arm64.tar.gz',
}
STATIC = (
    'app.js', 'audio.js', 'center.js', 'chrome.js', 'cpu-worker.js', 'processors.js', 'client.js',
    'desktop.css', 'desktop.js', 'workplace.js', 'dialog.css', 'file-browser.js',
    'index.html', 'keyboard.css', 'keyboard.js', 'logo.svg', 'transport.js', 'menus.js', 'session.html', 'style.css',
    'touch.js', 'vio.js', 'wasm.js', 'x86-decode.js', 'x86.js', 'x86-wasm.js',
    'unpack.js', 'downloads.js', 'icons/doom.png', 'icons/pmview.png', 'icons/sysbench.png',
    'vp-launcher.js', 'vp-window.js', 'vp.svg', 'playground/index.html',
    'playground/editor.js', 'playground/editor.css', 'playground/compiler.js',
    'pascal/vp21b279.zip', 'pascal/PMAPP-LICENSE.txt', 'pascal/VP-LICENCE.txt',
    'demos/pascal/COAST.EXE', 'demos/pascal/COAST.PAS', 'demos/pascal/CONSOLE.PAS',
    'demos/pascal/CONTROLS.PAS', 'demos/pascal/HELLO.PAS', 'demos/pascal/LIFE.PAS',
    'demos/pascal/UTF8.PAS',
    'vendor/frame.css', 'vendor/pm.wasm', 'vendor/cpu.js', 'vendor/cpu.wasm',
    'vendor/wasm_exec.js', 'vendor/pm-anywhere.txt', 'vendor/unicorn-gpl.txt',
    'vendor/go-fonts.txt', 'vendor/go-license.txt', 'vendor/workplace-sans.txt',
)
WINDOWS = (
    'PMAnywhere.exe', 'PMAnywhereWeb.exe',
    'tk/libtk9.0.3.zip', 'tk/tcl_library.zip', 'tk/tcl90.dll', 'tk/tcl9tk90.dll',
    'tk/libtommath.dll', 'tk/zlib1.dll', 'tk/distribution-license.txt',
)
LAUNCHERS = (
    'Afterglow', 'BitmapViewer', 'CommandPrompt', 'Controls', 'Doom', 'EditorPlus', 'FileBrowser', 'Mixomat', 'PascalPlayground',
    'pm', 'PMView', 'SoundBlasterCheck', 'Sysbench', 'VirtualPascal', 'VPAfterglow', 'WebDesktop',
)
ENGINES = {
    f'unicorn-{VERSION}.zip': (SOURCE['url'], SOURCE['sha256']),
    'unicorn-js-2.1.4.zip': (
        'https://codeload.github.com/AlexAltea/unicorn.js/zip/560284c59c11c8d6c94d537f4354339f069ddcdf',
        '413e92a6a5d74cf6c7e869ba5fef2a3c631af40ee76ad2979868abe8b4f817fb',
    ),
}


def digest(path):
    """Return a lowercase SHA-256 checksum without buffering the entire archive."""
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def engine_source(name):
    """Download a missing engine source archive and verify cached copies too."""
    url, expected = ENGINES[name]
    path = BUILD / 'sources' / name
    path.parent.mkdir(parents=True, exist_ok=True)

    if not path.exists():
        with urllib.request.urlopen(url, timeout=120) as response:
            data = response.read()

        if hashlib.sha256(data).hexdigest() != expected:
            raise ValueError(f'Unexpected download for {name}')

        path.write_bytes(data)

    if digest(path) != expected:
        raise ValueError(f'Unexpected source archive {path}')

    return path


# Build public demos from the tracked originals. A private -Demo build may
# contain additional applications and must never determine the public menu.
DESKTOP_FILES = {
    **{name: 'apps/' + Path(name).name for name in DESKTOP_APPS.values()},
    **{f'demos/launcher/{key}.png': f'web/demos/launcher/{key}.png' for key in DESKTOP_APPS},
    'demos/bitmap-viewer/spiral.bmp': 'apps/SPIRAL.BMP',
    'demos/bitmap-viewer/julia.bmp': 'apps/JULIA.BMP',
    'demos/file-browser/notes.txt': 'examples/NOTES.TXT',
    'demos/file-browser/hello.xml': 'examples/hello.xml',
}


def write_manifest(dest):
    """Write only the four prepared desktop applications, regardless of local extras."""
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_bytes((json.dumps(PUBLIC_MANIFEST, separators=(',', ':')) + '\n').encode('ascii'))

    return dest


def bundled_files():
    """Read the exact original application ZIPs used by every public package."""
    files = {name: ROOT / name for name in sorted(SAMPLES | ARCHIVES.keys())}

    for name in ARCHIVES:
        check_archive(name, files[name].read_bytes())

    return files


def public_files():
    """Verify the distribution and both notices before generating a runnable demo."""
    files = {name: ROOT / 'web' / name for name in STATIC}
    bundled_files()
    files.update({name: ROOT / path for name, path in DESKTOP_FILES.items()})
    original = files['pascal/vp21b279.zip']

    if hashlib.sha256(original.read_bytes()).hexdigest() != VP_SHA256:
        raise ValueError('Expected the complete, unmodified VP 2.1 build 279 archive')

    with zipfile.ZipFile(original) as archive:
        if files['pascal/VP-LICENCE.txt'].read_bytes() != archive.read('licence.txt'):
            raise ValueError('VP licence does not match the original archive')

    licence = ROOT / 'internal/vp/pmapp/LICENSE'

    if files['pascal/PMAPP-LICENSE.txt'].read_bytes() != licence.read_bytes():
        raise ValueError('Missing or stale PMApp MIT notice')

    for name in ('vendor/cpu.wasm', 'vendor/pm.wasm'):
        check_binary(name, files[name].read_bytes())

    return files


def project_source(path):
    """Archive only the reviewed commit and the Go packages used by that tree."""
    with tempfile.TemporaryDirectory() as temp:
        vendor = Path(temp) / 'vendor'
        source = Path(temp) / path.name

        subprocess.run(['git', 'archive', '--format=zip', '-o', str(source), 'HEAD'], cwd=ROOT, check=True)
        subprocess.run(['go', 'mod', 'vendor', '-o', str(vendor)], cwd=ROOT, check=True)

        with zipfile.ZipFile(source, 'a', zipfile.ZIP_DEFLATED) as archive:
            for item in archive.infolist():
                if not item.is_dir():
                    check_source_name(item.filename)

            for name in ARCHIVES:
                if name not in archive.namelist():
                    raise ValueError(f'Original program missing from Git: {name}')

                check_archive(name, archive.read(name))

            expected = {
                name for name in STATIC
                if name.endswith('.wasm') or name.startswith('demos/') or name == 'pascal/vp21b279.zip'
            }
            expected.update(name for name in DESKTOP_FILES if not name.endswith('.png'))
            expected.add('demos/index.json')
            check_offline(archive.read('demo/offline-data.js'), expected)

            for file in sorted(vendor.rglob('*')):
                if file.is_file():
                    archive.write(file, file.relative_to(temp))

        shutil.copyfile(source, path)


def stage_site():
    """Stage an explicit public file set even when private demos are installed."""
    sources = {'source/' + key: engine_source(key) for key in ENGINES}
    files = public_files()
    files.update(sources)

    manifest = 'demos/index.json'
    project = 'source/pm-anywhere-source.zip'
    allowed = set(files) | {manifest, project}

    for file in SITE.rglob('*'):
        if file.is_symlink() or (file.is_file() and file.relative_to(SITE).as_posix() not in allowed):
            raise ValueError(f'Unexpected public file {file}')

    for name, src in files.items():
        dest = SITE / name
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dest)

    write_manifest(SITE / manifest)
    project_source(SITE / project)

    return {key: SITE / key for key in sorted(allowed)}


def version_site(files):
    """Give interdependent HTTP assets a shared cache key, including unchanged entry pages."""
    build = hashlib.sha256()

    for name, file in sorted(files.items()):
        if not name.startswith('source/'):
            build.update(name.encode('utf-8') + b'\0')
            build.update(bytes.fromhex(digest(file)))

    revision = build.hexdigest()
    html_links = re.compile(r'(\b(?:src|href)=")([^"]+)(")')
    css_links = re.compile(r'''((?:@import\s+|url\()["'])([^"']+)(["'])''')

    def version(match):
        """Leave external links and resources outside the public file list alone."""
        prefix, value, suffix = match.groups()
        url = urlsplit(value)
        target = posixpath.normpath(posixpath.join(posixpath.dirname(name), url.path))

        if url.scheme or url.netloc or target not in files:
            return match.group()

        query = f'{url.query}&' if url.query else ''
        link = urlunsplit(url._replace(query=query + 'build=' + revision))

        return prefix + link + suffix

    for name, file in files.items():
        if name.endswith(('.html', '.css')):
            pattern = html_links if name.endswith('.html') else css_links
            text = pattern.sub(version, file.read_text(encoding='utf-8'))
            file.write_text(text, encoding='utf-8', newline='\n')


def make_zip(name, files):
    """Package a named set of files without scanning the build directory."""
    path = PACKAGES / f'pm-anywhere-{name}.zip'

    with zipfile.ZipFile(path, 'w', zipfile.ZIP_DEFLATED, compresslevel=5) as archive:
        for key, file in files.items():
            archive.write(file, key)

    return path


def make_unix(target, files):
    """Preserve executable permissions when packaging Unix programs on Windows."""
    path = PACKAGES / TARGETS[target]
    host = BUILD / 'hosts' / target
    tools = {name: host / name for name in TOOLS}
    engine = {PREFIX + name: file for name, file in native_cpu(target, host).items()}

    for binary in tools.values():
        check_launcher(target, binary)

    with tempfile.TemporaryDirectory() as temp, tarfile.open(path, 'w:gz', compresslevel=5) as archive:
        libraries = runtime_files(target, BUILD / 'sources' / 'unix', Path(temp))

        for key, file in (files | tools | engine | libraries).items():
            info = archive.gettarinfo(str(file), arcname=key)
            info.mode = package_mode(key)
            info.uid = info.gid = 0
            info.uname = info.gname = ''

            with file.open('rb') as source:
                archive.addfile(info, source)

    return path


def check_package_directory(web_only):
    """Reject extra files or links before writing to the upload directory."""
    allowed = {'SHA256SUMS', 'pm-anywhere-web.zip', 'pm-anywhere-offline.zip'}

    if not web_only:
        allowed.add('pm-anywhere-windows-amd64.zip')
        allowed.update(TARGETS.values())

    if PACKAGES.is_symlink():
        raise ValueError('Release packages must use a local directory')

    for entry in PACKAGES.iterdir():
        if entry.is_symlink() or not entry.is_file() or entry.name not in allowed:
            raise ValueError(f'Unexpected file in release packages {entry.name}')


def main():
    """Write the static site, selected packages and a checksum manifest locally."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--web-only', action='store_true')
    args = parser.parse_args()

    subprocess.run(['git', 'diff', '--quiet', 'HEAD', '--'], cwd=ROOT, check=True)

    PACKAGES.mkdir(parents=True, exist_ok=True)
    check_package_directory(args.web_only)

    public = stage_site()
    examples = bundled_files()
    examples['scripts/bundled-apps.json'] = ROOT / 'scripts/bundled-apps.json'
    examples['docs/compatibility.md'] = ROOT / 'docs/compatibility.md'
    archives = []

    with tempfile.TemporaryDirectory() as temp:
        archives.append(make_zip('offline', offline_files(public, Path(temp)) | examples))

    if not args.web_only:
        common = {'web/' + name: file for name, file in public.items()}
        common['LICENSE'] = ROOT / 'LICENSE'
        # SQLite is linked only into the native PM host. Include the pinned
        # driver's complete transitive notices in all native distributions.
        for name in ('LICENSE', 'LICENSE-3RD-PARTY.md', 'LICENSE-SQLITE', 'LICENSE-SQLITE_VEC'):
            key = f'third_party/sqlite/{name}'
            common[key] = ROOT / key
        common['README.md'] = ROOT / 'docs/desktop-package.md'
        common['scripts/assess.py'] = ROOT / 'scripts/assess.py'

        for name in ('architecture.svg', 'paint-path.svg', 'assessment.md'):
            common['docs/' + name] = ROOT / 'docs' / name

        common.update(examples)

        for name in ('NOTES.TXT', 'hello.xml', 'pascal/PMCMD.PAS'):
            common['examples/' + name] = ROOT / 'examples' / name

        windows = {name: BUILD / name for name in WINDOWS}

        for name, binary in windows.items():
            if name.endswith('.exe'):
                check_launcher('windows-amd64', binary)

        windows.update(native_cpu('windows-amd64', BUILD))

        for name in LAUNCHERS:
            key = f'examples/{name}.cmd'
            windows[key] = ROOT / key

        archives.append(make_zip('windows-amd64', common | windows))

        unix = common | {'examples/run.sh': ROOT / 'examples/run.sh'}

        for target in TARGETS:
            archives.append(make_unix(target, unix))

    # File URLs and local desktop servers use the original relative links.
    version_site(public)
    archives.insert(0, make_zip('web', public | examples))

    checksums = ''.join(f'{digest(file)}  {file.name}\n' for file in archives)
    (PACKAGES / 'SHA256SUMS').write_bytes(checksums.encode('ascii'))

    check_package_directory(args.web_only)
    print(checksums, end='')


if __name__ == '__main__':
    main()
