# Local browser demos

Run `scripts/get-apps.ps1 -More` and `scripts/build-web.ps1 -Demo` from the repository root. The generated demo files are excluded from Git.

| File | Role |
| --- | --- |
| `index.json` | Enables the installed demos |
| `bitmap-viewer/bitmap.zip` | Original archive containing BITMAP.EXE |
| `bitmap-viewer/spiral.bmp`, `bitmap-viewer/julia.bmp` | Original images combined into GALLERY.BMP in the guest |
| `file-browser/fbrowser.zip` | Original archive containing FBROWSER.EXE, SDK/FORMLET.PAS and SDK/FBCENTER/FBCDEF.PAS |
| `file-browser/hello.xml`, `file-browser/notes.txt` | Two sample documents on the guest C drive |

The optional `launcher/` directory contains the original Editor+ and Mixomat archives when present and the 32-pixel icons extracted from the available applications. The generated manifest controls which Start entries and shortcuts are shown.

The default demo starts Bitmap Viewer. Use **File Browser** or append `#file-browser` to the URL to start File Browser. Each launch gets a new drive. The system menu supports local file imports and read-only folder snapshots for File Browser.

Building without `-Demo` disables the optional local guest applications and prevents the local launcher from serving their files. For a static deployment, use the public `pm-anywhere-web.zip` from the [release workflow](../../docs/release.md). The [packager](../../scripts/package.py) tracks required scripts and assets in `STATIC` and writes an empty demo manifest. For a browser without a server, extract `pm-anywhere-offline.zip` and open `index.html`.

Keep the generated notices `vendor/pm-anywhere.txt`, `vendor/unicorn-gpl.txt`, `vendor/go-fonts.txt`, `vendor/go-license.txt` and `vendor/workplace-sans.txt`. Include the remaining third-party notices and make the [corresponding source](../../README.md#distribution-and-licenses) available alongside the web build. Workplace Sans is embedded in `pm.wasm`. Original WarpSans is supplied at runtime only by the local launcher when installed. Do not deploy the private font cache. Serve the Wasm files as `application/wasm`. The downloaded package and single-file CPU bundle are build inputs only.

The tracked [Pascal samples](pascal/) are editable source files for the [offline playground](../../docs/pascal.md). The [standalone playground](../../demo/playground/index.html) includes the original VP distribution and MIT-licensed [PMApp core](../../internal/vp/pmapp/). Never publish the extracted VP toolchain.
