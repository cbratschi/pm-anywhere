"""Turn the checked Apple silicon build into a signed app. Never upload it."""

import argparse
import copy
import hashlib
import json
import plistlib
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path, PurePosixPath

from native_cpu import LIBRARIES, RECORD, SOURCE, VERSION, check_launcher, matches_host, native_cpu
from release_checks import ARCHIVES, SAMPLES, check_archive
from unix_runtime import LOCK, PREFIX, TOOLS, libraries, package_mode


TARGET = 'darwin-arm64'
NAME = 'PM Anywhere'
IDENTIFIER = 'net.bratschi.pm-anywhere'
MINIMUM_SYSTEM = '26.0'
ENGINE = LIBRARIES['darwin']
FRAMEWORKS = {ENGINE, *libraries(darwin=True).values()}
ICON = 'PMAnywhere'
# Finder uses the standard and Retina suffixes for both icons and backgrounds.
IMAGE_SCALES = ((1, ''), (2, '@2x'))
# Point sizes required by Apple's iconset format.
ICON_POINTS = (16, 32, 128, 256, 512)
JIT = 'com.apple.security.cs.allow-jit'

# Unicorn 2.1.4 includes a prebuilt Mac regression executable alongside its C source.
# It is not used to build or run the engine. Never sign third-party test binaries.
TEST_EXECUTABLE = f'unicorn-{VERSION}/tests/regress/x86_vex'
TEST_SHA256 = '1c1da30fbd9b8834f10a30ffef01baf209e7c7960a585d8a97795b25a0c4ce1b'


def sha256(path):
    """Hash the actual file without loading an entire release into memory."""
    with path.open('rb') as source:
        return hashlib.file_digest(source, 'sha256').hexdigest()


def unpack(archive, digest, folder):
    """Accept the reviewed archive's exact bytes and regular, unique paths only."""
    seen = set()

    with archive.open('rb') as source:
        if hashlib.file_digest(source, 'sha256').hexdigest() != digest:
            raise ValueError('The Mac archive does not match the reviewed SHA-256')

        source.seek(0)

        with tarfile.open(fileobj=source, mode='r:gz') as package:
            for member in package:
                name = member.name
                key = PurePosixPath(name)

                if (
                    not member.isfile() or not key.parts or key.is_absolute() or
                    str(key) != name or '..' in key.parts or '\\' in name or
                    ':' in name or name.casefold() in seen
                ):
                    raise ValueError(f'Unexpected Mac package entry: {name!r}')

                seen.add(name.casefold())
                path = folder / key
                path.parent.mkdir(parents=True, exist_ok=True)

                with package.extractfile(member) as data, path.open('xb') as output:
                    shutil.copyfileobj(data, output)

                path.chmod(package_mode(name))


def check_input(folder):
    """Check the engine record, GUI runtime set and architecture before signing."""
    private = folder / PREFIX

    apps = {file.relative_to(folder).as_posix() for file in (folder / 'apps').rglob('*') if file.is_file()}

    if apps != ARCHIVES.keys() | SAMPLES:
        raise ValueError('Unexpected Mac application archives')

    for name in ARCHIVES:
        check_archive(name, (folder / name).read_bytes())

    for tool in TOOLS:
        check_launcher(TARGET, folder / tool)

    native_cpu(TARGET, private)

    if json.loads((private / 'sources.json').read_bytes()) != json.loads(LOCK.read_bytes())[TARGET]:
        raise ValueError('Unexpected Mac GUI runtime versions')

    if set(folder.rglob('*.dylib')) != {private / name for name in FRAMEWORKS}:
        raise ValueError('Unexpected Mac library set')

    for name in FRAMEWORKS:
        if not matches_host(TARGET, (private / name).read_bytes()):
            raise ValueError(f'Unexpected architecture in {name}')

    for name in (
        'examples/run.sh', 'examples/hello.xml', 'examples/NOTES.TXT', 'examples/pascal/PMCMD.PAS',
        'web/logo.svg', 'web/demos/pascal/CONTROLS.PAS', PREFIX + 'tcl9.0/init.tcl', PREFIX + 'tk9.0/tk.tcl',
    ):
        if not (folder / name).is_file():
            raise ValueError(f'Missing Mac resource: {name}')


def stage_engine_source(folder):
    """Retain every source member while removing the unused tool from the staging copy."""
    source = folder / 'web/source'
    original = source / f'unicorn-{VERSION}.zip'
    target = source / f'unicorn-{VERSION}-source.zip'

    if sha256(original) != SOURCE['sha256']:
        raise ValueError('Unexpected upstream Unicorn source archive')

    with zipfile.ZipFile(original) as upstream:
        names = upstream.namelist()

        if (
            len(names) != len(set(names)) or TEST_EXECUTABLE not in names or
            TEST_EXECUTABLE + '.c' not in names or
            hashlib.sha256(upstream.read(TEST_EXECUTABLE)).hexdigest() != TEST_SHA256
        ):
            raise ValueError('Unexpected Unicorn regression test layout')

        members = [entry for entry in upstream.infolist() if entry.filename != TEST_EXECUTABLE]

        with zipfile.ZipFile(target, 'x') as output:
            output.comment = upstream.comment

            for entry in members:
                output.writestr(copy.copy(entry), upstream.read(entry))

        with zipfile.ZipFile(target) as result:
            if result.namelist() != [entry.filename for entry in members] or any(
                result.read(entry.filename) != upstream.read(entry) for entry in members
            ):
                raise ValueError('Mac source package verification failed')

    original.unlink()


