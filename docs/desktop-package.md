# PM Anywhere 1.4

I wanted to see the OS/2 programs I remember from the ’90s running on the computers we use today. I started with my own applications because I know how they should behave. This package runs their original, unmodified OS/2 executables.

**Try the included examples first.** PM Anywhere implements only a subset of the OS/2 APIs. Your own EXE may need additional API functions to start or to use a particular feature.

## Start the native launcher

On macOS, open `pm-anywhere-macos-arm64.dmg`, drag **PM Anywhere** into
**Applications** and double-click the app. On Windows, double-click
`PMAnywhere.exe`. On Linux, run `./pm`.
Open a program, double-click a favorite or right-click
the notebook border to switch pages. Use **Files & Drives** to view or
export a file, reveal the saved C: directory or mount a host folder.

For an OS/2 command prompt, choose **Programs → PM Cmd** and type
`dir` or `help`. Its temporary drive lasts until you type `exit`.
For commands in PowerShell or Command Prompt, run `.\examples\pm.cmd -help`.
The script connects the same executable to your terminal and waits for it.
Use `.\examples\pm.cmd -vpc -help` for the Virtual Pascal compiler options.

Each persistent program gets its own saved C: drive. Native files and
SQLite metadata belong together. Back up the entire workspace before
converting a legacy profile. Keep older launchers away from converted
profiles. Folder mounts default to read-only. An explicit read-write
mount synchronizes on request or normal exit. Resolve any conflicting
host edits before retrying a save.

## Open the desktop

On Windows and Linux, extract the entire archive and keep its folders together.
On macOS the app contains the same tools and examples. You can start with
the browser desktop or open File Browser in a native window. Neither needs
an OS/2 installation.

| Your computer | Browser desktop | Native File Browser |
| --- | --- | --- |
| Windows x64 | Double-click `PMAnywhereWeb.exe`. | Double-click `examples\FileBrowser.cmd`. |
| Linux x64 or Arm64 | Run `./pmweb`. | Run `sh examples/run.sh files`. |
| Apple silicon Mac (macOS 26+) | Run `../MacOS/pmweb` from Resources. | Choose **File Browser** in the Workplace. |

Run commands from the extracted folder. Linux requires a glibc desktop with X11 or XWayland and font libraries.

For the Mac terminal examples, first run
`cd "/Applications/PM Anywhere.app/Contents/Resources"`. The `sh examples/run.sh`
commands below work there. Use `../MacOS/pm` in place of `./pm` and
`../MacOS/vpc` in place of `./vpc`. Keep your own programs and output files
outside the signed app.

On Windows and Linux, click the window icon at the top left of an OS/2 frame and choose **Scale**. **Automatic** follows your display. On macOS, open **PM Anywhere → Scale** in the Mac menu bar. The initial Mac scale is 150%. You can select 100% to 200% on all three systems. The application menus stay inside the OS/2 window.

