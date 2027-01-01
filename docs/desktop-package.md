# PM Anywhere 1.4

I wanted to see the OS/2 programs I remember from the ’90s running on the computers we use today. I started with my own applications because I know how they should behave. This package runs their original, unmodified OS/2 executables.

**Try the included examples first.** PM Anywhere implements only a subset of the OS/2 APIs. Your own EXE may need additional API functions to start or to use a particular feature.

## Start the native launcher

On macOS, open `pm-anywhere-macos-arm64.dmg`, drag **PM Anywhere** into
**Applications** and double-click the app. On Windows, double-click
`PMAnywhere.exe`. On Linux, run `./pm`.
Double-click a program or favorite to run it. To open your own EXE or ZIP,
choose **Open program…** in the search row. Right-click the notebook
border to switch pages. Use **Files & Drives** to view or
export a file, reveal the saved C: directory or mount a host folder.

For an OS/2 command prompt, choose **Programs → PM Cmd** and type
`dir` or `help`. Its temporary drive lasts until you type `exit`.
For commands in PowerShell or Command Prompt, run `.\examples\pm.cmd -help`.
The script connects the same executable to your terminal and waits for it.
Use `.\examples\pm.cmd -vpc -help` for the Virtual Pascal compiler options.

## Where programs save files

Read the drive label below each program name before you launch it.

| Label | Who can see the files? | What survives exit? |
| --- | --- | --- |
| **Private C:** | Only this program | Its files, settings and folder mounts |
| **Temporary C:** | Only this session | Nothing on the temporary drive |
| **Shared C:** | All programs installed on this drive | Their files, settings, libraries and shortcuts |

**Share a folder between private programs.** Close both, then open
**Files & Drives**. Select each private workspace in turn and use
**Mount folder…** to select the same host folder, for example as D:.
Each guest sees a fresh copy on launch. The default is read-only.
An explicit read-write mount synchronizes on request or normal exit.
Resolve any conflicting host edits before retrying a save.

**Install programs together.** Open **Files & Drives → Shared C:…**.
Import files, then run an installer or register an EXE.
Close the installer and choose **Files & Drives → Installed programs**.
Double-click a shortcut. Choose **All** in Programs to see the full list again.
See the [WarpIN walkthrough](https://github.com/cbratschi/pm-anywhere/blob/main/docs/text-browsers.md#shared-c-in-the-workplace).

Shared C: is writable except for protected runtime files. Run one shared
program at a time. The programs cannot see each other's running windows.
The Shared C: dialog imports copies of files. Private host folder mounts
stay in their original workspaces.

Native files and SQLite metadata belong together. Back up the entire
workspace before converting a legacy profile. Keep older launchers away
from converted profiles.

## Open the desktop

Keep the extracted folder together on Windows and Linux. On Linux, use a
glibc desktop with X11 or XWayland and font libraries. On macOS, run
`cd "/Applications/PM Anywhere.app/Contents/Resources"` first. You can use
`sh examples/run.sh` from there. Substitute `../MacOS/pm` for `./pm` and
save any output outside the signed app.

On Windows and Linux, click the window icon at the top left of an OS/2 frame and choose **Scale**. **Automatic** follows your display. On macOS, open **PM Anywhere → Scale** in the Mac menu bar. The initial Mac scale is 150%. You can select 100% to 200% on all three systems. The application menus stay inside the OS/2 window.

For the [browser desktop](https://cbratschi.github.io/pm-anywhere/), open GitHub Pages. The optional
local server and instructions for creating an offline copy are in the
[repository](https://github.com/cbratschi/pm-anywhere#build-from-source).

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

Run `./pm -vpc -o ~/hello.exe web/demos/pascal/HELLO.PAS` on Linux
or `.\examples\pm.cmd -vpc -o hello.exe web\demos\pascal\HELLO.PAS`
in Windows PowerShell. On the Mac, run the Linux command with
`../MacOS/pm` from Resources. Open the resulting EXE in the Workplace.
The [browser playground](https://cbratschi.github.io/pm-anywhere/playground/) also
compiles and runs Pascal.

For the original text editor, use `examples\VPAfterglow.cmd` or `sh examples/run.sh vp-afterglow`. Press **F2** to save, **F9** to build, **Ctrl+F9** to run and **Alt+X** to exit. To open the prebuilt sunset in a native window, use `examples\Afterglow.cmd` or `sh examples/run.sh afterglow`.

## Inside the package

The `apps/` folder contains my eleven original application archives and two sample bitmaps. Keep the ZIPs intact, including their manuals, credits and licenses. The archives preserve historical contact and payment information for reference. Mixomat 2.00 is the original 30-day shareware version.

The native launcher uses `web/pascal/` and `web/demos/pascal/` for the
original compiler and examples. It runs locally without a browser.

Download `pm-anywhere-source.zip` from the
[same release](https://github.com/cbratschi/pm-anywhere/releases) for
the project source, Go dependencies, original Unicorn archive, patches
and build scripts. Keep that source available alongside redistributed
native packages. See `LICENSE`, `third_party/`, the native library notices
and the licenses in `web/pascal/`. PM Anywhere source and PMApp use the
MIT license. The combined build includes a GPLv2 CPU engine. Virtual
Pascal and the original OS/2 applications retain their own terms.

Christoph Bratschi
