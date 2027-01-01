"""Wrap the stapled PM Anywhere app in a signed, local drag-install image."""

import argparse
import plistlib
import subprocess
import tempfile
from pathlib import Path

from macos import ICON, IDENTIFIER, IMAGE_SCALES, NAME


DOWNLOAD = 'pm-anywhere-macos-arm64.dmg'
# Finder uses points. The SVG includes a central arrow with room for both labels.
BACKGROUND = Path(__file__).with_name('macos-install.svg')
WINDOW_POSITION = (200, 280)
WINDOW_SIZE = (620, 320)  # Include Finder's title bar above the background.
APP_POSITION = (145, 127)
FOLDER_POSITION = (475, 127)
ICON_POINTS = 112
LABEL_POINTS = 14


def layout(app, background):
    """Keep tools inside the app and only one drag target beside it."""
    return {
        'format': 'UDZO',
        'filesystem': 'HFS+',
        'files': [str(app)],
        'icon': str(app / 'Contents' / 'Resources' / (ICON + '.icns')),
        'symlinks': {'Applications': '/Applications'},
        'background': str(background),
        'window_rect': (WINDOW_POSITION, WINDOW_SIZE),
        'icon_locations': {app.name: APP_POSITION, 'Applications': FOLDER_POSITION},
        'icon_size': ICON_POINTS,
        'text_size': LABEL_POINTS,
    }


def build_image(app, destination, temporary):
    """Create both background scales and let dmgbuild write volume-local metadata."""
    import dmgbuild

    info = plistlib.loads((app / 'Contents' / 'Info.plist').read_bytes())

    if app.name != NAME + '.app' or info['CFBundleIdentifier'] != IDENTIFIER:
        raise ValueError('Expected the PM Anywhere app')

    volume = NAME + ' ' + info['CFBundleShortVersionString']

    for scale, suffix in IMAGE_SCALES:
        image = temporary / ('install' + suffix + '.png')
        width = str(WINDOW_SIZE[0] * scale)
        subprocess.run(['rsvg-convert', '-w', width, '-o', image, BACKGROUND], check=True)

    settings = layout(app, temporary / 'install.png')
    dmgbuild.build_dmg(str(destination), volume, settings=settings)


def main():
    """Validate the app ticket before building. Submit the resulting image separately."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('app', type=Path)
    parser.add_argument('--identity', required=True)
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    result = args.output / DOWNLOAD

    if result.exists() or result.is_symlink():
        raise ValueError(f'Refusing to replace {result}')

    if not args.identity.startswith('Developer ID Application: '):
        raise ValueError('Specify the full Developer ID Application identity')

    app = args.app.resolve(strict=True)
    subprocess.run(['codesign', '--verify', '--deep', '--strict', app], check=True)
    subprocess.run(['xcrun', 'stapler', 'validate', app], check=True)
    args.output.mkdir(parents=True, exist_ok=True)

    with tempfile.TemporaryDirectory(dir=args.output) as scratch:
        temporary = Path(scratch).resolve()
        image = temporary / DOWNLOAD
        build_image(app, image, temporary)
        subprocess.run([
            'codesign', '--timestamp', '--identifier', IDENTIFIER + '.diskimage',
            '--sign', args.identity, image,
        ], check=True)
        subprocess.run(['codesign', '--verify', '--strict', image], check=True)
        image.rename(result)

    print(result)


if __name__ == '__main__':
    main()