def layout(folder, app, version, build):
    """Separate nested native code from data sealed by the outer signature."""
    if not re.fullmatch(r'[0-9]+\.[0-9]+(?:\.[0-9]+)?', version) or build < 1:
        raise ValueError('Expected a release version and a positive build number')

    contents = app / 'Contents'
    tools = contents / 'MacOS'
    frameworks = contents / 'Frameworks'

    tools.mkdir(parents=True)
    frameworks.mkdir()

    for name in TOOLS:
        (folder / name).rename(tools / name)

    for name in FRAMEWORKS:
        (folder / PREFIX / name).rename(frameworks / name)

    folder.rename(contents / 'Resources')

    info = {
        'CFBundleDisplayName': NAME,
        'CFBundleExecutable': 'pm',
        'CFBundleIconFile': ICON + '.icns',
        'CFBundleIdentifier': IDENTIFIER,
        'CFBundleInfoDictionaryVersion': '6.0',
        'CFBundleName': NAME,
        'CFBundlePackageType': 'APPL',
        'CFBundleShortVersionString': version,
        'CFBundleVersion': str(build),
        'LSMinimumSystemVersion': MINIMUM_SYSTEM,
        'NSHighResolutionCapable': True,
    }

    (contents / 'Info.plist').write_bytes(plistlib.dumps(info))


def make_icon(resources, temporary):
    """Render the packaged vector logo directly at every native icon resolution."""
    iconset = temporary / (ICON + '.iconset')
    iconset.mkdir()

    for points in ICON_POINTS:
        for scale, suffix in IMAGE_SCALES:
            size = str(points * scale)
            image = iconset / f'icon_{points}x{points}{suffix}.png'
            subprocess.run([
                'rsvg-convert', '-w', size, '-h', size, '-o', image, resources / 'web/logo.svg',
            ], check=True)

    subprocess.run([
        'iconutil', '-c', 'icns', '-o', resources / (ICON + '.icns'), iconset,
    ], check=True)


def sign(app, identity, temporary):
    """Sign inner code first. Retain library validation for every executable."""
    if not identity.startswith('Developer ID Application: '):
        raise ValueError('Specify the full Developer ID Application identity')

    contents = app / 'Contents'
    frameworks = contents / 'Frameworks'
    record = contents / 'Resources' / PREFIX / RECORD
    rights = temporary / 'jit.plist'
    rights.write_bytes(plistlib.dumps({JIT: True}))

    def sign_code(path, *, jit=False):
        """Entitle only tools that use Unicorn and verify the resulting signature."""
        command = ['codesign', '--force', '--options', 'runtime', '--timestamp', '--sign', identity]

        if path != app:
            command.extend(['--identifier', IDENTIFIER + '.' + path.name])

        if jit:
            command.extend(['--entitlements', rights])

        subprocess.run([*command, path], check=True)
        subprocess.run(['codesign', '--verify', '--strict', path], check=True)

    for name in sorted(FRAMEWORKS):
        sign_code(frameworks / name)

    engine = json.loads(record.read_bytes())
    engine['library_sha256'] = sha256(frameworks / ENGINE)
    record.write_text(json.dumps(engine, indent=4) + '\n', encoding='utf-8')

    sign_code(contents / 'MacOS' / 'pmweb')
    sign_code(contents / 'MacOS' / 'vpc', jit=True)
    sign_code(app, jit=True)
    subprocess.run(['codesign', '--verify', '--deep', '--strict', app], check=True)


def main():
    """Move the app into the output folder only after verifying its signatures."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    parser.add_argument('--sha256', required=True)
    parser.add_argument('--version', required=True)
    parser.add_argument('--build', type=int, required=True)
    parser.add_argument('--identity', required=True)
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    result = args.output / (NAME + '.app')

    if result.exists() or result.is_symlink():
        raise ValueError(f'Refusing to replace {result}')

    args.output.mkdir(parents=True, exist_ok=True)

    with tempfile.TemporaryDirectory(dir=args.output) as scratch:
        temporary = Path(scratch)
        app = temporary / result.name
        folder = temporary / 'package'
        unpack(args.archive, args.sha256, folder)
        check_input(folder)
        stage_engine_source(folder)
        layout(folder, app, args.version, args.build)
        make_icon(app / 'Contents' / 'Resources', temporary)
        sign(app, args.identity, temporary)
        app.rename(result)

    print(result)


if __name__ == '__main__':
    main()
