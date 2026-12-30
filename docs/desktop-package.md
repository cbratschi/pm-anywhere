# PM Anywhere 1.3

I wanted to see the OS/2 programs I remember from the ’90s running on the computers we use today. I started with my own applications because I know how they should behave. This package runs their original, unmodified OS/2 executables.

**Try the included examples first.** PM Anywhere implements only a subset of the OS/2 APIs. Your own EXE may need additional API functions to start or to use a particular feature.

## Start the native launcher

Run `PMAnywhere.exe -launcher` on Windows or `sh examples/run.sh launcher`
on macOS or Linux. Open a program, double-click a favorite or right-click
the notebook border to switch pages. Use **Files & Drives** to view or
export a file, reveal the saved C: directory or mount a host folder.

Each persistent program gets its own saved C: drive. Native files and
SQLite metadata belong together. Back up the entire workspace before
converting a legacy profile. Keep older launchers away from converted
profiles. Folder mounts default to read-only. An explicit read-write
mount synchronizes on request or normal exit. Resolve any conflicting
host edits before retrying a save.

## Open the desktop

Extract the entire package and keep its folders together. You can start with the browser desktop or open File Browser in a native window. Neither needs an OS/2 installation.

| Your computer | Browser desktop | Native File Browser |
| --- | --- | --- |
| Windows x64 | Double-click `PMAnywhereWeb.exe`. | Double-click `examples\FileBrowser.cmd`. |
| Linux x64 or Arm64 | Run `./pmweb`. | Run `sh examples/run.sh files`. |
| Apple silicon Mac (macOS 26+) | Run `./pmweb`. | Run `sh examples/run.sh files`. |

Run commands from the extracted folder. Linux requires a glibc desktop with X11 or XWayland and font libraries.

On macOS, open **PM Anywhere** in the Mac menu bar to change the display scale, frame style or language, or to import a file. The initial scale is 150%. With an OS/2 frame, click the icon at the top left of the window to open the guest system menu. The application menus stay inside the window.

