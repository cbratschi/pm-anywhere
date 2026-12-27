# Measuring responsiveness

Run these commands from the checkout. The first run exercises the four bundled applications in the offline desktop. It needs Node.js, Playwright and a browser. The demo itself still opens with a double-click.

```sh
npm install --no-save --package-lock=false playwright
node scripts/benchmark.cjs --runs 1
```

The default browser is Edge on Windows and Playwright Chromium elsewhere. Use `npx playwright install chromium` if needed. The `PM_BROWSER` environment variable also accepts `firefox`, `webkit` or an installed Chromium channel. Install the corresponding Playwright browser before disconnecting.

## PMView and SysBench

Keep the original English PMView Pro 3.23 trial installer and SysBench 0.9.5d in `apps/` as `pmvos2e_323.exe` and `sysb095d.zip`. The optional PowerShell command below downloads and verifies them. Neither file belongs in Git or release packages. The benchmark never downloads a program. In a browser it answers the desktop's download requests with those local files and blocks other HTTP requests. PM Anywhere still handles the original archives.

```powershell
.\scripts\get-apps.ps1 -PMView -Sysbench
node scripts/benchmark.cjs --apps pmview,sysbench --runs 1 --drag --scale 1.5 --out web.json
```

To compare the browser and the native desktop, build the [native dependencies](../README.md#build-from-source) first. Use the same display scale on both sides. The following example assumes 150% scaling.

```sh
node scripts/benchmark.cjs --host both --apps pmview,sysbench --scale 1.5 --runs 3 --out timings.json
node scripts/benchmark.cjs --host both --apps sysbench --extended --out compute.json
```

Use `--host native` for a Go and Tk run without Playwright. It builds a temporary test executable, starts one process per sample and removes that executable at the end. Windows uses a separate desktop for the test windows and leaves your own windows alone. The default Windows library locations are `release/tk` and `release/unicorn.dll`. Set `PMANYWHERE_TK_DIR` and `PMANYWHERE_UNICORN` to use a different build. Other native hosts need a graphical session and may display the test windows. Keep the machine idle and leave those windows alone while measuring.

## What gets timed

| Shortcut | First action and verification |
| --- | --- |
| `bitmapViewer` | Next must change the displayed bitmap. |
| `fileBrowser` | Hover over NOTES.TXT and verify its name in the status area. |
| `editor` | Type a character and find it in the rendered text. |
| `mixomat` | Select Refresh and verify the Master control. The dialog has a fixed size. |
| `pmview` | In the browser, time File Open through the usable list and through both completed thumbnails. Cancel, compare the restored document pixel by pixel and repeat. On both hosts, invert the sample image and check every color channel. Undo must restore every pixel. Open Solarize, accept it, check the result changed and undo it. |
| `sysbench` | Accept the startup dialog, expand the results and scroll down 20 times. Each command must advance one result line. |

For PMView in a browser, `file dialog` ends when the frame has settled, the guest lists JULIA.BMP and SPIRAL.BMP and Cancel is available. `file thumbnails` runs from the **same command** until the last runnable background worker hands control back. The runner verifies both multicolor tiles. These intervals overlap. Do not add them. `repeat file dialog` opens the dialog again in the same session. `repeat open` starts a second instance.

Every resizable first instance completes 20 individual size changes. The client grows by 16 × 10 logical pixels at a time, then returns to its initial size. This measures the cost of each completed redraw. Use `--drag` to exercise the browser's actual corner grip in both directions as well. The benchmark drives the other actions at the adapter boundary using the application's own command IDs, coordinates and keyboard messages. Pixel checks run outside the timed operation.

The optional `--extended` run adds SysBench if needed and runs Dhrystone, PM Graphics and DIVE. It requires twelve numeric measurements and the two complete graphics group totals with their original units. Allow several minutes per host. The [full SysBench verification](verification.md#sysbench-095d) covers all ten groups. SysBench times its own workloads, so elapsed seconds alone cannot compare throughput.

## Testing a queue under load

With `--drag`, the runner schedules 24 moves at 60 Hz, then releases the button. The return sweep uses the same schedule. PMView also times a real mouse selection after resizing. Its Selection Info tool must open and the selection must clear on the next click. The host keeps issuing events even while the browser is busy. Each sweep must reach its intended size in the window and in the guest adapter. A browser can combine or drop intermediate moves.

Use these fields together. All durations are milliseconds.

| JSON field | What it measures |
| --- | --- |
| `issued`, `requests` | Time until the driver sent the release and number of mouse moves requested. Expect about 417 ms and 24 moves. |
| `moves`, `frameWidths` | Moves delivered to the pressed grip and distinct changed client widths observed at animation callbacks before release. |
| `inputWait`, `releaseWait` | Largest event age at the grip handler and age of the release itself, from browser event timestamps. A browser can timestamp a combined event using just the newest input. |
| `maxGap` | Longest interval between animation callbacks during the drag, including its start and end. |
| `resizes` | Number of resize requests actually sent to the guest. |
| `release`, `ms` | Time from handling the release until the final size settles, and total time from the press to that point. |

A large frame gap with very few widths means the frame did not track the mouse. A small gap and a long release mean the frame moved but the program was still catching up. Neither a fast final paint nor a small queue alone guarantees smooth movement.

## Reading the numbers

- **First launch.** A fresh browser context starts at `demo/index.html`. For Bitmap Viewer, `shortcuts` and `open` both start at navigation. Other shortcuts start on an already open desktop. The timer starts immediately before the click. `visible` marks removal of the startup cover. `open` includes any remaining work through the first idle view.
- **Repeat launch.** The browser opens a second instance on that desktop with the first one still present. It can reuse cached resources. Both instances must complete the first action. Native launches always use fresh processes.
- **Native startup.** The clock starts before reading the archive. `prepare` includes unpacking, creating the machine and populating the virtual drive. Startup ends after Tk's first update. Building, starting the process and opening the test desktop are outside the clock.
- **Time components.** `ms` is elapsed time. `runtime` measures synchronous adapter requests. Browser `emulation` measures the subset inside the x86 engine. `render` measures JavaScript presentation or the Tk refresh and update. Rendering can call the runtime. These columns overlap. `longest` is the slowest synchronous runtime call in the action. The browser waits for a frame opportunity after a command. Neither host times the physical monitor.
- **Variation.** Each row groups one action on one host. Check the median, nearest-rank p95, worst sample and count over 50 ms. With fewer than 20 samples p95 is the maximum. A short run is useful for reproducing a stall. Use repeated runs for comparisons.

The default is three fresh runs per application, or one with `--extended`. Use `--web-root` to measure another trusted offline build. The runner uses the packaged files there, so rebuild after changing Go or web code. To compare two versions, alternate the order and hold browser, zoom, DPI, inputs and power settings constant. A fresh context may still benefit from OS file caching and a warm browser process.

`--out` requires a new file. JSON contains full-precision measurements, browser or Go versions and selected numeric guest results. It excludes screenshots, documents, application binaries and local paths. Run `node --test scripts/benchmark.test.cjs` to check validation and statistics without starting any program.
