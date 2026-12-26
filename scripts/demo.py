"""Rebuild the repository demo from public assets, independent of any local kit."""

import shutil
import tempfile
from pathlib import Path

from offline import ROOT, offline_files
from package import public_files


def main():
    """Use an empty guest manifest and never read the private application folder."""
    with tempfile.TemporaryDirectory() as temp:
        work = Path(temp)
        inputs = public_files()
        manifest = work / 'index.json'
        manifest.write_bytes(b'{}\n')
        inputs['demos/index.json'] = manifest

        for name, path in offline_files(inputs, work).items():
            # The complete ZIP is already present under web/pascal and in offline-data.js.
            if name == 'pascal/vp21b279.zip':
                continue

            dest = ROOT / 'demo' / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, dest)

    print('Open demo/playground/index.html or demo/index.html')


if __name__ == '__main__':
    main()