Leave the local server running while you use the browser desktop. **Bitmap Viewer** opens with a spiral. Click the right arrow for the Julia set. Choose **Start → File Browser** and expand `C:\`. The little **+** still calls my original OS/2 code.

In **Start → Editor+**, edit a copy of `NOTES.TXT`. In **Start → Mixomat**, accept port **220H** and try the virtual mixer. **Virtual Pascal** is already included. Choose **Start → VP IDE** and press **F9** to compile the example. All five programs work offline. You can also open them in native windows.

To keep documents from the browser, save them inside the program, then click its upper-left window icon and choose **Export…**. One file downloads directly. Select several files to download a single `PMAnywhere.zip` with their folders. Export before closing the session.

| Application | Windows launcher in `examples\` | Linux or macOS command |
| --- | --- | --- |
| Bitmap Viewer | `BitmapViewer.cmd` | `sh examples/run.sh bitmap` |
| PM Cmd | `CommandPrompt.cmd` | `sh examples/run.sh cmd` |
| File Browser | `FileBrowser.cmd` | `sh examples/run.sh files` |
| Editor+ | `EditorPlus.cmd` | `sh examples/run.sh editor` |
| Mixomat | `Mixomat.cmd` | `sh examples/run.sh mixomat` |
| Virtual Pascal IDE | `VirtualPascal.cmd` | `sh examples/run.sh vp` |
| PM Controls 1.0 | `Controls.cmd` | `sh examples/run.sh controls` |

The **PM Controls** launcher uses the included compiler to build a temporary executable. Try **Menu tests → Default action**, then click the framed arrow to pick the other command. Select **Help → How to test menus** to open the standard message box.

## Check the screen font

A private WarpSans cache enables the experimental outline renderer introduced in 1.1. Some curves and letter pairs still differ from OS/2. Run `./pm -font-info` on macOS or Linux, or `.\examples\pm.cmd -font-info` on Windows, to check the active font. To compare the bundled fallback, try `sh examples/run.sh files -workplace` or `.\examples\pm.cmd -file-browser -workplace`. The package includes no IBM font data.

## Try DOOM, PMView Pro or SysBench

Choose the program's desktop icon or its entry under **Start**. PM Anywhere verifies the file on first use and when loading it from the cache. If a download is blocked, select the unchanged local archive when prompted.

| Separate download | Original file | Windows launcher in `examples\` | Linux or macOS command |
| --- | --- | --- | --- |
| PMView Pro 3.23 English trial | `pmvos2e_323.exe` | `PMView.cmd` | `sh examples/run.sh pmview` |
| DOOM for OS/2 Warp 1.9b | `dmos219s.zip` | `Doom.cmd` | `sh examples/run.sh doom` |
| SysBench 0.9.5d | `sysb095d.zip` | `Sysbench.cmd` | `sh examples/run.sh sysbench` |

The native launchers check `apps/` and your user cache before downloading and
verifying a missing file. To prepare for offline use on Mac, run
`../MacOS/pm -download pmview` from Resources. Use `doom` or `sysbench`
for the other downloads. The Mac app saves them in
`~/Library/Caches/pm-anywhere/`. Never add files inside the signed app.
On Windows and Linux you can also put the originals in `apps/`.
See the [publisher’s license](https://pmview.com/help/pmview/license_agreement.html) for the 31-day PMView trial.

In DOOM use the arrow keys to move, **Ctrl** or the left mouse button to fire and **Space** to open a door. Press **1** for fists and **2** for the pistol. Use **Options** for the two original window sizes.

To adjust sound, run `sh examples/run.sh mixomat` in another terminal, open `examples\Mixomat.cmd` or choose **Start → Mixomat** on the same browser desktop. Confirm **220H**. **Voice** adjusts effects, **MIDI** adjusts music and **Master** adjusts both. Your computer’s volume stays unchanged. Click in the browser if audio is suspended. Native Linux sound needs `libpulse-simple.so.0`.

## Use more than one processor

PM Anywhere automatically selects up to 16 guest processors on native hosts and up to four in a browser with Web Workers. A program needs independent worker threads to benefit. To compare the same program on one CPU, run `./pm -cpus 1 ./APP.EXE` or `.\examples\pm.cmd -cpus 1 APP.EXE`. See the [1.2 measurements](https://github.com/cbratschi/pm-anywhere/blob/main/docs/performance.md#native-comparison-of-11-and-12).

## Open your own program

- On Windows, drag a trusted OS/2 EXE onto `PMAnywhere.exe`. Use `.\examples\pm.cmd` for console output.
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

The Mac app includes the engine sources in `web/source/unicorn-2.1.4-source.zip`.
Only the precompiled `x86_vex` test executable is omitted. Its C source
is included. For a checksum-verified rebuild, the project’s CMake script
uses the [original upstream archive](https://codeload.github.com/unicorn-engine/unicorn/zip/refs/tags/2.1.4)
listed in `third_party/unicorn/native.json` inside the project source ZIP.

PM Anywhere source and PMApp use the MIT license. The combined build includes GPLv2 CPU engines. Keep `LICENSE`, `web/source/`, the notices in `web/vendor/`, the licenses in `web/pascal/` and the native library notices with this distribution. Virtual Pascal is separate freeware with its own license. The original OS/2 applications retain their own terms.

Christoph Bratschi
