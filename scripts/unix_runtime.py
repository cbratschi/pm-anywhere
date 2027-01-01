"""Stage checksum-pinned Tcl/Tk libraries without installing Conda."""

import hashlib
import io
import json
import sys
import tarfile
import urllib.request
import zipfile
from pathlib import Path, PurePosixPath


LOCK = Path(__file__).with_name('unix-runtime.json')
PREFIX = 'lib/pm-anywhere/'
SCRIPTS = ('lib/tcl9/', 'lib/tcl9.0/', 'lib/tk9.0/')

# The Unix launchers and example script must run after extraction. Only the
# owner can modify files, and data resources never need execute permission.
TOOLS = ('pm', 'pmweb', 'vpc')
EXECUTABLE_MODE = 0o755
RESOURCE_MODE = 0o644


def package_mode(name):
    """Return the same permissions for the Unix archive and the Mac app."""
    return EXECUTABLE_MODE if name in TOOLS or name == 'examples/run.sh' else RESOURCE_MODE


def download(entry, cache):
    """Cache one verified archive, including when the build is fully offline."""
    url = entry['url']
    path = cache / url.rsplit('/', 1)[-1]
    cache.mkdir(parents=True, exist_ok=True)

    if path.is_file():
        content = path.read_bytes()
    else:
        with urllib.request.urlopen(url, timeout=120) as response:
            content = response.read()

    if hashlib.sha256(content).hexdigest() != entry['sha256']:
        raise ValueError(f'Unexpected SHA-256 for {path}')

    if not path.is_file():
        path.write_bytes(content)

    return path


def libraries(darwin):
    """Map regular library files to their load names, preserving signed bytes."""
    if darwin:
        return {
            'libtcl9.0.dylib': 'libtcl9.0.dylib',
            'libtcl9tk9.0.dylib': 'libtcl9tk9.0.dylib',
            'libtommath.1.3.0.dylib': 'libtommath.1.dylib',
            'libz.1.3.2.dylib': 'libz.1.dylib',
        }

    return {
        'libtcl9.0.so': 'libtcl9.0.so',
        'libtcl9tk9.0.so': 'libtcl9tk9.0.so',
        'libtommath.so.1.3.0': 'libtommath.so.1',
        'libz.so.1.3.2': 'libz.so.1',
        'libXft.so.2.3.9': 'libXft.so.2',
    }


def select_file(component, name, names):
    """Allow only the GUI runtime, its scripts, encodings and license notices."""
    path = PurePosixPath(name)

    if path.is_absolute() or '..' in path.parts or '\\' in name or ':' in name:
        raise ValueError(f'Unsafe package path {name}')

    if name.startswith('info/licenses/'):
        return f'licenses/{component}/{path.name}'

    if name == 'info/recipe/recipe-scripts-license.txt':
        return f'licenses/{component}/{path.name}'

    if name == 'lib/tk9.0/demos/license.terms':
        return 'licenses/tk/license.terms'

    if name.startswith(SCRIPTS) and 'demos' not in path.parts:
        return name.removeprefix('lib/')

    if path.parent == PurePosixPath('lib'):
        return names.get(path.name)

    return None


def conda_files(package, component, names):
    """Read the two zstd tar streams without extracting links or running installers."""
    with zipfile.ZipFile(package) as archive:
        for part in archive.namelist():
            if not part.endswith('.tar.zst'):
                continue

            with tarfile.open(fileobj=io.BytesIO(archive.read(part)), mode='r:zst') as stream:
                for member in stream:
                    if member.isfile():
                        key = select_file(component, member.name, names)

                        if key:
                            yield key, stream.extractfile(member).read()


def runtime_files(target, cache, destination):
    """Return the explicit private library tree to add to one native archive."""
    if sys.version_info < (3, 14):
        raise RuntimeError('Unix packaging needs Python 3.14 or newer for zstd support')

    inputs = json.loads(LOCK.read_text(encoding='utf-8'))[target]
    darwin = target.startswith('darwin-')
    names = libraries(darwin)
    files = {}

    def save(key, data):
        """Reject duplicate outputs even on case-insensitive build hosts."""
        path = destination / key

        if path.exists():
            raise ValueError(f'Duplicate runtime file {key}')

        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        files[PREFIX + key] = path

    for component, entry in inputs.items():
        package = download(entry, cache)

        for key, contents in conda_files(package, component, names):
            save(key, contents)

    save('sources.json', (json.dumps(inputs, indent=4) + '\n').encode())

    required = [
        *names.values(), 'tcl9.0/init.tcl', 'tk9.0/tk.tcl', 'tk9.0/ttk/ttk.tcl',
        'licenses/libtcl/license.terms', 'licenses/tk/license.terms',
        'licenses/libtommath/LICENSE', 'licenses/libzlib/LICENSE',
    ]

    if not darwin:
        required.append('licenses/xorg-libxft/COPYING')

    for key in required:
        if PREFIX + key not in files:
            raise ValueError(f'{target} lacks {key}')

    return files
