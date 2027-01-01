# Measuring responsiveness

Run these commands from the checkout. The first run exercises the four bundled applications in the offline desktop. It needs Node.js, Playwright and a browser. The demo itself still opens with a double-click.

```sh
npm install --no-save --package-lock=false playwright
node scripts/benchmark.cjs --runs 1
```

The default browser is Edge on Windows and Playwright Chromium elsewhere. Use `npx playwright install chromium` if needed. The `PM_BROWSER` environment variable also accepts `firefox`, `webkit` or an installed Chromium channel. Install the corresponding Playwright browser before disconnecting.

## Sustained DIVE and PM painting

Run the native allocation benchmarks with a warmed guest and the default Go collector.

```sh
go test ./runtime -run '^$' -bench '^(BenchmarkDiveIndexedBlit|BenchmarkClientPaint|BenchmarkBitmapResize|BenchmarkPMCommand)$' -benchmem -benchtime=250ms -count=5
```

The DIVE upload cases release each image after synchronous consumption. The
other DIVE cases retain ownership, so each frame needs independent storage.
Native and WebAssembly hosts can return only the exact DIVE frame they
finished copying. The next destination must remain distinct from the current
source, including during partial updates. Ordinary GPI pictures stay owned
by their viewers. The PM panel has 30 buttons, clipped marks and a dotted
focus rectangle at 150% scaling. It reuses the destination surface.

The following are medians of five alternating runs on an Apple M3 Max
against `c73ca2e` with `GOGC=100`. Each run warmed ten paints, forced a
collection before measuring, timed individual operations with a monotonic
clock and sampled Go allocation and collection counters around the loop.
Both runs used the same synthetic input. Times exclude display refresh,
upload to the window system and application simulation.

| Work per run | Mean time before / after | 99th percentile before / after | Go bytes per paint before / after | GC cycles before / after |
| --- | ---: | ---: | ---: | ---: |
| 1,200 indexed DIVE frames, 320×200 to 640×400 | 189 / 140 µs | 342 / 156 µs | 1,092,410 / 176 | 300 / 0 |
| 6,000 full panel paints | 63.8 / 39.7 µs | 78.0 / 44.3 µs | 12,124 / 0 | 22 / 0 |
| 6,000 partial panel paints | 27.8 / 16.0 µs | 46.8 / 16.5 µs | 9,940 / 0 | 22 / 0 |

In a separate Bitmap Viewer window resize benchmark, allocation fell from
22,928 to 7,144 bytes per operation. Resize is occasional work. These results
do not predict frame rates for a game or collection frequency in a full
application. The runtime keeps the standard Go garbage collection settings.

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

Use `--host native` for a Go and Tk run without Playwright. It builds a temporary test executable, starts one process per sample and removes that executable at the end. Windows uses a separate desktop for the test windows and leaves your own windows alone. The default Windows library locations are `release/tk` and `release/unicorn.dll`. Set `PMANYWHERE_TK_DIR` and `PMANYWHERE_UNICORN` to use a different build. On macOS and Linux, a temporary link beside the test executable makes the checkout's `release/lib/pm-anywhere` bundle available for the run. A checkout without that bundle uses system library lookup. Both hosts need a graphical session and may display the test windows. Keep the machine idle and leave those windows alone while measuring.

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
./pm -vpc -o OUT.EXE web/demos/pascal/CONSOLE.PAS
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
.\examples\pm.cmd -vpc -o release\THREADS.EXE examples\pascal\THREADS.PAS
.\examples\pm.cmd -vpc -o release\PMTHREAD.EXE examples\pascal\PMTHREAD.PAS

