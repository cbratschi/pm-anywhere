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

## Native comparison of 1.0 and 1.1

I compared [1.0](https://github.com/cbratschi/pm-anywhere/releases/tag/v1.0)
with the [1.1 test build](https://github.com/cbratschi/pm-anywhere/actions/runs/52278829551)
on an Apple M3 Max running macOS 26.6.1. Both ARM64 builds used Go 1.26.0,
their own Unicorn library, one guest processor and identical guest inputs.
The later Intel JIT fix leaves the Apple silicon code path unchanged.

| Task | 1.0 median | 1.1 median | Change in elapsed time |
| --- | ---: | ---: | ---: |
| Bitmap Viewer with the sample gallery | 23.3 ms | 19.9 ms | −15% |
| File Browser with the example files | 74.1 ms | 54.3 ms | −27% |
| Editor+ with `NOTES.TXT` | 34.3 ms | 25.7 ms | −25% |
| Mixomat to its settings dialog | 31.5 ms | 31.6 ms | +0.3% |
| Virtual Pascal building `CONSOLE.PAS` | 3.48 s | 2.31 s | −34% |

Each row uses ten pairs of fresh processes after one warm-up per version.
I reversed the order in each round and timed from process launch through
exit. The four applications ran headless through their first idle state.
These times include the JSON audit and exclude native window drawing.
Each pair reached the same window title with zero unmapped calls.
The compiler prepared its units from the full VP ZIP on every run.
All builds produced byte-identical OS/2 executables.

To repeat the comparison, run these commands in each extracted package.
Leave `PMANYWHERE_UNICORN` unset, use the bundled font in both versions
and choose a new output path for each compile. Leave any prepared
`apps/vp21-local.zip` out of both directories.

```sh
./pm -workplace -headless -audit
./pm -workplace -headless -audit -file-browser
./pm -workplace -headless -audit apps/edp101b2.zip examples/NOTES.TXT
./pm -workplace -headless -audit -member MIXOMAT.EXE apps/mixom200.zip
./vpc -o OUT.EXE web/demos/pascal/CONSOLE.PAS
```

## Browser comparison of 1.0 and 1.1

I ran the [offline desktop benchmark](../scripts/benchmark-web.cjs) on
the same M3 Max in Edge 159.0.4402.72 at 150% display scale. Each version
ran once to warm up, then six times in alternating order. Each run used a
fresh browser context. The 1.0 desktop has no `pendingResize` flag, so
the test checked it only where present. Both desktops ran unchanged.
The PMView Pro 3.23 installer came from a local file, excluding download
time. The table shows medians. The resize row covers 120 steps per version.

| PMView Pro in the browser | 1.0 | 1.1 |
| --- | ---: | ---: |
| Start PMView Pro | 3095 ms | 2133 ms |
| Start a second instance | 2985 ms | 1595 ms |
| Show the first usable file list | 2823 ms | 627 ms |
| Finish both file thumbnails | 2823 ms | 2543 ms |
| Cancel the file dialog | 92 ms | 40 ms |
| Open Solarize | 578 ms | 152 ms |
| Apply Solarize and restore the image window | 404 ms | 556 ms |
| Resize the image window by one step | 100 ms | 55 ms |

Both file timings start at **File → Open**. In 1.1 the names appear and
Cancel works while the two thumbnails are still being decoded. The median
of the longest runtime call per visit fell from 873 ms to 52 ms.
Reopening the dialog took about 61 ms in both versions.

Solarize opens sooner but takes longer after you click OK. The median
of the two steps combined fell from 981 ms to 712 ms. The test verified
that the image changed and Undo restored every pixel.

In Bitmap Viewer, a continuous drag sent one resize to the guest in each
direction, down from 22 on the way out and 24 on the way back. The frame
still tracked the pointer. The final redraw took about 48 ms after release,
up from 29 ms. Separate, individually acknowledged resizes took 33 ms in
both versions.

## Native comparison of 1.1 and 1.2

On an Apple M3 Max running macOS 26.6.1, the native 1.1 release selected one CPU. The 1.2 preview at [6c689a7](https://github.com/cbratschi/pm-anywhere/commit/6c689a7aac085427d9c5885288a14c13f2dde0a9) selected 16. Both ran the same OS/2 binaries with Unicorn 2.1.4. The 1.2 build used Go 1.27.5. Elapsed times below include starting a fresh ARM64 launcher and waiting for it to exit. Each configuration had one warm-up launch. The order was reversed on alternate rounds.

### Parallel work

The [Pascal example](../examples/pascal/THREADS.PAS) starts eight workers. To repeat the longer test, make a copy with `StepsPerBlock = 240000;` and leave the worker count and block count unchanged. Compile each variant once and run that same EXE with both launchers using `-headless`. Omit `-cpus` for each default. Compilation is outside the timed interval. The worker results matched at every setting. The checksums were `438575873` for the original and `155180543` for the longer run.

| Guest CPUs | 3,072,000 iterations, median of 20 | 30,720,000 iterations, median of 10 |
| --- | ---: | ---: |
| 1.1 default, one | 34.90 ms | 156.50 ms |
| 1.2, one | 35.26 ms | 156.68 ms |
| 1.2, two | 37.40 ms | 193.81 ms |
| 1.2, four | 32.99 ms | 149.96 ms |
| 1.2, eight | 32.73 ms | 107.03 ms |
| 1.2 default, 16 | 32.87 ms | 108.16 ms |

The longer job took **30.9% less time** with the 1.2 default, a **1.45× speedup** over 1.1. The original took **5.8% less time**. Eight workers provide at most eight independent calculations. On this host the two-CPU runs were slower than the serial baseline. A guest that synchronizes frequently can spend more time scheduling, copying and checking shared pages than it saves by running instructions in parallel.

### Application startup

These medians cover 20 launches per configuration with `-headless -workplace -audit`. Each launch reached the first idle point with the same title and no unmapped calls. The time includes producing the JSON report and excludes native window creation. Use the default Bitmap Viewer, `-file-browser`, `apps/edp101b2.zip examples/NOTES.TXT` and `-member MIXOMAT.EXE apps/mixom200.zip` for the four rows.

| Program | 1.1 default | 1.2 with `-cpus 1` | 1.2 default |
| --- | ---: | ---: | ---: |
| Bitmap Viewer | 16.98 ms | 16.75 ms | 16.99 ms |
| File Browser | 52.30 ms | 51.16 ms | 51.75 ms |
| Editor+ | 24.23 ms | 23.94 ms | 23.76 ms |
| Mixomat | 29.40 ms | 29.85 ms | 29.45 ms |

The default times differ by less than a millisecond in every row. These applications do little parallel work during startup. The measurements do not establish a speedup for interactive editing, thumbnail decoding or opening a native window.

## Run the same OS/2 program on multiple CPUs

Start with a [native build from source](../README.md#build-from-source). Native sessions select up to 16 processors automatically. Use `-cpus 1` for a serial baseline. Browser desktops use up to four Web Workers when available.

[THREADS.PAS](../examples/pascal/THREADS.PAS) asks OS/2 how many processors are available, starts eight workers with `BeginThread` and waits on event semaphores. Each worker runs 16 blocks of 24,000 iterations. The total stays at 3,072,000 iterations for every processor count. Only the worker limit changes.

[PMTHREAD.PAS](../examples/pascal/PMTHREAD.PAS) uses [PMApp](../internal/vp/pmapp/README.md). Click the client area to start four workers. Click again during the run and resize the window. Look for **Click received while computing** and then **Checksum verified**. Each worker posts progress to the window. Only the PM thread draws. Click once more to repeat the test.

Run these commands from the repository root. The original OS/2 Virtual Pascal compiler is included. Use fresh output names if the files already exist.

### Windows

```powershell
.\release\vpc.exe -o release\THREADS.EXE examples\pascal\THREADS.PAS
.\release\vpc.exe -o release\PMTHREAD.EXE examples\pascal\PMTHREAD.PAS

foreach ($count in 1, 2, 4, 8) {
    .\release\pm.exe -headless -cpus $count release\THREADS.EXE
}

.\release\PMAnywhere.exe -cpus 4 release\PMTHREAD.EXE
```

### Linux and macOS

```sh
CGO_ENABLED=1 go build -o release/vpc ./cmd/vpc
./release/vpc -o release/THREADS.EXE examples/pascal/THREADS.PAS
./release/vpc -o release/PMTHREAD.EXE examples/pascal/PMTHREAD.PAS

for count in 1 2 4 8
do
    ./release/pm -headless -cpus "$count" release/THREADS.EXE
done

./release/pm -cpus 4 release/PMTHREAD.EXE
```

The first line should show the processor count you requested. All eight job values must stay the same. The last line should read `Checksum: 438575873`.

To check a local browser build, place `THREADS.EXE` and `PMTHREAD.EXE` together in `release/`. With the offline test prerequisites installed, run the following on Linux or macOS.

```sh
PMANYWHERE_TEST_THREADS=release node scripts/test-offline.cjs demo --desktop
```

The additional tests check the console result and send a second click and a resize to the PM window during computation. Check the committed turns and replay count as well as the advertised processor count.

### Measure the difference

```sh
go test ./internal/vp -run '^TestVirtualPascalThreads$' -bench 'VirtualPascalThreads|NativeThreadCalculation' -benchtime=7x -count=1 -v
```

The test compiles both programs, checks the calculation against an independent Go implementation, sends input to the PMApp window during a run and verifies its final state. The Pascal benchmark measures a fresh guest from load to shutdown inside the Go process. It excludes compilation. The Go benchmark times only the arithmetic on a single host thread.

On a Ryzen 9 3900X running Windows x64 with Go 1.27.5 and Unicorn 2.1.4, I measured the same `THREADS.EXE` at each setting. The table reports medians from seven fresh launches per setting. I alternated the order between rounds. Elapsed time includes launching and closing `pm.exe`. CPU time sums user and kernel time across the process using Windows `GetProcessTimes`.

| Guest processors | Elapsed | Host CPU time | Speedup |
| ---: | ---: | ---: | ---: |
| 1 | 337.4 ms | 312.5 ms | 1.00× |
| 2 | 220.3 ms | 359.4 ms | 1.53× |
| 4 | 140.4 ms | 359.4 ms | 2.40× |
| 8 | 120.0 ms | 406.3 ms | 2.81× |

At eight processors, the median ratio of CPU time to elapsed time was 3.37. The workers share the process and take turns at OS/2 API calls. Repeating the test inside the Go benchmark took 309, 180, 105 and 86 ms per guest respectively. Each run verified all eight results, with zero retries. The native Go loop took 2.26 ms. The guest still pays for x86 emulation, OS/2 process setup and synchronization.

For an application to benefit, at least two workers must have enough independent x86 work between imports. With PMView Pro 3.23, startup, the request to open a file and one resize produced no parallel groups. The Open measurement ends at the request to the host, before any thumbnail decoding. See [how the scheduler validates shared memory and when it runs serially](runtime.md#multiple-processors-in-one-os2-process).

## Measure indexed video

Run the synthetic [DIVE benchmark](../runtime/dive_test.go) against the native runtime. It creates a 320 × 200 indexed gradient in virtual memory and submits it at the original size and at double width and height. Each iteration expands the palette, writes the virtual framebuffer and saves an independent RGBA image. The timing excludes x86 rendering, audio, the UI and display refresh.

```sh
go test -run '^$' -bench '^BenchmarkDiveIndexedBlit$' -benchmem -count=3 -benchtime=500ms ./runtime
```

On an M3 Max, three runs with one explicit visible rectangle gave medians of 0.119 ms for 320 × 200 and 0.195 ms for 640 × 400. Each blit made six allocations, totaling about 329 KB and 1,092 KB respectively. Use the same host and build settings for comparisons. Include allocations per frame when checking for regressions.

For a separate end-to-end check, run a [local DIVE guest](guide.md#try-doom-for-os2) with effects and music. Count animation frames that contain at least one new image, including just one frame when several images arrive before the next refresh. Record the elapsed time and the 95th percentile of intervals between updates. Keep the tab visible and compare identical scenes at the same size. Check movement and sustained audio separately. Browser CPU throttling helps expose long pauses but cannot predict performance on a specific laptop.

### Browser playback results

Use your own unmodified `dmos219s.zip` with the [video benchmark](../scripts/benchmark-video.cjs). It uses the local `demo/`, Playwright and a Chromium browser that supports a silent Web Audio output. The script checks the archive size and SHA-256, runs offline and saves no guest data. It opens the default episode at 640 × 400, waits for playback to warm up, then applies the CPU slowdown through Chrome DevTools.

```sh
PM_BROWSER=chrome node scripts/benchmark-video.cjs --archive /path/to/dmos219s.zip --slowdown 4
```

Omit `--slowdown` to measure normal speed. Add `--cycles 36` for about a minute of input or `--stationary` to leave the player in place. The default is four cycles of turning, walking, firing and resting. Each run prints one JSON record. `submitted` counts image uploads. `shown` counts animation frames with fresh images. `musicGaps` counts sequencer packets that arrived after the previous buffer ran out. `minimumLeadMS` measures the smallest remaining playback margin. The test checks for nonzero music samples and, during movement, digital effects.

These individual measurements used Chrome 159 on an M3 Max with the OS/2 1.9b beta. Mixomat was also open on the browser desktop. Web Audio ran on the browser clock with speaker output disabled. Every row had zero late music packets.

| CPU slowdown | Input cycles | New frames | Elapsed | Frames/s | 95th percentile interval | Longest interval | Minimum music lead |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| None | 4 | 232 | 6.698 s | 34.6 | 33 ms | 50 ms | 82.0 ms |
| 2× | 4 | 233 | 6.716 s | 34.7 | 33 ms | 50 ms | 68.7 ms |
| 4× | 4 | 231 | 6.823 s | 33.9 | 50 ms | 83 ms | 59.3 ms |
| 6× | 4 | 196 | 7.146 s | 27.4 | 67 ms | 117 ms | 28.7 ms |
| 4× | 36 | 2,130 | 61.502 s | 34.6 | 33 ms | 83 ms | 40.7 ms |
| 6× | 36 | 1,783 | 63.240 s | 28.2 | 50 ms | 117 ms | 30.0 ms |

A repeat with the 1.2 offline desktop after the Export and focus changes showed 2,125 new frames from 2,130 submissions in 61.372 s at 4× slowdown. Chrome 159.0.8154.113 displayed 34.6 frames/s with a 33 ms 95th percentile interval and an 83 ms maximum. Music and digital effects were both present. The minimum music lead was 40.7 ms with no late packets.

A separate comparison used a stationary scene at 4× slowdown, generated guest PCM and bypassed Web Audio in both runs. Before the changes to x86 execution, scaling, menus and scheduling, the browser showed 145 frames in 6.702 s (21.6 frames/s). Afterward it showed 234 in the same interval (34.9 frames/s), a 61% increase. The 95th percentile interval fell from 67 to 33 ms. The animation-frame counts measure presentation opportunities. They cannot establish physical display latency or speaker quality.
