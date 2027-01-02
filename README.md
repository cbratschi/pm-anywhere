# PM Anywhere

<img src="web/logo.svg" width="68" height="68" align="right" alt="" />

**Run original, unmodified OS/2 programs in your browser or on Windows, macOS and Linux.**

[![Launch desktop](docs/launch-desktop.svg)](https://cbratschi.github.io/pm-anywhere/) &ensp; [![Open Pascal Playground](docs/launch-playground.svg)](https://cbratschi.github.io/pm-anywhere/playground/)

[<img src="docs/releases/pm-anywhere-1.4-box.webp" width="30%" align="right" alt="PM Anywhere 1.4 release notes — Warp-style box with a modern laptop running OS/2 programs" />](docs/releases/1.4.md)

**Desktop** — Start here. Bitmap Viewer opens with two fractals. Use **Start** to open File Browser alongside it.

**Pascal Playground** — Drag the sun in Afterglow, edit the source and click **Run**. The original Virtual Pascal compiler builds its libraries in your browser on first use. This can take a few minutes.

**Seamless mode** — [Open File Browser in its own window](#seamless-mode) alongside your everyday apps. You can keep the Warp 4 title bar or use the one from your operating system.

**[1.4 preview and performance results](docs/releases/1.4.md)** · [1.3 release notes](docs/releases/1.3.md) · [1.2 release notes](docs/releases/1.2.md) · [Latest published release](https://github.com/cbratschi/pm-anywhere/releases/latest) · [Compatibility](docs/compatibility.md)

**[Play DOOM for OS/2 Warp](https://cbratschi.github.io/pm-anywhere/?launch=doom)** in the browser with music and effects. In a 1.2 native package, run `sh examples/run.sh doom` or open `examples\Doom.cmd`. Start Mixomat alongside it to adjust the balance. Version 1.2 also [selects multiple guest CPUs automatically](docs/performance.md#run-the-same-os2-program-on-multiple-cpus).

**Latest published downloads** — [Windows x64](https://github.com/cbratschi/pm-anywhere/releases/latest/download/pm-anywhere-windows-amd64.zip) · [macOS 26+ (Apple silicon)](https://github.com/cbratschi/pm-anywhere/releases/download/v1.3/pm-anywhere-darwin-arm64.tar.gz) · [Linux x64](https://github.com/cbratschi/pm-anywhere/releases/latest/download/pm-anywhere-linux-amd64.tar.gz) · [Linux ARM64](https://github.com/cbratschi/pm-anywhere/releases/latest/download/pm-anywhere-linux-arm64.tar.gz)

## Back to the ’90s

Which OS/2 program would you bring back first?

I started PM Anywhere out of nostalgia. I wanted to open File Browser again and see the same tree, toolbar and menus I wrote all those years ago. I wanted to do it by running the original `FBROWSER.EXE`. Now I can do that in a browser tab, without installing OS/2.

[![The PM Anywhere desktop running File Browser and Bitmap Viewer side by side with the original application icons](docs/desktop.png)](https://cbratschi.github.io/pm-anywhere/)

## Quick start

[Open the desktop](https://cbratschi.github.io/pm-anywhere/) and **Bitmap Viewer** opens with a spiral. Click the right arrow to see the second image. Leave the window open and choose **Start → File Browser**. Both programs are running on your computer.

I’ve set up four of my own programs so you can try them right away. Choose a program to launch it directly on the desktop.

| Program | Try it |
| --- | --- |
| [<img src="https://cbratschi.github.io/pm-anywhere/demos/launcher/bitmapViewer.png" width="24" height="24" alt="" /> **Bitmap Viewer**](https://cbratschi.github.io/pm-anywhere/#bitmap-viewer) | Choose **Bitmap → Next** and **Previous** to switch between two fractals. |
| [<img src="https://cbratschi.github.io/pm-anywhere/demos/launcher/fileBrowser.png" width="24" height="24" alt="" /> **File Browser**](https://cbratschi.github.io/pm-anywhere/#file-browser) | Expand `C:\` with **+** and open `NOTES.TXT`. |
| [<img src="https://cbratschi.github.io/pm-anywhere/demos/launcher/editor.png" width="24" height="24" alt="" /> **Editor+**](https://cbratschi.github.io/pm-anywhere/#editor) | Change the sample text and press **F2** to save it on the virtual drive. |
| [<img src="https://cbratschi.github.io/pm-anywhere/demos/launcher/mixomat.png" width="24" height="24" alt="" /> **Mixomat**](https://cbratschi.github.io/pm-anywhere/#mixomat) | Accept port **220H** and move the linked volume sliders. The Sound Blaster is virtual. |

**Why start with these programs?** PM Anywhere implements a subset of the OS/2 APIs. Another program may need calls I haven’t implemented yet, even if its main window opens. The [compatibility table](docs/compatibility.md) lists the versions and features I’ve tested.

**Offline use** — Install the native package or [build the browser desktop locally](docs/release.md#repository-demo) from a checkout. Version 1.4 serves the web demo on GitHub Pages and keeps the optional local server in the repository.

**[Launch VP IDE](https://cbratschi.github.io/pm-anywhere/#vp-ide)** opens the original Virtual Pascal editor on the desktop. Press **F9** to build the example and **Ctrl+F9** to run it. The first build prepares the PMApp units on your computer and can take a minute or longer.

[<img src="web/icons/pmview.png" width="24" height="24" alt="" /> **Launch PMView Pro**](https://cbratschi.github.io/pm-anywhere/?launch=pmview) opens the [English 31-day trial](docs/guide.md#try-pmview-pro) with a sample image. The first click downloads and verifies the original installer.

[<img src="web/icons/doom.png" width="24" height="24" alt="" /> **Launch DOOM for OS/2**](https://cbratschi.github.io/pm-anywhere/?launch=doom) opens the original Warp 1.9b beta. Choose **Download and start** once. The browser checks the shareware ZIP and keeps it locally when storage is available. [Controls and native launchers](docs/guide.md#try-doom-for-os2).

**More on the desktop** — Choose **Start → [SysBench](docs/guide.md#try-sysbench)** to download and run the benchmark. On a touchscreen, tap Editor+ or VP IDE for the [on-screen keyboard](docs/guide.md#using-a-touchscreen).

## Seamless mode

Sometimes I just want to open File Browser next to my editor. That’s what seamless mode is for. Each program opens in a window on your Windows, macOS or Linux desktop. You can leave the browser closed.

[Download and extract the native package](#choose-a-package) for your computer. Try opening these two programs side by side. On Linux and macOS, run the commands from the extracted folder in separate terminals.

| Platform | Open File Browser | Open Bitmap Viewer |
| --- | --- | --- |
| Windows | Double-click `examples\FileBrowser.cmd` | Double-click `examples\BitmapViewer.cmd` |
| macOS and Linux | `sh examples/run.sh files` | `sh examples/run.sh bitmap` |

In File Browser, expand `C:\` and open `NOTES.TXT`. Switch to Bitmap Viewer and choose **Bitmap → Next**. On Windows, both programs appear in the taskbar and **Alt+Tab**. A dialog such as **About** stays with its application and has no separate taskbar entry.

**Try a different title bar.** Select **Host window** from the application menu on macOS or the system menu at the top left on other platforms. The original OS/2 program still handles its menus, toolbar and document. Press **Ctrl+Shift+T** to return to Warp 4. You can also start File Browser with the host title bar using `.\examples\FileBrowser.cmd -native` or `sh examples/run.sh files -native`.

**Browse a folder from your computer.** By default each launch starts with a private virtual `C:`. The native application launcher below can keep that drive and mount choices between launches. Try `.\examples\FileBrowser.cmd -mount "D=examples"` on Windows or `sh examples/run.sh files -mount "D=examples"` on macOS and Linux. File Browser opens a read-only copy of the package’s examples folder as `D:`. Changes on your computer appear the next time you launch it.

**Multiple windows.** PMView’s **New PMView Window** starts another independent session. File Browser’s **New window…** opens a second window in the same session. In native packages since 1.1 or on the [browser desktop](https://cbratschi.github.io/pm-anywhere/), you can move the two windows side by side. They share the virtual drive.

### Already have a program?

- **Browser** — Drop a trusted OS/2 EXE or ZIP onto the [desktop](https://cbratschi.github.io/pm-anywhere/).
- **Windows** — Drag the EXE onto `PMAnywhere.exe` in the [native package](#choose-a-package).
- **Linux or macOS** — Run `./pm ./APP.EXE` in the extracted package.

[Seamless mode](#seamless-mode) · [The story](#why-pm-anywhere-exists) · [Sponsoring](#sponsoring) · [Architecture](#how-it-works) · [Packages](#choose-a-package) · [Examples](#launch-the-examples) · [User guide](docs/guide.md) · [Build](#build-from-source) · [Contribute](#development) · [Licenses](#distribution-and-licenses)

## Why PM Anywhere exists

I was 17 when I first installed OS/2 in February 1995. After DOS and Windows 3.1, it felt like a whole different world. That experience shaped me as a computer enthusiast.

I used OS/2 until 2010, then switched to Windows. These days I use Windows, macOS and Linux.

I used PMView all the time. I’d love to see it and many more of my old favorites running again on the computers we use today.

I know my own programs well enough to spot small differences. I can tell when a menu opens too late, when a selection disappears as I drag back or when a toolbar button is a few pixels out of place.

The real test is what happens when I open someone else’s program. If I get a Presentation Manager call right for File Browser, every other program that uses that call can benefit. [Here’s how to try a favorite of your own](#already-have-a-program).

![File Browser running under the recreated Warp 4 frame, with its original directory tree, toolbar and file pane](docs/file-browser.png)

In 1999 and 2000, I was part of the [Odin32 team](https://github.com/netlabsorg/odin32). Back then we were going in the other direction, getting Windows applications to run on OS/2. I worked on [tree views and property sheets](https://github.com/netlabsorg/odin32/blob/master/doc/ChangeLog-2000#L1385-L1415). A change I made to speed up folder enumeration even shows up in the [2002 changelog](https://github.com/netlabsorg/odin32/blob/master/doc/ChangeLog-2002#L443-L446).

Take the little **+** next to a folder in File Browser. Windows counts pixels from the top left. OS/2 counts from the bottom left. As we found in Odin, [converting a point differs from converting a rectangle](https://github.com/netlabsorg/odin32/blob/master/doc/ChangeLog-1999#L40-L47). Get that wrong by one pixel and a click on the edge of the **+** can miss.

That’s the kind of detail I love getting right. PM Anywhere is my project, from the original idea to the design of the runtime. Codex 6.3 Astra helped me with the implementation.

## Sponsoring

Thanks to [appamics](https://appamics.com/) for sponsoring PM Anywhere.

If you’d like to sponsor the project, [email me](mailto:christoph@bratschi.net?subject=PM%20Anywhere%20sponsorship).

## How it works

I call PM Anywhere a **Presentation Manager replicator** because it recreates the OS/2 services behind windows, menus and controls. I built that compatibility layer from scratch in Go. [Unicorn](https://github.com/unicorn-engine/unicorn) emulates the x86 CPU. The same Go code handles OS/2 calls on the desktop and in the browser.

Click that **+** and PM Anywhere passes the click to `FBROWSER.EXE`. My original code decides which folder to expand. PM Anywhere answers the directory query and displays the rows File Browser draws.

[![The LX loader links the original program and its DLLs. Unicorn runs the x86 code. Both the native and browser hosts use the same OS/2 services in Go.](docs/architecture.svg)](docs/architecture.svg)

- **The program** contains the original instructions, resources and commands. It decides what a menu item does.
- **The runtime** loads the program, dispatches messages, draws controls and provides files on a virtual `C:`. A new API implementation can help every application that calls it.
- **The host** puts the result on screen and returns mouse and keyboard events. Native builds use Tcl/Tk. The browser uses WebAssembly, Canvas and DOM elements. To mount a drive, use the macOS application menu or the system menu on other hosts.

### Follow one mouse movement

Drag the sun in Afterglow. The [Pascal program](web/demos/pascal/COAST.PAS) captures the mouse. Its `WMMouseMove` handler calls `MoveSun`. When the sun changes position, `RedrawAll` asks Presentation Manager to repaint the window.

In the [640 × 480 drag test](runtime/afterglow_test.go), moving the pointer from (160, 240) to (480, 240) produced **205 calls to `WinFillRect`** on both native and WebAssembly builds. The sky and sea alone take 40 strips each.

[![Afterglow receives WM_MOUSEMOVE and calls WinInvalidateRect. During WM_PAINT it draws 80 strips of sky and sea, 35 stars, 35 bands of sun, a horizon, 34 reflections and 20 rectangles for the headland and lighthouse.](docs/paint-path.svg)](docs/paint-path.svg)

**Inside the call.** The [LX linker](runtime/link.go) resolves the program’s imports when the session starts. When the guest calls [`PMWIN.743`](runtime/ordinals.go), the CPU reaches a stub in guest memory. PM Anywhere uses the stub’s address to [select the bound Go method](runtime/imports.go). [`WinFillRect`](runtime/pm_paint.go) reads four coordinates from guest memory, applies the clip, and fills the rectangle. The guest resumes with the result. The host can present many rectangles together.

| For a closer look | What to follow |
| --- | --- |
| [Loading EXEs and DLLs](docs/runtime.md#execution-path) | The loader maps LX pages, applies relocations and links application DLLs by name or ordinal. System imports resolve to Go handlers. |
| [32-bit programs calling 16-bit APIs](runtime/segmented.go) | The VP2 editor uses segmented pointers for text, keyboard and mouse calls. The bridge handles 35 VIO, KBD, MOU and monitor calls. |
| [Dispatch and graphics](docs/runtime.md#import-dispatch-and-graphics-workers) | The runtime binds system calls once per program. The guest sees only its own addresses. Worker surfaces and DIVE use virtual graphics memory. |
| [Sessions](docs/runtime.md#independent-pm-sessions) | Two windows can share one process. Starting another instance creates a new CPU context and drive. |
| [Adding an API](docs/runtime.md#adding-support-for-an-api) | Trace the first missing call, implement it in the shared runtime and verify the guest’s behavior on both hosts. |

## Virtual Pascal builds Afterglow in your browser

PM Anywhere is also a proof of concept. Could an OS/2 development system from the ’90s still build a new graphical application today, entirely inside a browser?

[Open the Pascal playground](https://cbratschi.github.io/pm-anywhere/playground/). Drag the sun across the horizon with your mouse or finger. You’re running `COAST.EXE`, an OS/2 program I called Afterglow.

[![Afterglow in the Pascal playground, with the source on the left and the running program on the right](docs/afterglow.png)](https://cbratschi.github.io/pm-anywhere/playground/)

### Make it yours

Change `SkyTop = $251752` to `SkyTop = $092E54` and press **Ctrl+Enter**. Watch the sky change color. The original OS/2 compiler just built a new program in your browser. This also works entirely offline.

[Virtual Pascal](https://ecsoft2.org/virtual-pascal) was a 32-bit development system for programmers familiar with Borland Pascal or Delphi. It combined an optimizing compiler, linker, runtime libraries and a text-mode IDE with a debugger. The playground uses [Virtual Pascal 2.1 build 279](https://www.softpedia.com/get/Programming/Coding-languages-Compilers/Virtual-Pascal.shtml), released as freeware under its [own license](web/pascal/VP-LICENCE.txt).

When you drag the sun, you’re using code I wrote in the ’90s. I called my Pascal framework for OS/2 Presentation Manager [**PMApp**](internal/vp/pmapp/README.md). It shipped with Virtual Pascal. In Afterglow, PMApp passes each mouse movement to [this little method in `COAST.PAS`](web/demos/pascal/COAST.PAS#L184-L188).

1. A browser worker runs the original OS/2 compiler `VPC.EXE` and `VPCOMP21.DLL`. They compile the edited Pascal source with PMApp and link an OS/2 LX executable on a virtual drive.
2. A fresh PM Anywhere session loads the resulting bytes. The OS/2 program you just built receives the mouse movements and paints the new sky.
3. Click **Save EXE**. Drop the file onto the [browser desktop](https://cbratschi.github.io/pm-anywhere/) or open it with the native launcher. Your edited program travels with you, without the compiler or browser.

To try the original text-mode IDE, choose **VP IDE**. Press **F2** to save, **F9** to build, **Ctrl+F9** to run and **Alt+X** to exit. VP2 can ask to save changes before it closes. The debugger session is a stub. Breakpoints and single stepping are unavailable. The [Pascal guide](docs/pascal.md) walks through the complete example.

**Test the standard PM controls.** In a current source build, run `sh examples/run.sh controls` on macOS or Linux, or open `examples\Controls.cmd` on Windows. In the offline playground, select **PM Controls · Dialogs** and click **Run**. [Try the menus, notebook styles and standard dialogs](docs/pascal.md#pm-controls-10). The launchers compile the [Pascal source](web/demos/pascal/CONTROLS.PAS) for each run.

**Try two more Pascal examples.** In [PMTHREAD.PAS](examples/pascal/PMTHREAD.PAS), a PMApp window keeps taking input while four workers calculate. Click again while the bars are moving, then resize the window. The [command-line version](examples/pascal/THREADS.PAS) checks all eight results. Native and browser sessions now select multiple processors automatically when available. [Build both examples and compare the same workload with one or more CPUs](docs/performance.md#run-the-same-os2-program-on-multiple-cpus).

## Choose a package

See the [latest published release](https://github.com/cbratschi/pm-anywhere/releases/latest) for all available downloads. Check the version on that page before trying a new feature. The DOOM launcher requires 1.2 or later. Verify the archive against [SHA256SUMS](https://github.com/cbratschi/pm-anywhere/releases/latest/download/SHA256SUMS) before extracting it.

**Use a 64-bit host for native packages.** Extract the whole archive and start with its [package README](docs/desktop-package.md). Unicorn and Tcl/Tk are bundled. Keep `tk` and `unicorn.dll` beside the Windows executables, or `lib/pm-anywhere/` beside the Unix tools.

**Starting with 1.4**, open the Workplace by double-clicking **PM Anywhere** in Applications on macOS, double-clicking `PMAnywhere.exe` on Windows or running `./pm` on Linux. Choose **Programs → PM Cmd** for an OS/2 command prompt. On 1.3, use `PMAnywhere.exe -launcher` or `./pm -launcher` to open the Workplace.

| Platform | Download | Start with your own program | Tested on |
| --- | --- | --- | --- |
| Windows x64 | [pm-anywhere-windows-amd64.zip](https://github.com/cbratschi/pm-anywhere/releases/latest/download/pm-anywhere-windows-amd64.zip) | Drag an EXE onto `PMAnywhere.exe` | Windows x64 |
| Linux x64 or ARM64 | [x64](https://github.com/cbratschi/pm-anywhere/releases/latest/download/pm-anywhere-linux-amd64.tar.gz) · [ARM64](https://github.com/cbratschi/pm-anywhere/releases/latest/download/pm-anywhere-linux-arm64.tar.gz) | Run `./pm ./APP.EXE` | Debian x64 with Xvfb and ARM64 under QEMU |
| macOS 26 or later (Apple silicon) | [ARM64](https://github.com/cbratschi/pm-anywhere/releases/download/v1.3/pm-anywhere-darwin-arm64.tar.gz) | Run `./pm ./APP.EXE` | [Apple silicon](docs/verification.md#distribution) |

Native builds from 1.3 onward require Apple silicon and macOS 26 or later.
Apple has notarized the original 1.3 Mac binaries. Connect to the internet
on first launch so macOS can retrieve the ticket. The [1.4 preview](docs/releases/1.4.md#on-a-mac)
uses a signed disk image and a double-clickable app. Older Intel releases
remain available in the release history. On an older Mac, try the
[browser desktop](https://cbratschi.github.io/pm-anywhere/).

Linux requires a glibc desktop with X11 or XWayland and font libraries. Browser builds need WebAssembly, BigInt and Canvas 2D. See [package verification](docs/verification.md#distribution) and [offline tests](docs/verification.md#offline-application-checks) for the exact coverage.

**Running the browser desktop locally.** In a checkout, run `./scripts/build-web.ps1` with PowerShell, then start `release/PMAnywhereWeb.exe` on Windows or `./release/pmweb` on Linux and macOS. The server listens on loopback. For a double-clickable local copy, run `python scripts/demo.py` after the web build and open `demo/index.html`. Keep the generated folder together.

### Launch your own program in seamless mode

Use these commands from the extracted Windows package, with options before the program path. Substitute your own files. On macOS and Linux use `./pm` with the same options.

```powershell
.\PMAnywhere.exe -theme warp4 -lang en .\APP.EXE .\HELPER.DLL
.\PMAnywhere.exe -member FBROWSER.EXE -mount "D=C:\Pictures" .\fbrowser.zip
.\examples\pm.cmd -inspect .\APP.EXE
```

On macOS, open the application menu next to the Apple logo. It shows the active program's name or **PM Anywhere**. It contains display scale, frame style, language, file import and session commands. The initial scale is 150%. The themed frame keeps the guest menus and the OS/2 system icon inside the window.

The default frame recreates Warp 4. Choose Warp 3, CandyBarZ, eComStation or host decorations using the [frame style controls](docs/guide.md#frame-styles). To return from host decorations on Windows, press **Ctrl+Shift+T** or click the title bar icon and select **PM Anywhere – OS/2 Warp 4**. Switch the host controls between English and German. The application keeps its own language and resources.

## Launch the examples

The packages include [my eleven original ZIPs](apps/README.md), the two sample images and Virtual Pascal with its examples. The current native launchers retrieve DOOM, PMView and SysBench on first use and verify them before running them. Start in the extracted package, or at the root of a checkout after building the launchers. The Windows launchers can also be opened in Explorer. The Unix launcher uses `pm` for both guest execution and Pascal compilation. Use `sh examples/run.sh --help` for the complete list.

| Example | Windows | Linux and macOS | Program files |
| --- | --- | --- | --- |
| PM Cmd (1.4) | `examples\CommandPrompt.cmd` | `sh examples/run.sh cmd` | Built offline from the included source |
| Bitmap Viewer | `examples\BitmapViewer.cmd` | `sh examples/run.sh bitmap` | Included with both images |
| File Browser | `examples\FileBrowser.cmd` | `sh examples/run.sh files` | Included · `fbrowser.zip` |
| Editor+ | `examples\EditorPlus.cmd` | `sh examples/run.sh editor` | Included · `edp101b2.zip` |
| Mixomat | `examples\Mixomat.cmd` | `sh examples/run.sh mixomat` | Included · `mixom200.zip` |
| Sound Blaster check | `examples\SoundBlasterCheck.cmd` | `sh examples/run.sh sound` | Included · `mixom200.zip` |
| DOOM for OS/2 (1.2 or later) | `examples\Doom.cmd` | `sh examples/run.sh doom` | On demand · `dmos219s.zip` |
| SysBench | `examples\Sysbench.cmd` | `sh examples/run.sh sysbench` | On demand · `sysb095d.zip` |
| PMView trial | `examples\PMView.cmd` | `sh examples/run.sh pmview` | On demand · `pmvos2e_323.exe`. Optional image argument. |
| Afterglow | `examples\Afterglow.cmd` | `sh examples/run.sh afterglow` | None. Runs the same bundled EXE as the Pascal playground. |
| VP2 IDE | `examples\VirtualPascal.cmd` | `sh examples/run.sh vp` | None |
| Afterglow in VP2 | `examples\VPAfterglow.cmd` | `sh examples/run.sh vp-afterglow` | None |

For example, `sh examples/run.sh files -mount "D=$HOME/Pictures"` mounts a read-only snapshot. See [Virtual Pascal and Afterglow](docs/pascal.md) for compilation, the IDE and optional developer overrides.

The [illustrated user guide](docs/guide.md) covers the web desktop, individual applications, fonts, file import and export, and command-line options. The [private offline build](docs/release.md#private-offline-desktop) can include your own installed examples. Keep that copy private.

## Compatibility and isolation

See the [compatibility table](docs/compatibility.md) for specific versions and the [verification notes](docs/verification.md) for tested operations. An import with a handler can still have limitations. Some drawing, timing and profile operations return defaults. A missing API can stop the application with a diagnostic.

| Try this | What to expect |
| --- | --- |
| [File Browser 1.01](docs/guide.md#try-file-browser-101) | Browse a read-only folder snapshot, navigate history and read text or XML. |
| [Bitmap Viewer 1.20](docs/guide.md#try-bitmap-viewer-on-windows) | Open, stretch and step through a two-image OS/2 bitmap array. |
| [Editor+ and Mixomat](docs/guide.md#try-editor-and-mixomat) | Edit a private copy, try the calculator, or operate a virtual Sound Blaster mixer. |
| [PMView Pro 3.23](docs/guide.md#try-pmview-pro) | Use the verified English trial to select, crop, undo, filter and convert an image. |
| [DOOM for OS/2 Warp](docs/guide.md#try-doom-for-os2) | Try the original DIVE display and use Mixomat to adjust effects and music independently. |
| [SysBench 0.9.5d](docs/guide.md#try-sysbench) | Compare all ten groups in [Windows and offline Edge](docs/verification.md#sysbench-095d). The scores include emulated CPU time and virtual devices. |
| [Virtual Pascal](docs/pascal.md) | Compile in the playground or use VP2 with its original text screen, menus, keyboard and mouse. |
| [Command-line tools](docs/guide.md#run-from-powershell) | Check XML, find duplicate files and convert PMMail messages. |

**Files and processes.** Independent sessions normally start with a private, temporary `C:`. Imports are copies, and read-only mounts are snapshots. Use `sh examples/run.sh launcher` on a native macOS or Linux build to open the OS/2-style PM Anywhere center, with separate Programs and Tests, saved Files & Drives, Settings and Help, or run `pm -workspace <folder> <program>` explicitly. New native workspaces keep real C: files in a Finder-accessible directory and preserve directory status and exact OS/2 extended attributes in a SQLite database; remembered drive mappings remain explicit. Select read-write explicitly in Drives or use `-mount-rw "D=folder"` with `-workspace`; guest writes remain virtual until explicit synchronization or normal guest exit. Conflicting host changes are not overwritten and pending changes remain recoverable in the workspace. Native drives use [host free space](docs/runtime.md#native-storage-limits) with an optional `-disk-limit-mib` quota. Browser sessions normally allow 16 MiB per file and 32 MiB per volume. Both hosts default to JFS with optional HPFS compatibility. Imported BMPs can contain up to four million pixels. Guests cannot open arbitrary host paths or start host processes through the runtime.

**Internet access in the development build.** Guests start offline. From a checkout, run `sh examples/run.sh netcheck` to test the socket libraries offline or `sh examples/run.sh pmhttp -internet` to try the [PMApp text browser](docs/pascal.md#tcpip-examples). The native flag enables public IPv4 connections for that process. Only grant access to trusted programs. Any data the guest can read, including mounted files, could be sent over the network. See [network permissions and limits](docs/runtime.md#outgoing-tcpip). WebAssembly guests remain offline.

**Install 4OS/2 with WarpIN.** Open **Files & Drives → Shared C:…** in the native Workplace or **Start → Shared C:…** in the browser served by `pmweb`. Choose **Set up WarpIN…** on a fresh drive. Once setup closes, reopen Shared C: and choose **Install 4OS/2…**. Each button fetches a verified original and opens the guest wizard. See the [walkthrough](docs/text-browsers.md#shared-c-in-the-workplace) for launching the installed shell and using a local WPI on a static site.

**Shared C:** lets programs use the same files, DLLs and OS/2 settings. Each program can run OS/2 commands on the drive and change other programs' files. Install only software you trust. Standard Workplace shortcuts keep their own drives.

**OS/2 command prompt.** Choose **Command prompt…** from the macOS application menu or a running program's system menu on other platforms to browse its current files. In **Files & Drives**, select a private workspace and use its **Command prompt…** button, or use the separate button beside **Shared C:** for installed programs. In the browser, use **Start → Shared C: → Command prompt…**. Type `dir`, `cd` or a guest program name. Type `exit` to return. The [PM Cmd guide](docs/text-browsers.md#interactive-command-prompt) explains saved drives, the temporary `sh examples/run.sh cmd` example and the optional offline compiler.

**Lynx and Links.** With the [private OS/2 browser files and shared EMX runtime](docs/text-browsers.md) in place, run `sh examples/run.sh lynx` or `sh examples/run.sh links`. These two demos enable public Internet access and open CERN's first website by default. Use `-offline` for a local page or `-dump` for terminal output. These historical browsers are unsuitable for logins or private data. Other native programs can reuse the same DLLs with `-libpath release/guest/lib`.

**Programs and devices.** PM Anywhere loads 32-bit OS/2 LX programs, including those that call supported 16-bit services. Standalone 16-bit NE programs are outside the current scope. The LX loader accepts up to 32 application DLLs. Archive expansion is bounded separately. Installed programs can load DLLs from the guest `LIBPATH`. The [Workplace Shell subset](docs/runtime.md#shared-system-drive) includes folder, program and shadow registrations. General device drivers and a full Workplace Shell desktop remain outside the current implementation.

**Use trusted binaries.** The emulator, file readers and toolkit share the host process. The compatibility sandbox provides no hardened OS-level security boundary. Use a disposable VM for unknown software.

**In development.** The [responsiveness benchmark](docs/performance.md) measures how long it takes to open a program, resize its window and work with an image. A [DIVE test](docs/performance.md#measure-indexed-video) measures the cost of presenting indexed images. Programs can now play digital audio and MIDI. [Mixomat](docs/guide.md#try-editor-and-mixomat) controls virtual playback across sessions. Recording and persistent [extended attributes](docs/runtime.md#virtual-file-metadata) remain open.

## Build from source

Start in the repository root with **Go 1.26 or later**, PowerShell and an internet connection for the initial dependency downloads. The repository contains the runtime source, original examples, sample documents, two test bitmaps and the fallback fonts. Use the [prebuilt packages](#choose-a-package) to skip this step. The build creates the launchers. The optional `scripts/get-apps.ps1 -More` command verifies or restores all eleven original archives.

### Browser on Windows

Use a browser with WebAssembly, BigInt and Canvas 2D. The build also uses `tar`. The browser runs the CPU and Go runtime locally.

```powershell
.\scripts\build-web.ps1
.\release\PMAnywhereWeb.exe
```

The standard build includes the four prepared programs. Use `-Demo` only for private tests with a locally installed SysBench archive. See [browser hosting](docs/guide.md#run-in-a-browser) for other platforms.

### Native desktop on Windows x64

Use a Visual Studio x64 developer shell with C++ build tools, Git and CMake 3.21 or later on `PATH`. The build checks the [native CPU](third_party/unicorn/README.md) and rebuilds it when the source pin, patch, build recipe or DLL changes.

```powershell
.\scripts\build.ps1
.\release\PMAnywhere.exe -file-browser
```

The build script also runs [build-tk.ps1](scripts/build-tk.ps1). It checks the pinned Tcl/Tk 9 distribution and stages the Windows x64 DLLs and script libraries in `release\tk\`. Keep that folder and `unicorn.dll` beside the native launchers. You can rerun `.\scripts\build-tk.ps1` separately when building with `go build`. Windows builds use `CGO_ENABLED=0`.

| Launcher | Use |
| --- | --- |
| `PMAnywhere.exe` | Opens the Workplace. Use `-bitmap`, `-file-browser` or `-cmd` for a direct start. |
| `examples\pm.cmd` | Runs the same executable with `-console`, waits and returns its exit status. Use `-vpc` for the Pascal compiler. |
| `PMAnywhereWeb.exe` | Starts the loopback server in a source build. |

### Native desktop on Linux and macOS

For a source build, install a C compiler, Make, Git, CMake 3.21 or later, `pkg-config` and Tcl/Tk 8.6 or 9. Packages built from this revision include the same [patched Unicorn 2.1.4](third_party/unicorn/README.md) on every native host.

```sh
target="$(go env GOOS)-$(go env GOARCH)"
cmake "-DPM_TARGET=$target" -P scripts/build-unicorn.cmake

case "$(go env GOOS)" in
    linux) cpu=libunicorn.so.2 ;;
    darwin) cpu=libunicorn.2.dylib ;;
esac

export PMANYWHERE_UNICORN="$PWD/release/hosts/$target/$cpu"
CGO_ENABLED=1 go build -trimpath -o release/pm ./cmd/pm
./release/pm ./web/demos/pascal/COAST.EXE
```

The [native CPU](docs/runtime.md#native-instruction-limits) keeps the standard Unicorn 2 interface. You can also select a stock library with `PMANYWHERE_UNICORN` and an absolute path. On Unix, disabling cgo leaves inspection, font conversion and web builds available. Running native guests needs cgo. Windows x64 has been tested interactively. The [verification record](docs/verification.md#distribution) distinguishes tested packages from cross-builds.

## Development

I’d love to see your favorite OS/2 program running here. Start with [an EXE you know well](docs/assessment.md). Pick one action, trace the first missing call and [implement it in the shared runtime](docs/runtime.md#adding-support-for-an-api). A focused test helps keep that program working as we add more.

**Can you help draw WarpSans?** I’m looking for a type designer to help capture the look of the original OS/2 screen font in a vector typeface. You can also [improve a single character](CONTRIBUTING.md#help-shape-warpsans) that catches your eye in a menu or dialog.

Contributions are welcome. Please follow the [contribution guide](CONTRIBUTING.md) and [project rules](AGENTS.md). The [release guide](docs/release.md) describes how to package local binaries and prepare a separate static site.

| Path | Responsibility |
| --- | --- |
| [runtime](runtime/) | LX loader, guest machine, virtual drives, OS/2 API handlers and PM drawing |
| [program](program/) | ZIP selection, input handling and sample files |
| [internal/pmfont](internal/pmfont/) | CP850 advances, bitmap strikes, scalable outlines and the glyph cache |
| [internal/desktop](internal/desktop/) and [internal/chrome](internal/chrome/) | Tk desktop, frame controls, DPI handling and shared artwork |
| [cmd/pm](cmd/pm/) and [cmd/warpfont](cmd/warpfont/) | Native entry point and private font importer |
| [cmd/wasm](cmd/wasm/), [cmd/pmweb](cmd/pmweb/) and [cmd/packweb](cmd/packweb/) | Wasm bridge, local server and web packaging |
| [web](web/) | Browser host, menus, frame, File Browser rendering and the [prepared examples](web/demos/) |
| [scripts](scripts/) and [docs](docs/) | Build scripts, regression checks, implementation notes and screenshots |

### Go formatting

Use four spaces per level. Indent `case` and `default` one level inside a switch and their statements one level further. The project formatter runs Go's standard formatter first, then applies this layout and spaces binary operators even inside expressions such as `pos[0] - origin[0]`. Set your editor to use spaces for Go and disable automatic `gofmt` on save if it restores tabs.

From the repository root, run `go run ./cmd/pmfmt -w` to format hand-written Go files or `go run ./cmd/pmfmt` to check them without writing. Append individual paths to limit either command, for example `go run ./cmd/pmfmt -w runtime/gpi.go`.

### Web formatting

Run `npm ci --ignore-scripts` once to install the pinned development formatter. Use `npm run format:web` to apply the project layout and `npm run check:web` to test and verify it. Use single quotes and JSDoc in hand-written JavaScript. The formatter uses Prettier 3.5.3 for HTML, JavaScript and TypeScript, expands control bodies and separates statement groups and switch clauses. It skips generated web assets and guest files. The desktop runs without npm.

### Tests

Go tests live beside their packages. The compiler excludes `*_test.go` files from regular builds. Tests for virtual files, LX records, bitmap decoding and font selection run without an OS/2 installation. Integration tests use the original archives when present. For native guest tests, make the CPU library available first.

```powershell
$env:PMANYWHERE_UNICORN = (Resolve-Path .\release\unicorn.dll).Path
go test -count=1 ./...
go vet ./...
.\scripts\check-deps.ps1
go test ./runtime -run '^$' -bench . -benchmem
go doc -all ./runtime

# After building the web desktop, exercise the prepared examples in Wasm.
node .\scripts\test-web.cjs
```

For a live desktop check, set `PMANYWHERE_UI_TEST=1` and run `go test -count=1 ./internal/desktop`. This checks the window, title, toolbar and history popup at 96 and 144 dpi. To repeat the font and application tests with your private cache, set `PMANYWHERE_TEST_FONT` to its absolute path. Use `PMANYWHERE_TEST_FACE` with an outline font path for the live desktop and Wasm tests. Leave both variables unset for the portable test suite.

### Reporting a compatibility problem

Please file bug reports only for [listed compatible programs and verified features](docs/compatibility.md#bug-report-scope). For other programs or missing APIs, [contribute an implementation](CONTRIBUTING.md) with a focused test. Keep requests for unsupported applications and APIs out of the issue tracker.

Include the program version, host OS or browser, frame style, display scaling, `-font-info` output and steps to reproduce. Include the first failing API or a short, reviewed `-trace` excerpt. Remove personal paths and file contents. Keep original executables and system resources out of issue attachments.

## Assess a new application

Use `python scripts/assess.py apps --inventory` to scan a whole folder of EXEs and ZIPs without executing guest code. It lists each unresolved import with its callers. [Inventory mode](docs/assessment.md#scan-an-application-collection) explains how to supply a companion DLL and get a JSON report.

On Windows, run `.\examples\pm.cmd -apis web/demos/pascal/COAST.EXE` for a static list or `.\examples\pm.cmd -audit -headless web/demos/pascal/COAST.EXE` for JSON with observed dispatch counts. [Assess an application](docs/assessment.md) shows how to check independent menu paths, identify shared blockers and estimate the work remaining.

## Distribution and licenses

- **[OS/2 Warp Version 4](https://www.os2site.com/sw/info/books/OS2_Warp_Certification_Handbook-SG24-4869-00.pdf#page=85)** © IBM Corp. 1987, 1996. All rights reserved. OS/2 is a trademark of IBM. PM Anywhere is an independent project and does not include the OS/2 operating system.
- **[PMApp](internal/vp/pmapp/README.md)** includes the reduced framework, original Pascal sources and matching resources under the [MIT License, © 1995–2002 Christoph Bratschi](internal/vp/pmapp/LICENSE).
- **Virtual Pascal 2.1 build 279** is separate freeware. Keep the [complete original ZIP](web/pascal/vp21b279.zip) unchanged with its [own license](web/pascal/VP-LICENCE.txt). The reduced installation is created locally and must stay private.
- **PM Anywhere** source code is available under the [MIT License](LICENSE). Keep the copyright and permission notice with copies and substantial portions of the code. Third-party software, guest applications and fonts retain their own terms.
- **Unicorn and Unicorn.js** use [GPLv2](third_party/unicorn/COPYING). For releases that include the engines, distribute the combined builds under GPLv2 and provide complete corresponding source alongside the downloads, including the exact engine sources, local changes and build scripts. This includes the CPU module delivered to browsers. The [runtime guide](docs/runtime.md#webassembly-cpu) describes the engine changes.
- **Workplace Sans** comes from the author's [bitmap-enabled 1.04 archive](https://www.altsan.org/creative/fonts/workplace/wpsu_bit_104.zip). The two TTFs are unmodified. Keep the [copyright notice and SIL Open Font License 1.1](internal/pmfont/workplace/wpsu.txt) with distributions. Use `.\examples\pm.cmd -font-license` to read it. The web build also writes `web/vendor/workplace-sans.txt`.
- **Other dependencies** include the [Go fonts](third_party/go-fonts.txt), [Go libraries](go.mod) and Tcl/Tk. Keep their notices with distributions. The Windows `tk` directory includes `distribution-license.txt` and a `license.terms` file in each script archive. See [native dependencies](docs/runtime.md#native-dependency) for build inputs and verification.
- **Original applications** are distributed as [unchanged ZIPs](apps/README.md) with their own licenses, manuals and credits. The original DOOM, PMView Pro and SysBench icons identify separate downloads. GitHub Pages serves the complete, unchanged PMView Pro 3.23 English installer from Hobbes on demand. The [publisher’s license](https://pmview.com/help/pmview/license_agreement.html) covers the 31-day trial. Keep the installer out of Git and all distribution packages.
- **Private files** include `DSPRES.DLL`, extracted WarpSans data, disk images, local compiler kits, additional installers and personal documents. Keep them outside public releases.

From 1.4 onward, download `pm-anywhere-source.zip` alongside the native packages for the corresponding project source, Go dependencies and matching Unicorn sources. The [public desktop](https://cbratschi.github.io/pm-anywhere/) offers its own sources and notices.

For a source release, review `git ls-files` and create an archive from the intended tag or commit. For a public browser build, start in a clean checkout, omit `-Demo` and publish only the [listed web assets](web/demos/README.md) with the required notices. The packager verifies the original archives and excludes locally installed extras.

Copyright © 2026 Christoph Bratschi · [PM Anywhere source](LICENSE) · [PMApp](internal/vp/pmapp/LICENSE) · [Virtual Pascal](web/pascal/VP-LICENCE.txt)
