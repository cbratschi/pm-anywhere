"""Reject private guest files and build machine paths before packaging a public release."""

import base64
import hashlib
import json
from pathlib import Path, PurePosixPath


VP_SHA256 = '786b4f5da3863ea4cedc614aaf94c90004dc67b7e1ae09d8c829a84199262ac9'
BUNDLED = json.loads(Path(__file__).with_name('bundled-apps.json').read_text(encoding='utf-8'))
ARCHIVES = {'apps/' + name: item['sha256'] for name, item in BUNDLED.items()}
SAMPLES = {'apps/JULIA.BMP', 'apps/SPIRAL.BMP', 'apps/README.md'}
DESKTOP_APPS = {
    'bitmapViewer': 'demos/bitmap-viewer/bitmap.zip',
    'fileBrowser': 'demos/file-browser/fbrowser.zip',
    'editor': 'demos/launcher/edp101b2.zip',
    'mixomat': 'demos/launcher/mixom200.zip',
}
PUBLIC_MANIFEST = {key: True for key in DESKTOP_APPS}

PRIVATE_DIRS = {'.git', '.ssh', '.codex', 'local', 'private', 'release', 'node_modules', 'workspaces'}
# Native workspaces may be placed anywhere by -workspace. Keep database
# sidecars, migration backups, preferences and recovery trees out of source.
WORKSPACE_FILES = {
    'workspace.db', 'workspace.db-journal', 'workspace.db-wal', 'workspace.db-shm',
    'workspace.lock', 'workspace.json', 'legacy-workspace.backup.gz',
    'launcher-activity.json', 'launcher-activity.lock', 'launcher-settings.json',
    'launcher-programs.json',
}
WORKSPACE_PREFIXES = ('.recovery-', '.workspace-', '.launcher-')
PRIVATE_SUFFIXES = {'.fnt', '.iso', '.key', '.pem', '.pfx', '.vdi', '.vhd', '.vhdx', '.vmdk', '.wad'}
PUBLIC_BINARIES = {'web/demos/pascal/COAST.EXE', 'web/pascal/vp21b279.zip'}
OFFLINE_PREFIX = 'globalThis.pmOffline = '


def check_binary(name, data):
    """Check binaries we compile for host paths without printing their contents."""
    normalized = data.replace(b'\0', b'').replace(b'\\', b'/').lower()

    for directory in (Path.home(), Path(__file__).resolve().parents[1]):
        prefix = directory.as_posix().lower().encode().rstrip(b'/')

        if prefix and prefix + b'/' in normalized:
            raise ValueError(f'Local build directory in {name}')

    if b'/users/' in normalized or b'/home/' in normalized:
        raise ValueError(f'User profile path in {name}')


def check_source_name(name):
    """Restrict guest binaries, development folders and private keys in git archive."""
    path = PurePosixPath(name)
    parts = {part.lower() for part in path.parts}
    suffix = path.suffix.lower()

    if path.is_absolute() or '..' in parts or '\\' in name or ':' in name:
        raise ValueError(f'Unsafe source entry {name}')

    if path.parts and path.parts[0].lower() == 'demo':
        raise ValueError(f'Generated local demo in source archive: {name}')

    if parts & PRIVATE_DIRS or suffix in PRIVATE_SUFFIXES or path.name.lower().startswith('.env'):
        raise ValueError(f'Private source entry {name}')

    if parts & WORKSPACE_FILES or any(part.startswith(WORKSPACE_PREFIXES) for part in parts):
        raise ValueError('Private native workspace in source archive')

    if 'apps' in parts and name not in SAMPLES and name not in ARCHIVES:
        raise ValueError(f'Unexpected local guest file {name}')

    if path.name.lower() == 'warpsans.bin' or (
        suffix in {'.dll', '.exe', '.zip'} and name not in PUBLIC_BINARIES and name not in ARCHIVES
    ):
        raise ValueError(f'Unexpected binary in source archive {name}')


def check_archive(name, data):
    """Reject any changed ZIP, including edits to manuals, comments or member order."""
    if name not in ARCHIVES or hashlib.sha256(data).hexdigest() != ARCHIVES[name]:
        raise ValueError(f'Expected the original published archive {name}')


def check_offline(data, expected):
    """Verify the local demo also uses a public manifest and the original VP ZIP."""
    script = data.decode('utf-8')

    if not script.startswith(OFFLINE_PREFIX) or not script.endswith(';\n'):
        raise ValueError('Unexpected demo data format')

    bundle = json.loads(script[len(OFFLINE_PREFIX):-2])
    assets = bundle['files']

    if set(bundle) != {'session', 'preview', 'worker', 'processor', 'unpack', 'files', 'ide'}:
        raise ValueError('Unexpected fields in the public demo')

    for name in ('processor', 'unpack'):
        if not isinstance(bundle[name], str) or not bundle[name].strip():
            raise ValueError(f'Missing offline {name} worker')

    required = {'demos/index.json', *DESKTOP_APPS.values()}

    if bundle['ide'] is not False or set(assets) != expected or not required.issubset(assets):
        raise ValueError('Unexpected files in the public demo')

    for name, encoded in assets.items():
        content = base64.b64decode(encoded, validate=True)

        if name == 'demos/index.json' and json.loads(content) != PUBLIC_MANIFEST:
            raise ValueError('Unexpected desktop applications in the public demo')

        if name in DESKTOP_APPS.values():
            check_archive('apps/' + PurePosixPath(name).name, content)

        if name == 'pascal/vp21b279.zip' and hashlib.sha256(content).hexdigest() != VP_SHA256:
            raise ValueError('Unexpected VP archive in the public demo')

        if name.endswith('.wasm'):
            check_binary(name, content)