foreach ($count in 1, 2, 4, 8) {
    .\examples\pm.cmd -headless -cpus $count release\THREADS.EXE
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


## Native x86 writable data pages

Unicorn 2.1.4's dirty-store slow path repeatedly looks up the backing memory region even for ordinary writable data with no executable permission. The optional native engine patch caches those writes after the first store. It leaves executable pages, memory/TLB hooks and memory snapshots on the original path; adding a hook or changing permissions invalidates the cached entries before the operation. The build recipe enables it on Apple silicon only pending testing on other hosts. It does not change the guest ABI, OpenGL renderer or guest binaries.

On the Apple M3 Max, alternating the patched and previous engine with the same native Metal renderer, generated API thunks and original Mesh Tool scene gave these results. Each run rendered 400 orbit frames, with 18,709,600 thunk calls across 22,000 batches and 401 successful hardware submissions, with no fallback. The final screenshot hashes matched exactly. The timing includes guest execution and rendering, not desktop refresh or physical display cadence.

| Workload | Previous | Writable-data cache | Improvement |
| --- | ---: | ---: | ---: |
| Mesh Tool, 400 frames | 62.6 fps | 130.0–132.6 fps | 2.08–2.12× throughput |
| Startup benchmark, median of three | 4.429 ms | 4.082 ms | 7.8% less time |
| PM command benchmark, median of three | 17.084 µs | 12.711 µs | 25.6% less time |
| Bitmap resize benchmark, median of three | 66.124 µs | 54.423 µs | 17.7% less time |

The general benchmarks used the CPU renderer, identical thunk settings, three runs per engine and 500 ms per run. The separate [synthetic engine regression](../scripts/test-unicorn-data-tlb.c) verifies that optimized stores do not bypass a subsequently installed bounded write hook, changed permissions, executable code invalidation, cross-page protection or memory snapshots. Run the native runtime tests against each library using an absolute `PMANYWHERE_UNICORN` path. The original Mesh Tool fixture is private and must not be distributed.

### Native queued presentation benchmark

With the private original Mesh Tool archive and `2101.3DS` in a single fixture directory, build the desktop test executable and run the queued-input benchmark. The same native event dispatch, frame upload and synchronous Tk idle draw are exercised without physical keyboard injection. It checks 120 distinct frames and reports mean guest/host dispatch and idle drawing times separately. This deliberately forces each frame through the idle redraw, so it does not measure monitor refresh, input latency, or frames actually scanned out.

```sh
go test -c -o release/desktop-presentation-benchmark.test ./internal/desktop
cd internal/desktop
PMANYWHERE_GL_FIXTURES=/absolute/private/fixture/directory \
PMANYWHERE_UNICORN=/absolute/path/to/libunicorn.2.dylib \
PMANYWHERE_GL_GPU=metal PMANYWHERE_API_THUNKS=1 PMANYWHERE_GL_FAST=0 \
PMANYWHERE_GL_UI_TEST=benchmark ../../release/desktop-presentation-benchmark.test
```

Two alternating runs per engine on the M3 Max, with identical guest inputs and 5,612,880 generated API calls in 6,600 batches per run:

| Engine | Queued render sequence | Mean dispatch | Mean synchronous Tk idle |
| --- | ---: | ---: | ---: |
| Previous native engine | 34.9–35.1 frames/s | 15.97–16.06 ms | 11.77–11.82 ms |
| Writable-data TLB engine | 48.5–48.7 frames/s | 7.95–7.97 ms | 11.78–11.83 ms |

The engine improvement halves dispatch time; it does not change Tk's synchronous idle redraw. The native rendering stage now limits the forced redraw benchmark. Physical screen cadence still requires a visible, focused desktop measurement. Isolated trials of reusable Metal allocations (about 3% in headless throughput), shared color-texture readback (slower), direct INT3 return and fused callback setup (small/no consistent general improvement), and fully compositing the high-DPI client to a single Core Animation layer (25.7 queued frames/s instead of about 48) were not integrated. The next design should decouple the guest frame from native redraw and preserve separately rendered PM text/controls and input, rather than resampling the entire client on the CPU.

### Optional independent native GL presentation layers

On Apple silicon, `PMANYWHERE_GL_PLANES=1` selects a clipped, noninteractive Core Animation view for eligible plain full-client OpenGL frames. The base texture's original-resolution RGBA image and each retained device-resolution text strip have independent native layers, preserving guest text alignment without resampling the entire client in Go. Native PM controls, icons, dialogs, popups, non-GL content and contexts that cannot use the plane retain the Tk composition path. The setting is opt-in pending physical desktop review. Other hosts and DIVE video retain their existing paths.

On the same optimized engine and same 120-frame native queued benchmark, two alternating Tk runs took 2.43–2.48 s (48.4–49.4 frames/s); the independent layers took 1.138–1.140 s (105.3–105.5 queued frames/s). Mean dispatch was 8.76–8.83 ms, and the synchronous Tk idle operation took less than 1 µs because it had no client redraw pending. The GPU still submits asynchronously to the compositor; this does not establish how many different frames reach a physical display.

Native test-client captures at 1920 × 1260 (3× the logical dimensions) matched exactly outside the changing FPS readout: 2,418,391 of 2,419,200 pixels matched, and all 809 differing pixels were inside the FPS text. The layered test also verifies text layer trimming/restoration, fallback to Tk for an unsupported icon, reactivation, the separate native system menu, and a guest/window resize. The original GL Logo pointer-input test passed. Run the same benchmark command above with `PMANYWHERE_GL_PLANES=0` or `1` for a matched comparison; optionally specify `PMANYWHERE_GL_CLIENT_CAPTURE=/absolute/private/test-client.png` to capture only the original test client's own AppKit view after timing. Never distribute captured private fixtures. Full native tests, vet, and build-only Windows/Linux checks passed; physical input and scanout still require a visible desktop check.

### Native DOOM game-clock comparison

Use the original checksum-verified private `apps/dmos219s.zip` with the optional native runtime benchmark. A fresh virtual drive starts the default New Game at 640 × 400, turns using the normal guest input API, and counts 120 new DIVE frames. Audio packets are discarded without playing or saving them. Each Run is timed separately from its scheduled sleep and discarded audio. The workload obeys the game's pacing, so reported dispatch time is more informative than FPS; it is not a fixed instruction workload or a physical display measurement.

```sh
PMANYWHERE_DOOM_BENCH=1 PMANYWHERE_API_THUNKS=1 \
PMANYWHERE_UNICORN=/absolute/path/to/libunicorn.2.dylib \
go test ./runtime -run '^TestDoomNativePerformance$' -count=1 -v
```

Two alternating runs per native engine on the M3 Max: the previous engine delivered 35.05–35.26 frames/s and spent 15.18–15.37 ms per frame inside Run; the writable-data TLB engine delivered 35.10–35.11 frames/s and spent 10.58–11.01 ms per frame (about 29% less dispatch time at the same ~35 Hz game cadence). The independently layered OpenGL presentation option does not alter DIVE. DIVE's host palette conversion still runs on the CPU; its native video layer handles display/compositing.

**Clock rollover under investigation.** Two native engines stopped in the transition into a new game after a change of minute. In an isolated test, only the timestamp returned to the guest was shifted. The host scheduler kept its normal clock. Of 20 runs crossing from second 59 to second 0, 14 exhausted the existing 30 million instruction allowance after `DosGetDateTime`. All 20 matched runs crossing from second 15 to 16 succeeded. These samples varied the crossing time from 40 to 400 ms after the first guest clock read. A rollover outside the transition could succeed.

The guest register value of −2,099 at the stop is consistent with a calculation using only seconds and hundredths at 35 ticks per second. [IBM's clock specification](https://ftpmirror.your.org/pub/misc/bitsavers/pdf/ibm/pc/os2/OS2_2.x/IBM_OS2_2.0_Technical_Library_1992/S10G-6263-00_OS2_2.0_Control_Program_Programming_Reference_199203.pdf#page=140) gives minutes and seconds separate fields. Compare on OS/2 using [MM03](os2-checks-1.3.md#application-comparisons) before attributing this to the original program. Keep the normal wall clock and execution bounds. Report any failed runs separately from successful frame timings.

### Optional batched indexed DIVE transfer

The native Apple silicon `PMANYWHERE_DIVE_BATCH=1` experiment combines the indexed palette expansion and the ordinary Unicorn guest framebuffer row writes in one native call. The guest still receives the same BGR4 rows, the immutable host snapshot still receives RGBA, and clipping/crop/scale orientation use the same precomputed source coordinates. It does not map guest pointers into the host or require a GPU transfer. Only fully covered indexed screen frames take this path; partial visible-region, direct-color and offscreen blits retain the reference Go implementation. The default non-batched path retains its original allocation count. Other hosts, including WebAssembly, do not select the native batch.

Three alternating synthetic native runs per mode, 500 ms per run, same M3 Max and optimized Unicorn:

| DIVE workload | Reference median | Batched median | Speedup |
| --- | ---: | ---: | ---: |
| Indexed 320 × 200 | 116.7 µs | 55.2 µs | 2.11× |
| Indexed 640 × 400 | 187.1 µs | 120.2 µs | 1.56× |

The actual DOOM game remained at ~35 fps and its guest dispatch measurements overlapped (10.74–10.99 ms without batching, 10.42–10.79 ms with batching). A separate sampled run confirmed 120 native indexed batches for 120 new frames. The DIVE change optimizes transfer overhead, not the guest's software renderer. Profiling still identified Unicorn's x86 condition-code helpers, instruction-count hook and exit checks as native CPU costs. A GPU palette kernel would not remove these and would still need to keep the guest framebuffer coherent.

The exact native parity regression compares the complete BGR4 screen including untouched guard bytes, opaque host RGBA, padded source stride, nonzero source/destination origins, unscaled/doubled/fractional/reflected and clipped frames, and the reference partial-visibility fallback. Use:

```sh
PMANYWHERE_DIVE_BATCH=1 PMANYWHERE_UNICORN=/absolute/path/to/libunicorn.2.dylib \
go test ./runtime -run '^TestDive' -count=1 -v
```

Native tests, vet, Windows/Linux amd64 build checks and WebAssembly test compilation passed. The feature remains opt-in for review.

### Opt-in trusted device-hook block counting

The native Unicorn block-counter optimization deliberately falls back to instruction-by-instruction counting when a guest installs hooks that might redirect, stop, or recursively enter its CPU. The tested DOOM archive has no executable-writable objects but installs two I/O permission-level port callbacks, which previously disabled block counting. PM Anywhere's actual sound callbacks only manipulate device state. The Apple silicon build can now explicitly identify the two exact IN and OUT hook handles using the private engine extension. All other hooks/protection conditions still use the established conservative checks, and adding any instruction hook revokes that trust. The opt-in setting `PMANYWHERE_PORT_BLOCK_COUNT=1` only activates when the loaded library supports the private extension; a refusal leaves the original counting path. Never enable this contract for arbitrary callbacks that can redirect or stop guest execution.

In alternating runs on the same native test engine (DIVE batch enabled), DOOM's dispatch per 120 new video frames was 10.48–10.93 ms with the original counting fallback versus 6.60–7.29 ms with explicitly trusted port callbacks. Startup was 101.6–127.9 ms versus 33.8–34.4 ms. Actual game cadence remained about 35 Hz. The [synthetic exact-count test](../scripts/test-unicorn-port-count.c) verifies each instruction boundary, repeated single-instruction resume, IN/OUT data and counts, late code trace, rejection and revocation on a new untrusted port hook, including warmed translations. The native suite, sound-device/isolated ports tests, previous native data-page safety harness, vet, Windows/Linux build checks, and WebAssembly test compilation passed. The extension remains opt-in for independent review before default activation.

For the same silent local original fixture, run the native DOOM comparison above with `PMANYWHERE_DIVE_BATCH=1` and compare `PMANYWHERE_PORT_BLOCK_COUNT=0` or `1` against the identical new engine library.

### Inline native x86 exit checks on Apple silicon

The previous engine emitted a host helper call after a guest memory access just to test for a pending execution exit. The AArch64 emitter now emits the exact same flag load and branch over the helper when the flag's sign bit is clear. The slow case still uses the original call, with the existing register synchronization and recovery code. This changes neither guest instruction counting nor memory callback/fault semantics. The recipe compiles the change only for Apple silicon; other native targets and WebAssembly remain unchanged.

In the initial private A/B study (same trusted port/count and indexed-DIVE batch settings), DOOM's per-frame dispatch went from 7.41–7.65 ms to 5.42–5.45 ms. Repeating with the exact pinned recipe-built engines on an idle M3 Max gave 5.79–6.24 ms (previous) and 4.86–4.88 ms (inline), paired frame count 120 and approximately 35.1 frames/s for both. A further integrated run gave 6.60 ms, so processing time varies with host load. At the final matched 4.87 ms, the guest dispatch uses about 17% of the 28.6 ms game-tick interval; the original measured 15.2–15.4 ms consumed about 53%. DOOM's gameplay clock is not an uncapped display benchmark.

Original Mesh Tool, same 400 headless frames and exact API count: 130.2–132.2 fps (previous) versus 145.5 fps (inline), identical screenshot hash and zero hardware fallback. The final queued native desktop benchmark using independent GL presentation layers measured 101.7 frames/s before and 117.3 frames/s afterward (not physical scanout). Small generic PM command/startup benchmarks were noisy and do not establish a material improvement by themselves.

The [synthetic exit regression](../scripts/test-unicorn-inline-exit.c) produced 42 byte-for-byte matching guest register, memory, return-code and callback-count outcome records across the previous and inline engines, including memory hooks that stop execution and missing-page maps, protection failures and exact count boundaries. Existing trusted-port and data-page safety harnesses also passed. Full native tests, vet, Windows/Linux cross-builds and WebAssembly test compilation passed. The native samples now predominantly contain generated JIT code rather than repeated exit helpers; the next major CPU comparison should be a separate alternative dynamic translator proof of concept with identical guest semantics and inputs.

### Time to the first native window

On an M3 Max, two paired launches each of Bitmap Viewer, File Browser, Editor+ and Mixomat compared the previous startup path with exact Core Text family matching and deferred fallback Dock icon setup. Both used the same terminal, engine and 144 DPI setting. Each pair had identical logical API call counts for all 17 measured steps, including startup, pointer movement and resizing.

| Median across eight launches per build | Before | After |
| --- | ---: | ---: |
| First host render | 523.44 ms | 245.28 ms |
| Whole measured open step | 548.73 ms | 279.22 ms |

The host render time fell by 53%. These short runs include warm caches. The open step includes guest preparation and execution. It excludes process creation and physical display refresh. Reproduce with a terminal attached because redirecting standard input changes the startup environment.

### Independent native checks

The Apple silicon comparison used the original Mesh Tool and the same 400-frame input on both sides of the API thunk corrections. Three alternating pairs gave median rates of 146.2 and 146.8 frames/s with the same final picture and 46,853 logical calls per frame. The corrections cover short stack ranges, segment selection and instruction limits. The small difference between the rates is within run-to-run variation.

Two more 120-frame runs per presentation path measured 50.5–50.8 frames/s through Tk and 114.9–116.3 frames/s through the separate layers. Both paths received queued input. Screen refresh and device latency still require a physical test. The separate silent DOOM run measured 15.73 ms per frame on the original engine and 5.77 ms with the experimental engine settings. Both observed the game clock described above.

One engine contract check remains open. In both the prior library and the optimized test library, a warmed translation could survive an execute-permission change made through `uc_mem_protect` with the stop address set to zero. Restoring permission after rewriting the page could then return the earlier value. The same check with an explicit nonzero stop passed. The current PM runtime does not change permissions through this API. Recheck revocation, writes and subsequent instruction fetches before using that path or widening the optimization.

## BillardGL and x87 arithmetic

Use the same original OS/2 release for both paths. The 2012 archive
contains a WarpMesa application that renders in the guest and presents
through DIVE, and an IBM OpenGL beta that sends drawing commands through
PGL. They exercise different parts of the emulator. All of the following
figures are local measurements on one M3 Max.

### Where the time goes

With the 640 × 480 WarpMesa build, 45–52% of the sampled CPU stacks during
loading and play included an x87 helper. The named block-count check
appeared in roughly 6%. These are sample shares. Inlined work and
unidentified JIT code prevent an exact accounting of the total cost.
[Unicorn 2.1.4's x86 floating-point helpers](https://github.com/unicorn-engine/unicorn/blob/2.1.4/qemu/target/i386/fpu_helper.c#L415-L423)
use `floatx80_add` and `floatx80_mul`. Caching a translated loop saves
translation work. Each iteration still performs the extended-precision
arithmetic, conversion and rounding that the guest requested.

The [transform benchmark](../runtime/cpu_transform_test.go) uses a
4 × 4 matrix and two alternating vectors. Each version executes 51 scalar
x86 instructions per transform on exactly representable data. The test
uses a fresh engine for each mode, warms its code cache and checks both
output vectors, the loop counter, pointers and final trap. Select the
native library for the first command. The second uses the ordinary web
CPU in `web/vendor` through Node.js.

```sh
go test ./runtime -run '^$' -bench '^BenchmarkGuestTransform$' -benchtime=300ms -count=5
GOOS=js GOARCH=wasm go test -exec 'node ../scripts/wasm-exec.cjs' -run '^$' -bench '^BenchmarkGuestTransform$' -benchtime=300ms -count=5 ./runtime
```

The table reports the median nanoseconds per vector across five samples,
with 16,387 transforms per iteration.

| Execution mode | x87 with single-precision inputs and outputs | Integer control |
| --- | ---: | ---: |
| Native, counted | 249.9 | 31.33 |
| Native, timer only | 256.7 | 33.15 |
| Wasm under Node.js, counted | 4,048 | 2,844 |

The timer-only control includes timer setup. It did not accelerate this
loop in either native run. The earlier five-sample native medians were
249.1 ns counted and 262.7 ns timed for x87. Changing the instruction
mix had a larger effect on native execution, about 8×, than on the
ordinary Wasm CPU, about 1.4×. The browser benchmark retains its required
instruction budget and does not use the DIVE integer path. The integer
control cannot replace guest floating-point code. Compare future CPU
backends with x87 rounding, exception, stop and resume tests before
extrapolating from integer throughput.

### Comparing x87 implementations on Apple silicon

On an M3 Max, the native PM benchmark and the isolated FEX research
adapter ran the same 142 bytes from `transformCode(true)`. Each measurement
used one warmup, then five samples of 80 runs with 16,387 transforms per
run. The 6,554,800 timed vectors per mode all passed the exact matrix
checks. Each run ended at the instruction after INT3 with both result
buffers, the counter and the alternating pointers checked outside the timer.

| Backend and mode | Median ns/vector | Precision checks passed |
| --- | ---: | ---: |
| PM Unicorn 2.1.4, counted | 254.3 | 4/4 |
| PM Unicorn 2.1.4, timer only | 262.4 | Same arithmetic backend |
| FEX research adapter, automatic | 9.77 | 2/4 |
| FEX research adapter, forced 64-bit | 9.46 | 2/4 |
| FEX research adapter, forced 80-bit | 1,105.56 | 4/4 |

`TestX87TransformPrecision` runs a separate pass through the same loop
after FNINIT. The rows check cancellation, rounding just above a binary32
midpoint and two exact ties. The expected REAL4 bit patterns are
`3f800000 3f800001 3f800000 3f800002`. Both reduced modes returned zero
for the first row and `3f800000` for the second. Full x87 precision kept
the unit in `(2^60 + 1) - 2^60` and the extra term in `1 + 2^-24 + 2^-54`.
The same precision test passed in the web runtime under Node.js.

The comparison used the private bounded-execution adapter based on Neo98
`c294a096` and FEXCore `e2f973fe`. It measures this arithmetic loop only.
The faster reduced mode changes results. Four matching outputs in the
full precision mode leave other rounding modes, exceptions and complete
application behavior to verify. The shipping CPU selection is unchanged.

```sh
go test ./runtime -run '^TestX87TransformPrecision$' -bench '^BenchmarkGuestTransform$/^x87$' -benchtime=80x -count=5
```

### Exact x87 fast paths in an isolated build

A separate M3 Max trial specialized widening of normal REAL4 operands,
products that fit exactly in the active precision and full-precision
addition of zero. Unsupported inputs and rounding cases continued through
the original SoftFloat helpers. Both builds used the same PM instruction
budget and the same Unicorn 2.1.4 sources before these experimental edits.

| Workload | Reference ns/vector | Trial ns/vector | Throughput ratio |
| --- | ---: | ---: | ---: |
| Original matrix, counted | 258.6 | 168.5 | 1.53× |
| Original matrix, timer only | 261.4 | 173.6 | 1.51× |
| Dense matrix, counted | 254.7 | 191.2 | 1.33× |

The dense reflection matrix used `I − vvᵀ/15` with `v = (1, 2, 3, 4)`
to avoid zero coefficients. Both output buffers matched bit for bit.
A separate differential check covered 127,104 operand and control-word
combinations, including all four rounding directions, three precision
settings, signed zero, subnormals, infinities and NaNs. The REAL4 and
extended results and status words matched across both builds. The
experiment remains private. It did not replace the bundled library or
measure game frame rates.

### Playing through a shot

Set `PMANYWHERE_TEST_BILLARDGL` to a private `bgl_120131.zip`. For the
IBM path, also set `PMANYWHERE_TEST_GLUT` to a local ZIP containing the
original IBM Gold `GLUT.DLL` at its root. The [guest tests](../runtime/billardgl_test.go)
verify the archive and toolkit separately. Keep both out of Git and
public packages.

```sh
go test -count=1 -v -run '^TestOriginalBillardGL$' ./runtime
go test -count=1 -v -run '^TestBillardGLPGL$' ./runtime
GOOS=js GOARCH=wasm go test -count=1 -v -exec 'node ../scripts/wasm-exec.cjs' -run '^TestBillardGLPGL$' ./runtime
```

The DIVE check follows the 2D acceleration prompt through two live
frames. A separate native input run reached its first live frame in
50.9 s and frame 130 in 80.7 s. A shot reached the end of its long
window procedure and the balls moved. This path remains slow.

The IBM test counts distinct front buffers at 632 × 454. It dismisses the
splash, clicks **Training → 8-Ball**, places the white ball and plays a
shot. The test checks the table and subsequent motion in a region away
from the FPS counter. Frame 21 is the first comparison point, during
the splash. Subsequent timing includes worker waits and input intervals.

| IBM OpenGL path | Time to frame 21 | Subsequent guest frames/s |
| --- | ---: | ---: |
| Native before the lighting change, two runs | 2.77–2.89 s | 41.0–41.5 |
| Wasm under Node.js before the lighting change, one run | 23.71 s | 6.5 |
| Native after the lighting change, one run | 2.78 s | 42.9 |
| Wasm under Node.js after the lighting change, one run | 23.54 s | 6.5 |

All five runs reached the same 189,385 API calls and identical RGBA
pixels at frame 21. In a separate before/after replay that saved PNGs
at each input step, the same IBM executable improved from 6.00 s and
11.2 frames/s to 2.77 s and 41.3 frames/s. Both versions of that replay
made 189,405 calls at the comparison point and produced the same PNG.
It polled once more between early frames. The baseline already allowed
the texture names necessary to start the program. The comparison
includes triangle clipping, texture sampling and worker pacing changes.
A separate image comparison covered 692,720 texture samples and 408
draws with identical output. None of these rates measures monitor
scanout or physical input latency.

In a follow-up, the vertex lighting loop read light records in place.
The previous loop copied all eight records before checking which were
enabled. Median time to light a vertex with one active light dropped from
118.6 to 46.75 ns. The component values matched bit for bit across 15,000
lighting configurations. Repeating the guest test in the order old, new,
new, old yielded 40.8, 43.0, 43.0 and 41.9 frames/s. The reference frame
and API count matched in all four runs.

When a local installation already has the two prepared guest directories
in ZIP form under `release/guest/billardgl`, the checkout can launch
either version. The IBM archive `bgl-ibm.zip` needs the unchanged
`betas/bgl_os2.exe` at its root alongside `GLUT.DLL` and the original data
tree. Leave the WarpMesa DLLs in the original archive.

```sh
sh examples/run.sh billardgl
sh examples/run.sh billardgl-dive
```

The [offline browser suite](../scripts/test-hobbes.cjs) also checks the
IBM build when the [private test pages](coverage-1.3.md) include
`billardgl.html`. Mount the ZIP as a folder and select `bgl_os2.exe`.
The test clicks through the original menus, presses Space three times
to place the cue ball, aim and set power, then presses T once to shoot.
It waits for four changes in the upper part of the table, outside the
frame counter and controls. In Chrome the calculation between pressing
T and the next frame took several seconds. The previous frame remained
visible while the worker was running.

## Alternative 32-bit CPU translation study (Apple silicon)

The native Windows x64 release also uses Unicorn 2.1.4 (a 64-bit DLL with the
32-bit x86 guest engine); it does not execute OS/2 code directly. The same
guest CPU contract should apply to every backend.

The synthetic [throughput probe](../scripts/test-cpu-throughput.c) runs two
fixed 32-bit x86 instruction loops, with 12 million arithmetic instructions
and 18 million indexed-memory instructions over 64 KiB of data. It compares
registers and a memory fingerprint with an independently compiled native C
implementation. Initialization, checksum calculations and the warm-up
iteration are excluded from the measurements. This is not an OS/2 application
or frame-rate benchmark.

A separate experimental reference used [FEXCore at e2f973f](https://github.com/FEX-Emu/FEX/tree/e2f973fe931e6dc2ce523795e51ca1ac3ca85816)
with the Darwin port from [Neo98 at c294a09](https://github.com/horvath456/neo98/tree/c294a09605c224d7f4f42a995256547b1876ccd4).
The original FEX source is MIT-licensed and the Neo98 adapter and its patches
must undergo a separate license review; no Neo98 code has been integrated
into PM Anywhere. Both references ran natively on the M3 Max in the same
restricted experimental process sandbox, using only synthetic instructions.
Alternating two runs of five measured samples per backend gave:

| Workload | Optimized Unicorn | FEX reference | Native C (Unicorn / FEX process) | FEX speedup |
| --- | ---: | ---: | ---: | ---: |
| Integer arithmetic | 4.844 ms | 2.160 ms | 2.395 / 2.165 ms | 2.24× |
| Indexed memory | 9.052 ms | 1.686 ms | 1.588 / 1.551 ms | 5.37× |

Median elapsed time, identical guest inputs and checksums. Arithmetic:
`80f5a99b:05e6a6a3:0:0000000000000000`. Memory:
`f2ef50a2:3635598d:1152:da9281fa62a43bcb`. Unicorn stops at the precise
instruction budget; the reference stops at the known end PC instead. CPU
frequency varied across rounds. No OS/2 program has run on the reference
backend, and these results cannot predict application speedup.

The [CPU contract probe](../scripts/test-cpu-contract.c) exposes eight
observable cases to compare with alternative engines:

| Case | Current Unicorn | FEX reference |
| --- | --- | --- |
| Read from read-only page | Reads expected value | Same |
| Write to read-only page | Protection fault | Same |
| Read or write unmapped page | Fault | Same |
| Write crossing into read-only page | Fault, read-only neighbor unchanged | Same |
| Fetch from non-executable guest page | Execute protection fault | Incorrectly executes |
| Execute exactly one instruction | One executed | Three executed |
| Unhandled INT3 followed by INC | Stops at trap boundary | Executes INC |

In the reference, rebasing and explicit data-page checks protect neighboring
4 KiB guest pages within a 16 KiB macOS host page in the tested cases. This
is not proof of full isolation. Exact budgets, execution permissions,
API traps, 16-bit support, segment and FS/TIB semantics, context switching,
fault recovery, self-modifying code and host-memory isolation must be
validated before any replacement. Both probes were compiled against the
latest private Unicorn library with warnings enabled; all checksum checks
passed and the eight contract output records matched the original suite.

[Box64 at da7b268](https://github.com/ptitSeb/box64/tree/da7b2685679f678a01fe9bdcf5e8159e97ac8b3c)
is another MIT-licensed ARM64 dynamic translator. Box32 support is enabled
by default; the documented M1 configuration targets Asahi Linux. A native
Darwin CMake configure attempt with M1, Box32 and libbox64 enabled failed at
the Linux libc obstack layout check. The public libbox64 API embeds x86-64
ELF libraries rather than exposing a raw 32-bit guest CPU. The separate
WOWBox64 target builds a Windows ARM64 PE DLL for x86 execution and may be
a useful starting point for a native CPU-only port; it still depends on
Windows-specific runtime and memory services. No native Darwin execution
or comparable performance measurements have been obtained for Box64.
See [upstream build instructions](https://github.com/ptitSeb/box64/blob/da7b2685679f678a01fe9bdcf5e8159e97ac8b3c/docs/COMPILE.md).

Keep the verified Unicorn backend while developing alternatives behind a
separate CPU adapter. First establish the contract and license suitability,
then compare OS/2 applications and API crossing overhead on the same host.

To compile the independent Unicorn probes on Apple silicon, use the
headers of the pinned source and the corresponding built dylib:

```sh
clang -O3 -Wall -Wextra -Werror -I"$UNICORN_INCLUDE" \
    scripts/test-cpu-throughput.c "$UNICORN_LIBRARY" \
    -Wl,-rpath,"$(dirname "$UNICORN_LIBRARY")" -o /tmp/pm-cpu-throughput
clang -O3 -Wall -Wextra -Werror -I"$UNICORN_INCLUDE" \
    scripts/test-cpu-contract.c "$UNICORN_LIBRARY" \
    -Wl,-rpath,"$(dirname "$UNICORN_LIBRARY")" -o /tmp/pm-cpu-contract
/tmp/pm-cpu-throughput
/tmp/pm-cpu-contract
```

The contract probe prints the return code, stopping PC, EAX and EBX, and
neighbor checksum value; compare the output before treating another
backend as equivalent.

### Synthetic API boundary comparison and CPU contract follow-up

The original guest import stubs are INT3 followed by RET. A synthetic loop
exercises 50,000 such calls, verifying the guest PC, return address, ESP,
ECX, EAX, final state, number of calls and CPU entries. The native Go probe
also requests a nonzero instruction budget. No application API or guest
application is involved. In each mode, two alternating runs of five samples
were measured after warm-up on the same M3 Max; the figures are medians.

The first experiment used a nonzero end PC. That makes Unicorn invalidate
translated blocks at the exit address after every run (see
`resume_all_vcpus` in Unicorn 2.1.4), which is unlike PM Anywhere's normal
`untilTrap = 0` execution. It overstated the potential speedup. The corrected
probe uses a separate INT3 return sentinel and no end PC:

| Engine and handling path | ns/call |
| --- | ---: |
| Unicorn, C, external INT3 stop and resume | 292.9 |
| Unicorn, C, internal interrupt hook | 166.1 |
| FEX reference, C, external INT3 stop and resume | 106.25 |
| FEX reference, C, internal interrupt hook | 100.25 |
| FEX reference, C, pre-instruction gate with external stop | 132.4 |
| FEX reference, C, pre-instruction gate with internal handler | 42.15 |
| Unicorn, Go, separate external frame accesses | 597.8 |
| Unicorn, Go, fused external frame read | 460.95 |
| Unicorn, Go, internal callback with separate frame accesses | 485.5 |
| Unicorn, Go, internal callback with fused frame read | 375.2 |

The pre-instruction reference hook advances past INT3 before exposing the
same PC and stack contract; the interrupt hook observes the actual INT3.
The external mode enters the engine 50,001 times, while the internal mode
does so once. The native Go external fused frame probe is illustrative, not
the exact production bridge: PM Anywhere also fuses the run and reading the
flat frame into a single cgo crossing. The measured 1.23× Go improvement
does not establish a production performance gain. Callback reentrancy,
waiting APIs, guest exceptions, thread/segment state and bounded scheduling
still require tests. FEX is approximately 2.76× faster for the raw external
C stop/resume case, but the test does not exercise exact FEX budgets.

A second, separate FEX reference experiment corrected its decoder's
read-permission check to check execution permission; it also invalidated
cached translations on permission changes. Its cross-page fetch fault
prototype records the denied instruction byte and invalidates a faulting
translation when either page is mapped or protected. Eleven synthetic
fetch results now match current Unicorn exactly: initial executable
fetch, non-executable adjacent page, execution revoked after warming,
execute-only grant, neighbor grant, unmapped fetch, instruction split
across a page boundary with permission denied/granted/revoked, and an
unmapped second page followed by mapping. This is narrow prototype
evidence, not proof of safe memory isolation. A production-quality decoder
must carry exact fault metadata rather than relying on the reference
prototype's most recent refused address.

To explore exact instruction limits, FEX's one-instruction block mode
(`NEO98_FEX_MAXINST=1 NEO98_FEX_MULTIBLOCK=0`) with a stopping budget hook
matched the expected state at all 12 limits of a short branching loop and
12 successive single-step resumes. The default block budget does not
have this property. Using the same synthetic throughput workloads, this
slow reference mode cost 8.60 ms for arithmetic and 9.42 ms for indexed
memory, versus 1.977 ms and 1.674 ms in the normal-block reference with
the execute-permission prototype. These five-sample medians were measured
separately from the prior matched comparison.

The architecture to investigate is an exact budget charged by the number
of guest instructions in each compiled block, with a precise tail path
when fewer instructions remain than the next block contains. Account for
partial execution on faults, guest traps, direct and indirect branches,
REP instructions, code invalidation, callbacks and context switches.
Preserve the existing verified Unicorn implementation until a complete
CPU-contract suite and actual PM application benchmarks pass. The
experimental FEX adapter and its modifications remain in private
research; they are not PM Anywhere source.

### Exact instruction-budget reference experiment

The next isolated FEX research variant charges the decoded guest instruction
count at each compiled guest-block head, instead of counting each block as
one instruction. If the next block does not fit, it preserves the remaining
budget and compiles a temporary bounded tail. The initial prototype
invalidated the hot translation to compile the tail; the subsequent variant
uses the uncached dispatcher compilation path and keeps normal cached
blocks and links. This is a private research modification of FEXCore and the
Neo98 reference adapter, not a PM Anywhere implementation.

The initial matched 10-sample comparison with real instruction bounds
and no end PC measured 4.389 / 9.042 ms (arithmetic / indexed-memory) on
Unicorn and 2.272 / 1.926 ms on the FEX reference. Final repeated-slice
tests exercised the real PM Anywhere transfer, frame and interactive
instruction limits. The final reference also includes the repeated
memory-string changes below.

| Exact budget per slice | Unicorn arithmetic | FEX arithmetic | Unicorn indexed memory | FEX indexed memory |
| --- | ---: | ---: | ---: | ---: |
| 65,536 | 5.451 ms | 3.135 ms | 9.133 ms | 2.544 ms |
| 262,144 | 5.590 ms | 2.275 ms | 9.496 ms | 1.978 ms |
| 3,000,000 | 4.492 ms | 2.442 ms | 9.318 ms | 1.827 ms |

Each row is two reversed-order runs of five measured samples per engine
on M3 Max, using the same synthetic instruction loops and final checksums.
Both engines stop according to the instruction budget. Every intermediate
warm-up PC and EAX/EDX/ECX/ESI snapshot matched (459, 115 and 10
boundaries, respectively, in each comparison pass). The 262,144-instruction
case is 2.46× faster for arithmetic and 4.80× for indexed memory.
The single-instruction fallback is not used for these read/execute code
workloads. Benchmark speedups do not establish application-level speedup.

Unicorn's instruction counting treats REP memory-string iterations as
individual budget units, including a zero-count exit when the loop runs
to completion. The initial block-count variant incorrectly ran the entire
REP in one budget unit. The latest private prototype ends the decoded
guest block at the repeated string operation, excludes that operation from
the static count, and meters the dynamically generated iteration loop.
In 32-bit mode it retains architectural pointers, counter and comparison
flags at every budget boundary. The 136 string checks matched the
Unicorn results exactly: MOVS (byte, word and dword, reverse direction,
zero count and repaired page fault), STOS, LODS, CMPS and SCAS, including
conditional early termination. These tests include return code, PC,
general registers, condition flags, output fingerprint and repair count.
Address-size overrides, REP port string operations, broader segment
semantics and all fault combinations remain unverified.

A separate matched benchmark processes 2 MiB of synthetic data with
262,144-instruction slices. It verifies all bytes, remaining count,
stopping PC and final source/destination registers; median of ten measured
samples per engine:

| String workload | Unicorn | FEX reference | Speedup |
| --- | ---: | ---: | ---: |
| REP MOVSB | 61.325 ms | 2.045 ms | 30.0× |
| REP STOSD | 1.094 ms | 0.393 ms | 2.79× |

The final reference matched 37 additional edge outcomes (traps, invalid
opcodes, unmapped and repaired reads, call/return, REP and the conservative
self-modifying-code mode), 11 execute-permission outcomes and the earlier
24 loop-limit/resume checks. In the self-modifying-code test, normal block
metering still overcharges instructions when the engine exits to restart a
write. Four of the five normal-mode restart checks differed from Unicorn. Configuring single-instruction blocks matches all five tested
Unicorn restart states. A production adapter needs to select that
conservative path, or the existing Unicorn backend, whenever executable
memory can also be written; mapping and permission changes must revoke
fast metering safely. It must also account for actual completed progress
on any mid-block restart, nested callbacks, cancellation, context
switches, cache/translation lifetime and guest 16-bit execution.
The temporary tail code is uncached and may increase compilation and code
buffer pressure; long-running workloads must be checked.

No application has been run on the FEX reference. Its upstream source is
MIT-licensed; the isolated reference adapter/patches still require license
review. Keep the verified production Unicorn implementation and establish
a comprehensive CPU acceptance suite and independent actual application
comparison before any integration.
