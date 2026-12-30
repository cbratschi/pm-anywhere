"""Verify native launchers and Unicorn artifacts before combining host builds."""

import hashlib
import json
from pathlib import Path

from release_checks import check_binary


SCRIPTS = Path(__file__).resolve().parent
VENDOR = SCRIPTS.parent / 'third_party' / 'unicorn'
SOURCE = json.loads((VENDOR / 'native.json').read_text(encoding='utf-8'))
VERSION = SOURCE['version']
PATCH = VENDOR / f'{VERSION}-native.patch'
RECIPE = SCRIPTS / 'build-unicorn.cmake'
RECORD = 'unicorn-build.json'
LIBRARIES = {
    'windows': 'unicorn.dll',
    'linux': 'libunicorn.so.2',
    'darwin': 'libunicorn.2.dylib',
}

# Little-endian ELF64 e_type (ET_EXEC or ET_DYN) and e_machine, and thin Mach-O
# MH_MAGIC_64 and cputype. The release workflow emits one CPU per archive.
ELF_ID = b'\x7fELF\x02\x01'
ELF_IDENT_SIZE = 16
ELF_EXEC = b'\x02\x00'
ELF_DYN = b'\x03\x00'
ELF_MACHINE = {'amd64': b'\x3e\x00', 'arm64': b'\xb7\x00'}
MACH_MAGIC = b'\xcf\xfa\xed\xfe'
MACH_CPU = {'amd64': b'\x07\x00\x00\x01', 'arm64': b'\x0c\x00\x00\x01'}

# DOS e_lfanew points to the PE signature followed by IMAGE_FILE_MACHINE_AMD64.
PE_OFFSET = slice(0x3c, 0x40)
PE_AMD64 = b'PE\0\0\x64\x86'


def matches_host(target, data, *, executable=False):
    """Check the host header independently of the selected compiler and filename."""
    system, cpu = target.split('-')

    if system == 'linux':
        formats = (ELF_EXEC, ELF_DYN) if executable else (ELF_DYN,)

        return data.startswith(ELF_ID) and any(
            data.startswith(kind + ELF_MACHINE[cpu], ELF_IDENT_SIZE) for kind in formats
        )

    if system == 'darwin':
        return data.startswith(MACH_MAGIC + MACH_CPU[cpu])

    offset = int.from_bytes(data[PE_OFFSET], 'little')

    return target == 'windows-amd64' and data.startswith(b'MZ') and data.startswith(PE_AMD64, offset)


def check_launcher(target, binary):
    """Reject linked, mislabeled or machine-specific launcher artifacts."""
    name = f'{target}/{binary.name}'

    if binary.is_symlink() or not binary.is_file():
        raise ValueError(f'Expected a regular launcher file for {name}')

    data = binary.read_bytes()

    if not matches_host(target, data, executable=True):
        raise ValueError(f'Unexpected launcher architecture for {name}')

    check_binary(name, data)


def native_cpu(target, folder):
    """Return the verified library and its source, patch and build checksums."""
    name = LIBRARIES[target.split('-')[0]]
    library = folder / name
    record = folder / RECORD

    if library.is_symlink() or record.is_symlink():
        raise ValueError(f'Unexpected Unicorn symlink for {target}')

    data = library.read_bytes()
    expected = {
        'target': target,
        'library': name,
        'version': VERSION,
        'source_sha256': SOURCE['sha256'],
        'patch_sha256': hashlib.sha256(PATCH.read_bytes()).hexdigest(),
        'recipe_sha256': hashlib.sha256(RECIPE.read_bytes()).hexdigest(),
        'library_sha256': hashlib.sha256(data).hexdigest(),
    }

    if json.loads(record.read_text(encoding='utf-8')) != expected or not matches_host(target, data):
        raise ValueError(f'Rebuild Unicorn for {target} from the current source and patch')

    check_binary(name, data)

    return {name: library, RECORD: record}