Leave the local server running while you use the browser desktop. **Bitmap Viewer** opens with a spiral. Click the right arrow for the Julia set. Choose **Start → File Browser** and expand `C:\`. The little **+** still calls my original OS/2 code.

In **Start → Editor+**, edit a copy of `NOTES.TXT`. In **Start → Mixomat**, accept port **220H** and try the virtual mixer. **Virtual Pascal** is already included. Choose **Start → VP IDE** and press **F9** to compile the example. All five programs work offline. You can also open them in native windows.

To keep documents from the browser, save them inside the program, then click its upper-left window icon and choose **Export…**. One file downloads directly. Select several files to download a single `PMAnywhere.zip` with their folders. Export before closing the session.

| Application | Windows launcher in `examples\` | Linux or macOS command |
| --- | --- | --- |
| Bitmap Viewer | `BitmapViewer.cmd` | `sh examples/run.sh bitmap` |
| File Browser | `FileBrowser.cmd` | `sh examples/run.sh files` |
| Editor+ | `EditorPlus.cmd` | `sh examples/run.sh editor` |
| Mixomat | `Mixomat.cmd` | `sh examples/run.sh mixomat` |
| Virtual Pascal IDE | `VirtualPascal.cmd` | `sh examples/run.sh vp` |
| PM Controls 1.0 | `Controls.cmd` | `sh examples/run.sh controls` |

The **PM Controls** launcher uses the included compiler to build a temporary executable. Try **Menu tests → Default action**, then click the framed arrow to pick the other command. Select **Help → How to test menus** to open the standard message box.

## Check the screen font

A private WarpSans cache enables the experimental outline renderer introduced in 1.1. Some curves and letter pairs still differ from OS/2. Run `./pm -font-info` on macOS or Linux, or `pm.exe -font-info` on Windows, to check the active font. To compare the bundled fallback, try `sh examples/run.sh files -workplace` or `pm.exe -file-browser -workplace`. The package includes no IBM font data.

## Try DOOM, PMView Pro or SysBench

Choose the program's desktop icon or its entry under **Start**. PM Anywhere verifies the file on first use and when loading it from the cache. If a download is blocked, select the unchanged local archive when prompted.

| Separate download | Original file | Windows launcher in `examples\` | Linux or macOS command |
| --- | --- | --- | --- |
| PMView Pro 3.23 English trial | `pmvos2e_323.exe` | `PMView.cmd` | `sh examples/run.sh pmview` |
| DOOM for OS/2 Warp 1.9b | `dmos219s.zip` | `Doom.cmd` | `sh examples/run.sh doom` |
| SysBench 0.9.5d | `sysb095d.zip` | `Sysbench.cmd` | `sh examples/run.sh sysbench` |

The native launchers check `apps/` and your user cache before downloading and verifying a missing file. To work offline, put the original files in `apps/` before running the launchers. See the [publisher’s license](https://pmview.com/help/pmview/license_agreement.html) for the 31-day PMView trial.

In DOOM use the arrow keys to move, **Ctrl** or the left mouse button to fire and **Space** to open a door. Press **1** for fists and **2** for the pistol. Use **Options** for the two original window sizes.

To adjust sound, run `sh examples/run.sh mixomat` in another terminal, open `examples\Mixomat.cmd` or choose **Start → Mixomat** on the same browser desktop. Confirm **220H**. **Voice** adjusts effects, **MIDI** adjusts music and **Master** adjusts both. Your computer’s volume stays unchanged. Click in the browser if audio is suspended. Native Linux sound needs `libpulse-simple.so.0`.

## Use more than one processor

PM Anywhere automatically selects up to 16 guest processors on native hosts and up to four in a browser with Web Workers. A program needs independent worker threads to benefit. To compare the same program on one CPU, run `./pm -cpus 1 ./APP.EXE` or `pm.exe -cpus 1 APP.EXE`. See the [1.2 measurements](https://github.com/cbratschi/pm-anywhere/blob/main/docs/performance.md#native-comparison-of-11-and-12).

## Open your own program

- On Windows, drag a trusted OS/2 EXE onto `PMAnywhere.exe`. Use `pm.exe` for console output.
- On Linux or macOS, run `./pm ./APP.EXE`.
- In the browser, drop an EXE or ZIP onto the desktop. Choose the executable if the archive contains several programs.

PM Anywhere loads 32-bit OS/2 LX executables. Direct launches without a workspace use a temporary drive. Export files you want to keep before closing a temporary session. Use only trusted programs. The virtual drive does not provide OS-level security isolation.

## Compile an OS/2 program

1. On Windows, open `examples\PascalPlayground.cmd`. On Linux or macOS, run `sh examples/run.sh playground`. Leave the local server running.
2. Drag the sun across the sky in Afterglow. Change `SkyTop = $251752` to `SkyTop = $092E54` and press **Ctrl+Enter**.
3. Choose **Save EXE** and drop the new executable onto the browser desktop. The original Virtual Pascal compiler and the program it just built both run in your browser.

For the original text editor, use `examples\VPAfterglow.cmd` or `sh examples/run.sh vp-afterglow`. Press **F2** to save, **F9** to build, **Ctrl+F9** to run and **Alt+X** to exit. To open the prebuilt sunset in a native window, use `examples\Afterglow.cmd` or `sh examples/run.sh afterglow`.

## Inside the package

The `apps/` folder contains my eleven original application archives and two sample bitmaps. Keep the ZIPs intact, including their manuals, credits and licenses. The archives preserve historical contact and payment information for reference. Mixomat 2.00 is the original 30-day shareware version.

Open `docs/architecture.svg` for an overview and `docs/paint-path.svg` to follow a mouse movement through Afterglow. Extract `web/source/pm-anywhere-source.zip` into a separate directory for the README, illustrated guide, compatibility list and standalone desktop in `demo/index.html`. The native package’s `web/` directory uses the local server. In the separate offline browser package, open `index.html` directly.

PM Anywhere source and PMApp use the MIT license. The combined build includes GPLv2 CPU engines. Keep `LICENSE`, `web/source/`, the notices in `web/vendor/`, the licenses in `web/pascal/` and the native library notices with this distribution. Virtual Pascal is separate freeware with its own license. The original OS/2 applications retain their own terms.

Christoph Bratschi
