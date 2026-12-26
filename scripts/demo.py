"""Rebuild the repository demo from public assets, independent of any local kit."""

import shutil
import tempfile
from pathlib import Path

from offline import ROOT, offline_files
from package import public_files, write_manifest


def main():
    """Embed the prepared examples without copying any optional downloads."""
    with tempfile.TemporaryDirectory() as temp:
        work = Path(temp)
        inputs = public_files()
        inputs['demos/index.json'] = write_manifest(work / 'index.json')

        for name, path in offline_files(inputs, work).items():
            # The complete ZIP is already present under web/pascal and in offline-data.js.
            if name == 'pascal/vp21b279.zip':
                continue

            dest = ROOT / 'demo' / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, dest)

    print('Open demo/index.html for the desktop or demo/playground/index.html for Pascal')


if __name__ == '__main__':
    main()
