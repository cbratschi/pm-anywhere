# Browser desktop examples

[Open the desktop](https://cbratschi.github.io/pm-anywhere/) or double-click [`demo/index.html`](../../demo/index.html) in an extracted checkout. Bitmap Viewer opens immediately. **Start** also offers File Browser, Editor+ and Mixomat. All four run unchanged from [the original ZIPs](../../apps/README.md). No download script, server or OS/2 installation is needed for the offline desktop.

| Link | Executable | Prepared files |
| --- | --- | --- |
| [Bitmap Viewer](https://cbratschi.github.io/pm-anywhere/#bitmap-viewer) | `BITMAP.EXE` | `SPIRAL.BMP` and `JULIA.BMP`, also available as `GALLERY.BMP` |
| [File Browser](https://cbratschi.github.io/pm-anywhere/#file-browser) | `FBROWSER.EXE` | `NOTES.TXT`, `HELLO.XML` and two Pascal sources from the SDK |
| [Editor+](https://cbratschi.github.io/pm-anywhere/#editor) | `EDITOR.EXE` | A private copy of `NOTES.TXT` |
| [Mixomat](https://cbratschi.github.io/pm-anywhere/#mixomat) | `MIXOMAT.EXE` | A virtual Sound Blaster at 220H |

Each launch starts with a separate virtual drive. Use the system menu to import files or mount read-only folder snapshots. See the [guide](../../docs/guide.md) for the optional PMView and SysBench downloads. Their original 32-pixel [shortcut icons](../icons/) identify the two programs. Neither application is bundled.

## Rebuilding

Run `scripts/build-web.ps1` from the repository root. [packweb](../../cmd/packweb/main.go) stages the original programs, sample files and launcher icons. The generated `index.json` lists the installed examples. Use `-Demo` only for a private build with a local SysBench archive. Run `python -B scripts/demo.py` to regenerate the tracked offline desktop from the public inputs.

For a static deployment, follow the [release guide](../../docs/release.md). The [packager](../../scripts/package.py) builds from the explicitly listed files and verifies each ZIP against the [archive checksums](../../scripts/bundled-apps.json). Keep the notices, [corresponding source](../../README.md#distribution-and-licenses) and packaged Workplace Sans font. Serve Wasm files as `application/wasm`. Never publish the working web directory, private compiler kits or local WarpSans data.

The [Pascal samples](pascal/) use the [original VP distribution](../pascal/vp21b279.zip) and [MIT-licensed PMApp core](../../internal/vp/pmapp/). The desktop fetches VP on first launch of the IDE. The [offline playground](../../docs/pascal.md) and desktop share the embedded archive in `demo/offline-data.js`.
