"""Rebuild a local offline demo from public assets, independent of any local kit."""

import shutil
import tempfile
from pathlib import Path

from offline import ROOT, offline_files
from package import DESKTOP_FILES, STATIC, public_files, write_manifest
from release_checks import check_offline


def main():
    """Embed the prepared examples without copying any optional downloads."""
    with tempfile.TemporaryDirectory() as temp:
        work = Path(temp)
        inputs = public_files()
        inputs['demos/index.json'] = write_manifest(work / 'index.json')

        files = offline_files(inputs, work)
        expected = {
            name for name in STATIC
            if name.endswith('.wasm') or name.startswith('demos/') or name == 'pascal/vp21b279.zip'
        }
        expected.update(name for name in DESKTOP_FILES if not name.endswith('.png'))
        expected.add('demos/index.json')
        check_offline(files['offline-data.js'].read_bytes(), expected)

        for name, path in files.items():
            # The complete ZIP is already present under web/pascal and in offline-data.js.
            if name == 'pascal/vp21b279.zip':
                continue

            dest = ROOT / 'demo' / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, dest)

    print('Open demo/index.html for the desktop or demo/playground/index.html for Pascal')


if __name__ == '__main__':
    main()
