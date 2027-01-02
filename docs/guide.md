# Using PM Anywhere

[Back to the quick start](../README.md#quick-start) · [Launchers and required files](../README.md#launch-the-examples) · [Compatibility](compatibility.md)

I wrote Bitmap Viewer, File Browser, Editor+ and Mixomat for OS/2. I started with them because I know what should happen when you click a button or open a file. PM Anywhere runs their original, unmodified OS/2 code on the computer you use today. You can try all four from **Start** without installing OS/2.

**Start with the included examples.** PM Anywhere implements only a subset of the OS/2 APIs. Your own EXE may need additional API functions before it can start or complete a particular task. The [compatibility table](compatibility.md) lists the versions and features I’ve tested.

[Browser](#run-in-a-browser) · [File Browser](#try-file-browser-101) · [Bitmap Viewer](#try-bitmap-viewer-on-windows) · [Editor+ and Mixomat](#try-editor-and-mixomat) · [PMView](#try-pmview-pro) · [SysBench](#try-sysbench) · [Virtual Pascal](#virtual-pascal-playground-and-original-ide) · [Command line](#run-from-powershell) · [Frames](#frame-styles) · [Fonts](#screen-fonts)

## Run in a browser

1. [Open the PM Anywhere desktop](https://cbratschi.github.io/pm-anywhere/). For offline use, [generate the local demo](release.md#repository-demo) from a checkout and open `demo/index.html`.
2. **Bitmap Viewer** opens with a spiral. Click the right arrow to see the Julia set. The original `BITMAP.EXE` chooses the next image in the OS/2 bitmap array.
3. Choose **Start → File Browser**. Click the **+** next to `C:\` and open `NOTES.TXT`. Append `#file-browser` to the desktop URL to start with File Browser.
4. Try **Start → Editor+** to edit a copy of the notes. In **Start → Mixomat**, accept port **220H** and move the volume sliders. The mixer is virtual.
5. [Virtual Pascal](#virtual-pascal-playground-and-original-ide) is ready to use. Choose **Start → VP IDE** and press **F9** to compile the example offline.

Drag an edge or corner of a resizable window. Double-click its title bar to maximize it or return to the previous size. A fixed dialog keeps its OS/2 dimensions. If the browser is too small, PM Anywhere scales the whole dialog so you can still reach every button.

If a launch takes a moment, look at the lower right of the desktop. Each program has its own status. A transfer shows a percentage when the size is known or the amount received otherwise. After it reaches 100%, the runtime may still need to verify and unpack the program. You can use other windows while you wait.

The browser needs WebAssembly, BigInt and Canvas 2D. All five bundled examples work offline. [DOOM for OS/2](#try-doom-for-os2), [PMView Pro](#try-pmview-pro) and [SysBench](#try-sysbench) are optional downloads. PM Anywhere verifies each archive before opening it.

### Try your own program

Drop a trusted OS/2 EXE or ZIP onto the desktop or choose **Start → Open program…**. Select an executable if the ZIP contains several. If a call is missing, the [contribution guide](../CONTRIBUTING.md#bringing-your-own-program-to-pm-anywhere) explains how to add it to the shared runtime and write a regression test.

If a program expects data beside its executable, select **Start → Open ZIP as folder…**. On the command line, use `pm -zip-folder -member bin/tool.exe package.zip`. PM Anywhere copies the executable's folder and its subfolders to a writable guest directory such as `C:\TOOL`. The expanded folder can hold up to 16 MiB. Changes stay in the virtual drive. Use Export or a native workspace to keep them after quitting. The ZIP stays unchanged.

### Use a native package or a source build

For native windows, [start the Workplace](desktop-package.md#start-the-native-launcher).
For a local browser session, run `./scripts/build-web.ps1` from PowerShell
in a checkout. Start `release/PMAnywhereWeb.exe` on Windows or
`./release/pmweb` on Linux and macOS. Leave it running while you use
the desktop. Press **Ctrl+C** to stop it. The command-line examples below
use the Windows source build. In native packages, omit `release\` from
native command paths.

### Clipboard and keyboard

A program can copy and paste between windows in the same PM session. Each
independent launch has its own clipboard on both the native and browser
desktop. To transfer text through the host clipboard, use copy and paste
in an editable host text field where the platform provides it. PM menu
commands operate on the guest clipboard.

In a PM dialog, use Tab and Shift+Tab to move between enabled controls.
Enter or Space activates a focused push button. In Help, Tab selects a link
and Enter follows it. Use the mouse wheel or a two-finger gesture to scroll
long pages, including File Browser directories and settings.

### Work with windows and files

- Each launch gets its own Wasm runtime, CPU and in-memory drive. The desktop supports up to eight independently launched sessions, subject to available memory. Files and folder snapshots stay in the browser. The local server supplies static assets and an optional screen font.
- Click a task button to minimize or restore its window. Use the adjacent window-list button or **Ctrl+Esc** to switch tasks. Drag the title bar to move a window. Drag its right edge, lower edge or bottom-right corner to resize it. Double-click the title bar to maximize and restore.
- Warp 4 uses a WarpCenter-style strip at the top. Warp 3 uses a compact LaunchPad-style strip at the bottom. These are host controls. The shared drive can also list installed program objects. See [Shared C:](text-browsers.md#shared-c-in-the-workplace).
- In File Browser, right-click a file and choose **New window…**. Both windows share the same process and virtual drive. Move them side by side and open a different file in each. Closing either window leaves the other open. Switch documents in the application menu on macOS or the system menu on Windows and Linux.
- To try the guest settings, enter `about:settings(color)` or `about:settings(replacelist)` in the address field. Hover over a bookmark category to open its submenu. Hold the pointer near a clipped menu's upper or lower edge to scroll.

For a static site, serve the [web build](../web/demos/README.md) over HTTP or HTTPS with `application/wasm` for both Wasm files. You can also build the loopback launcher beside the web directory with `go build -o pmweb ./cmd/pmweb`. The first browser build downloads and checks the pinned Unicorn.js package. It needs neither the native CPU library nor Tk.

Use F10 or Alt with an underlined letter to open a menu, arrows to navigate and Escape to dismiss it.

![PM Anywhere desktop with OS/2 programs and shortcuts](desktop.png)

## Using a touchscreen

In the browser, tap a program in **Start** to open it. The desktop and the
Pascal playground accept touch input without a mouse or hardware keyboard.

- **Afterglow** — Touch the sky and drag. The sun and its reflection should
  move before you lift your finger.
- **File Browser** — Press and hold a file for about half a second to open
  its context menu. Swipe vertically to scroll. Start a selection by
  dragging sideways. Tap the address field to type with the device keyboard.
- **SysBench** — Choose **File → Expand All**. Swipe up to read later
  results, drag the thumb on the right or tap either scroll arrow.
- **Editor+ and the Virtual Pascal IDE** — Tap the text area for an on-screen
  keyboard. Tap **Shift**, **Ctrl** or **Alt** and then the next key. For
  example, tap **Alt** and **x** to leave the IDE. **F1–F12** also gives you
  Home, End, Page Up, Page Down, Insert and Delete.

Use **Top** or **Bottom** to move the keyboard if it covers the line you
are editing. Choose **Hide** to dismiss it. Reopen it from the window's
system menu or with **Keyboard** in the playground IDE. Selecting Deutsch
switches to QWERTZ with umlauts. For a Swiss browser locale, the keyboard
shows **Ctrl** and a hyphen on the bottom letter row. In other regions
the German layout shows **Strg** and the German sharp S.

The layout still follows the original program. A larger screen helps
with small PM controls. Browser touch emulation has covered the operations
above. Physical tablets and phones still need testing.

## Try File Browser 1.01

On Windows, double-click [FileBrowser.cmd](../examples/FileBrowser.cmd) in the examples folder to open File Browser in its own seamless window. The default frame uses Warp 4. Run `.\examples\FileBrowser.cmd -native` for the Windows title bar. The script passes other options through, including `-lang de` and `-mount "D=C:\My Files"`.

These commands open the Windows and browser versions from a source build. Both run the original `FBROWSER.EXE` from `apps\fbrowser.zip`. On Linux and macOS, use `sh examples/run.sh files` for a native window.

```powershell
.\release\PMAnywhere.exe -file-browser
.\release\PMAnywhereWeb.exe -file-browser
```

1. Click the **+** next to `C:\` in the tree. Open `SDK`, then expand it to see `FBCENTER`. Select `FORMLET.PAS` in the file pane to read a Pascal source file from the application archive. For the [text view shown here](file-browser-text.png), open `C:\NOTES.TXT`.
2. Use the arrow in the address field to see File Browser’s own **Window History**. Select a row with the mouse or use ↑, ↓ and Enter. Escape closes the list. Use **Back** to return and open `HELLO.XML`. Enter a virtual path in the address field and press Enter. **Home** opens File Browser's own help. Use the mouse wheel or Page Up and Page Down to scroll.
3. On macOS, open the application menu next to the Apple logo. Elsewhere, click the icon at the top left to open the **system menu** or choose **Window** in host-window mode. Choose **Drives…**, select a free letter from D through Z and choose **Mount folder…**. Select a small folder, such as this repository's `examples` folder. Mounting keeps the current location. **Drives…** lists mounted roots in every session. In File Browser, type the new root (for example `D:\`) in **Address** and press Enter. To list new drives in the [tree view](file-browser-tree.png), right-click the directory pane and toggle **View → Show tree** off and on. Use File Browser’s Back button or enter `C:\` to return.
4. To add a single document to `C:\`, choose **Import…** from the same menu. Click **Reload** on the guest toolbar to refresh a directory that is already open.

Drag from empty space around a complete row, including its icon, to select a file. Shift-click toggles individual selections. The circular directory icon remains above the selected file information. Drag the right edge of the tree or the address control to resize it. Hover over a clipped tree label to see File Browser's full text. Hover over a folder icon to see its animation. A: and B: represent empty 3½-inch and 5¼-inch diskette drives. C: is the virtual boot drive.

Click **Address** to open File Browser Bookmarks. Hover over **Settings** and choose **General**. File Browser creates the controls inside its file pane. The green check applies changes and the red cross cancels them. Changes last for this session. For example, set **Home** in one window, accept it, then click the Home button in the other. Both windows use the new destination. The native host also applies the theme, language and Mac scale to all windows in this session.

Right-click the tree, file list, text document or Address label for the corresponding guest menu. Right-click an enabled Back or Forward button to see its history. Use the guest toolbar buttons to go back and forward.

Choose a folder you are comfortable sharing. The guest can read every included file. Browser sessions and native launches without a workspace use temporary read-only snapshots. Start a new session to pick up host edits. Native snapshots skip symbolic links and special files. The browser requires a directory picker, omits empty directories and keeps the selection on your device. A [native workspace](#native-application-launcher-and-saved-workspaces) can remember folders and synchronize changes if you enable write access.

Allow space for startup files and samples. An ordinary session supports 128 files and 256 directories, including drive roots. In the browser the ordinary limits are 16 MiB per file and 32 MiB per drive snapshot. Native files use [available host space](runtime.md#native-storage-limits). Pass `-disk-limit-mib 512` to share a 512 MiB quota across writable volumes. ZIP input and expansion limits are separate. Both hosts default to JFS. Choose `-filesystem HPFS` on native or `?filesystem=hpfs` in the browser to use HPFS allocation units. See [compatibility](compatibility.md) for other limits.

Virtual drives keep [Unicode filenames](runtime.md#unicode-volume-names).
An OS/2 program sees names it can reopen in its process code page, usually
CP850. For example, a folder containing `Zürich.txt` and `東京.txt` mounts
as a whole. The first file appears in the CP850 file picker. The second
remains available to the host file manager and, on virtual C:, to web
export. To open it in a CP850 application, give a copy a compatible name.
Avoid names that differ only by case or by the composition of an accent.

## Try Bitmap Viewer on Windows

![Bitmap Viewer 1.20 displaying the sample spiral in a Warp 4 window](warp.png)

1. Double-click **PMAnywhere.exe**. The launcher starts the original Bitmap Viewer 1.20 from `apps\bitmap.zip` with `C:\GALLERY.BMP`. Click the right arrow for the Julia set and the left arrow to return to the spiral. The original EXE controls navigation within this two-image OS/2 bitmap array.
2. Choose **File → Open…** to select `JULIA.BMP` or `SPIRAL.BMP` individually. Both arrows are disabled for a single picture. Reopen `GALLERY.BMP` to navigate again. Choose **Import…** to copy another BMP into the virtual drive. The folder button opens the same picker. Use **Bitmap → Stretch** and resize the window.
3. Click the upper-left icon for the system menu. Select a style or **Deutsch**. Double-click the title bar to maximize or restore. Double-click the icon to close the window. **Ctrl+Shift+T** cycles styles. **Ctrl+Shift+L** switches languages.
4. Close the application through **File → Quit**. Closing discards the virtual drive and all guest changes.

To try another program, drop its **OS/2 EXE** or a **ZIP containing one EXE** onto the `PMAnywhere.exe` icon in Explorer. An open native application window does not accept program drops. For archives with several programs, use `-member`. Compatibility depends on the APIs the guest actually calls.

## Try Editor+ and Mixomat

Choose **Start → Editor+** or **Start → Mixomat** on the browser desktop. The source tree includes [eleven original, unchanged OS/2 archives](../apps/README.md) in `apps/`. The manuals, credits and registration instructions are part of those historical distributions. Mixomat 2.00 is the original 30-day shareware version.

For native Windows examples, run these commands from the project directory after building the launchers.

```powershell
.\examples\pm.cmd -member MIXOMAT.EXE -args '/CHECK' .\apps\mixom200.zip
.\examples\pm.cmd -member MIXOMAT.EXE .\apps\mixom200.zip
.\examples\pm.cmd -export 'C:\HELLO.XML=edited.xml' .\apps\edp101b2.zip .\examples\hello.xml
```

**Editor+ 1.00 and 1.01 beta 2** use the original text buffer, menu commands and GPI drawing. In 1.01 beta 2, open **Tools → Calc** or select a notebook page from **Options**. Press F2 to save. The example exports the virtual file to a new `edited.xml`. Choose a fresh destination on each run. The source XML stays untouched. For a new document, choose **File → Save as** and give it a virtual filename.

**In a browser**, save your changes inside the program first. Click the window icon at the top left, choose **Export…** and select documents on the session's virtual `C:\` drive. Use **Ctrl** on Windows or Linux, **Command** on a Mac, or **Shift** for a range.

One file downloads directly. For example, saving `NOTES.TXT` in Editor+ and exporting it preserves its original bytes and code page. Unrecognized file types get a `.bin` suffix. Several selected files arrive in one `PMAnywhere.zip` with their relative folders intact. Export leaves the virtual files and any host originals unchanged. Save what you need before closing the session.

To preserve OS/2 extended attributes on one file, select **ZIP with EAs**. Multiple-file ZIPs include them automatically. To restore the files, select **Import ZIP as folder…** in the system menu. For example, `Saved.zip` becomes `C:\SAVED`. An existing folder is left alone. Use a new archive name to import another copy. Plain **Import…** still imports the ZIP itself.

In the native launcher's **Files & Drives**, choose **ZIP + EAs…** for one file or **Export…** for a selection. A multi-file ZIP includes the extended attributes. Use **Import ZIP…** to restore a folder. From a terminal, add `-export-zip` to a normal export, for example `-export-zip -export 'C:\NOTES.TXT=notes.zip'`. The destination must be new.

**PM INI Editor 1.0** is a Pascal test program. In a checkout with the compiler and runtime built, run `sh examples/run.sh pmini`. Select **User** or **System**, then an application and key. Use a disposable private profile to try binary changes. **Save** writes the value. **Revert** rereads the file. The editor uses 16-byte hex rows and preserves the length of multirow values. The example starts on a temporary virtual drive unless you explicitly select a workspace.

**Mixomat 2.00** controls the virtual Sound Blaster 16. Confirm **220H** with **OK**. Its own check should report port 220, DSP 4.5 and status Ok! Reopen **Settings** to navigate the notebook. The mixer is a fixed dialog with a 602 × 344 client area. Changing the frame style or closing Settings keeps that size. Click the master meter, toggle L/R lock, then change one channel. The bundled `SCOPE.EXE` displays a silent signal. Audio capture is unavailable.

### Control playback with Mixomat

Keep the program playing and open Mixomat in a second window. **Master** changes both streams, **Voice** changes digital effects and **MIDI** changes the synthesized music. These controls leave the computer's volume unchanged. Native windows share levels through the current user's cache. Browser windows share them within one PM Anywhere desktop. Click inside the program if the browser has suspended audio.

## Try DOOM for OS/2

[Start DOOM for OS/2 Warp](https://cbratschi.github.io/pm-anywhere/?launch=doom) or choose **Start → DOOM for OS/2** on the 1.2 desktop. On the shared link, select **Download and start** the first time. The browser checks the 2.4 MB [shareware archive](https://ecsoft2.org/doom-os2) and reuses a verified local copy when storage is available. If the transfer is blocked, select the original `dmos219s.zip` in the file dialog. Leave it intact. The [OS/2 beta](https://doomwiki.org/wiki/OS/2) runs inside the emulator.

Use the arrow keys to move and turn, **Ctrl** or the left mouse button to fire, and **Space** to operate doors and switches. Press **1** for fists and **2** for the pistol. **3** through **5** select other weapons once you pick them up. The original Options dialog offers two window sizes. Click in the game or press a key if the browser pauses audio. Use [Mixomat](#control-playback-with-mixomat) to adjust music and effects separately.

From the root of an extracted 1.2 package or a built checkout, run `sh examples/run.sh doom` on macOS or Linux. On Windows, open `examples\Doom.cmd`. To adjust the music and effects independently, start the second command in another terminal.

```sh
sh examples/run.sh doom
sh examples/run.sh mixomat
```

The native launcher looks in `apps/`, then the user cache, then downloads the verified archive on demand. To keep a copy in `apps/`, run `./pm -download doom` from the package root or `./release/pm -download doom` from a checkout. In PowerShell, use `.\examples\pm.cmd -download doom` or the checkout’s `./scripts/get-apps.ps1 -Doom`.

To use an existing ZIP outside the package, run `./pm -member DOOM.EXE /path/to/dmos219s.zip` or drop the ZIP on the browser desktop and choose `DOOM.EXE`. The guest sees the original files in `C:\DOOM`. Each launch gets a fresh working directory. Changes made in the guest last for that session. The cached ZIP remains unchanged.

### Share a launch link

Append `?launch=doom` to the desktop URL, as in `https://cbratschi.github.io/pm-anywhere/?launch=doom`. For a local build, append the same query to `demo/index.html`. The URL selects a program by name. It carries no guest files, settings or saved game.

| Program | URL suffix |
| --- | --- |
| Bitmap Viewer | `?launch=bitmapViewer` |
| File Browser | `?launch=fileBrowser` |
| Editor+ | `?launch=editor` |
| Mixomat | `?launch=mixomat` |
| DOOM for OS/2 | `?launch=doom` |
| PMView Pro | `?launch=pmview` |
| SysBench | `?launch=sysbench` |
| Virtual Pascal IDE | `#vp-ide` |

## Try PMView Pro

[Launch PMView Pro](https://cbratschi.github.io/pm-anywhere/?launch=pmview) directly, click its original desktop icon or choose **Start → PMView Pro**. On first use, the public desktop downloads the complete, unchanged PMView Pro 3.23 English trial from GitHub Pages. PM Anywhere checks its SHA-256 digest and opens the program, help and tips in memory. The browser saves the verified installer locally in IndexedDB when available. The [publisher’s license](https://pmview.com/help/pmview/license_agreement.html) covers the 31-day trial.

The offline desktop can also download the installer from Pages while you’re connected. If you’re offline or the download is blocked, use **Choose file…** or drop the original `pmvos2e_323.exe` from [Hobbes](https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe) onto the dialog. Leave the installer closed.

On Windows run [PMView.cmd](../examples/PMView.cmd). On Linux or macOS run `sh examples/run.sh pmview`. The launchers check `apps/` and your user cache for a verified installer before downloading it. You can also put the unchanged file in `apps/` first. Windows opens the spiral sample by default. To use a different image, drop it onto the script or run `.\examples\PMView.cmd .\apps\JULIA.BMP`.

Try **Color → Negative**. The original OS/2 program transforms the pixels. Its menus remain in English when you change the desktop language.

Drag a rectangle in the image. PMView shows the selection dimensions in a small, modeless window. **View → Show → Selection Info** is checked by default, even before you make a selection. Uncheck it to hide the window while keeping the rectangle. Check it again to show the window for the current selection. Click outside the rectangle to clear it.

Choose **File → New → PMView Window** for a second instance. Dismiss the trial's About and Tip of the Day dialogs. Open `JULIA.BMP` there and leave the spiral in the first window. Each [independent session](runtime.md#independent-pm-sessions) has its own CPU and a private copy of the original session's documents. Later edits stay in the window that made them.

Try **File → Open** and select `JULIA.BMP` by its thumbnail. In **File → Save as**, open **Options**, cancel that dialog, enter a fresh BMP name and save. Reopen the copy from the virtual drive. Choose **File → Convert**, select PNG, give the result a new name and export it from the system menu to keep a copy. Drag in the image to select an area. Reverse direction to shrink it. Release the mouse, then hover over a corner or the middle of an edge. The pointer follows the selected handle. Try Crop and Undo. **Color → Solarize** shows the effect in the image window. Cancel restores the original pixels. **View → Show → Tool Bar** hides and restores the 13 guest-painted buttons.

In **File → Open**, select multiple thumbnails with Ctrl or Shift. Double-click a thumbnail to open it. **Open in New Window** creates a separate session for each selected image, up to the desktop limit. Opening a slideshow uses the existing image window and a separate controller. Its preview uses the file's stored thumbnail. Create a thumbnail first if the preview is empty.

Try **Help → Keys Help** and select **General keys**. Use the mouse wheel or Page Down to move through the table. **Previous** returns to the shortcut list. For context help, open **View → Preferences** and press F1. Close Help to continue in the same dialog. The [Help Manager](runtime.md#help-manager) reads the trial's original English book. Changing the system language translates its navigation controls.

All 422 imports in this build have a runtime mapping. The [API assessment](assessment.md#pmview-pro-323) separates mappings, observed calls and direct tests. See [verified workflows](verification.md#pmview-pro-323) before reporting a problem. Scanning needs an unavailable TWAIN driver. Printer drivers, advanced help features and untested codec settings remain outside the verified scope.

## Try SysBench

Choose **Start → SysBench**. The first launch requests and verifies the [SysBench 0.9.5d archive](https://hobbes.os2voice.org/sw/util/benchmark/sysb095d.zip). If the browser cannot download it, select the original `sysb095d.zip` when prompted.

On Windows run [Sysbench.cmd](../examples/Sysbench.cmd). On Linux or macOS run `sh examples/run.sh sysbench`. The launchers check `apps/` and your user cache for a verified ZIP before downloading it. For offline use, put the unchanged ZIP in `apps/` first.

Confirm **Machine Info** with **OK**. For a short test, choose **CPU-int → Dhrystone**, wait for **Ready** and choose **File → Expand All**. For the full suite, choose **File → Do all tests** and leave the tab in the foreground. Leave D: free for the virtual CD. See the [verification notes](verification.md#sysbench-095d) for the tested features.

To try simultaneous disk I/O, start a fresh session, confirm **Machine Info** and select **Disk I/O → Simultaneous I/O test**. The original `DISKIT.EXE` runs once per drive in overlapping time slices. The disk and CD tests use [read-only virtual devices](runtime.md#benchmark-devices-and-processes). Their results describe the simulation. They cannot measure the host disk or optical drive.

**Timing in development builds.** Raw virtual disk and CD reads run
without added waits. A fast run can exhaust a virtual disk before the
ten-second timer expires. If **Simultaneous I/O** shows `0.000` for a
disk, discard that result. Check the terminal or browser console for a
read past the last cylinder. Legacy counters can also overflow.

Use `sh examples/run.sh sysbench -pace-media` or
`examples\Sysbench.cmd -pace-media` to reproduce the older controller
model. In the browser use `?launch=sysbench&pace-media=1`. The model
affects only raw device timing. Always record the flag with your results.

## Virtual Pascal playground and original IDE

Choose **Start → VP IDE** for the original text-mode editor or open
[the Pascal Playground](https://cbratschi.github.io/pm-anywhere/playground/).
For offline use, [build the demo from source](release.md#repository-demo)
and open `demo/playground/index.html`. Both use the bundled Virtual Pascal
2.1 build 279 distribution. The [compiler guide](pascal.md) covers the
original VPC.EXE, VP2.EXE and how to rebuild the included framework.

The following commands use a native Windows build.

```powershell
.\release\PMAnywhereWeb.exe -playground
.\examples\pm.cmd -vpc -ide .\web\demos\pascal\HELLO.PAS
.\examples\pm.cmd -vpc -o .\release\hello.exe .\web\demos\pascal\CONSOLE.PAS
.\examples\pm.cmd .\release\hello.exe
```

[Launch VP IDE](https://cbratschi.github.io/pm-anywhere/#vp-ide) to open the original VP2.EXE in its own desktop window. You can also start it from the **VP IDE** shortcut. Press **F2** to save and **F9** to build. The first build prepares PMApp and can take a minute or more. Check the task button for progress. After **Success**, right-click the title bar and choose **Run EXE**. The program opens in a separate window while the IDE stays open. Export saved source from the same menu before closing the IDE.

In the playground, edit the interactive seascape or Game of Life and press **Ctrl+Enter**. Choose **VP IDE** for the original editor with keyboard and mouse input. Use **F2** to save, **F9** to build, **Ctrl+F9** to run and **Alt+X** to exit. If the file has changed, VP2 presents its own save prompt. VP2 gets a stub debugging session. Breakpoints and stepping are unavailable.

## Run from PowerShell

Open a terminal in the repository folder and put options before the program name.

```powershell
# Show the demo using German controls and eComStation styling.
.\examples\pm.cmd -bitmap -lang de -theme ecs

# Launch a raw OS/2 executable with a selected local image.
.\examples\pm.cmd -theme warp3 C:\OS2Apps\BITMAP.EXE C:\Pictures\sample.bmp

# Start with the host window manager and a blank viewer.
.\examples\pm.cmd -theme native .\apps\bitmap.zip

# Run the original console XML parser on a private copy of hello.xml.
.\examples\pm.cmd -member SDK/XMLCHECK.EXE .\apps\fbrowser.zip .\examples\hello.xml

# Mount examples as D: and open it in File Browser. Repeat -mount for more drives.
.\examples\pm.cmd -file-browser -mount "D=.\examples"

# Load File Browser without sample documents.
.\examples\pm.cmd -member FBROWSER.EXE .\apps\fbrowser.zip

# Compare two private copies with different base names.
.\examples\pm.cmd -args 'C:\' .\apps\dupefinder.zip .\one.txt .\two.txt

# Convert two PMMail messages and export a new mailbox.
.\examples\pm.cmd -args 'C:\*.MSG C:\INBOX' -export 'C:\INBOX=converted.mbox' .\apps\pmm2ns.zip .\one.msg .\two.msg

# Or answer the program's Source and Dest prompts over standard input.
.\examples\pm.cmd -stdin -export 'C:\INBOX=prompted.mbox' .\apps\pmm2ns.zip .\one.msg .\two.msg

# Inspect a program without executing any instructions.
.\examples\pm.cmd -inspect -member FBROWSER.EXE .\apps\fbrowser.zip
```

Additional documents go to the root of C: by default. Use `-import` to add files before the program name. File Browser opens the first explicit `-mount` drive or `C:\`. Other programs receive the first document as an argument, for example `C:\HELLO.XML`. Use `-args` to override the command line or open a remembered or writable drive. Use `-headless` to stop at the first idle PM message wait, `-trace` to log API calls and `-h` to list flags.

DupeFinder and PMM2NS request read/write handles. Import their inputs into virtual C: so read-only mounts do not cause skipped files. Pass both arguments to PMM2NS or use `-stdin`. Enter `C:\*.MSG` at **Source** and `C:\INBOX` at **Dest**. With `-stdin`, imported files stay on the drive and the first filename is no longer an implicit argument. Only this option lets the console host read UTF-8 lines for a blocking keyboard prompt. The console host exports one named virtual file after exit code zero. Only the user chooses the host path and existing files are protected.

## Frame styles

| `-theme` | Controls |
| --- | --- |
| [warp4](warp.png) | Default. Blue caption with beveled close, minimize and maximize buttons |
| [warp3](warp3.png) | Purple caption and two boxed buttons. Use the icon menu or double-click the icon to close |
| [candybarz](candybarz.png) | Centered caption, gradient and horizontal stripes |
| [ecs](ecs.png) | eComStation 1.2 style with smooth, DPI-scaled metallic buttons |
| native | Host decorations, menu and themed toolbar buttons |

In 1.4, click the window icon at the top left of an OS/2 frame on Windows or
Linux and choose **Scale**. Select **Automatic** to follow the display or
choose a fixed percentage from 100% to 200%. On macOS, use the application menu next to
the Apple logo. It shows the active program's name or **PM Anywhere**.
Use it to change the scale, window style or language, or to import a file. The initial Mac scale is 150%. In the OS/2 themes the
window icon opens the system menu. The application keeps its own menus in
the window. Select the caption of a conditional cascade to run its default
command or the framed arrow to open its submenu. Press Esc to dismiss one
level. The Help heading sits at the right edge of the action bar.

A system-menu style applies to the windows, dialogs and child sessions
opened by that launch. Other launches keep their own styles. On the web
desktop, the style selector in the desktop bar changes every open application.
The web desktop and Pascal preview offer Warp 4, Warp 3, CandyBarZ and
eComStation. Only the native launchers support host window decorations.

**Returning from Host window.** On Windows, click the icon on the native
title bar. Select **PM Anywhere – OS/2 Warp 4**.
**Ctrl+Shift+T** also returns to Warp 4 from the host style. The **Window**
menu (**Fenster** in German) offers the other styles on supported hosts.

The frame presets are independent recreations. The CandyBarZ preset models a striped theme and does not load plug-ins or external theme files. eComStation shipped with [eStyler](https://www.ecsoft2.org/styler2-and-estyler-ecomstation-ex-smart-windows). Visual references include [Warp 3](https://guidebookgallery.org/screenshots/os2warp3/), [Warp 4](https://guidebookgallery.org/pics/gui/desktop/full/os2warp4.png), [File Browser](https://bratschi.net/fbrowser/fbrowser.gif), [CandyBarZ](https://www.ecsoft2.org/candybarz) and [eComStation 1.2](https://www.operating-system.org/betriebssystem/_english/screen_gallery.php?bsgfx=ibm/ecs12_livecd-scr-01.jpg).

`-lang en` is the default. `-lang de` localizes the host controls, virtual picker and recognized menu labels. Guest-generated text, including About messages, stays in its original language. Add host translations in [locale.go](../internal/desktop/locale.go).

## Screen fonts

PM Anywhere bundles **[Workplace Sans](https://www.altsan.org/creative/fonts/workplace/index.html)** Regular and Bold by Alexander Taylor. This is the fallback family for a fresh checkout and the public web build. Its embedded bitmap metrics and scalable outlines differ from IBM WarpSans. Both hosts render text at device resolution. No system font installation is required.

### Choose your own fonts

Supply font files with `-font` before launching a guest. The first family replaces the default WarpSans request for this session. Repeat the option for a matching bold or italic face or for other families that a program requests by name. The launchers read only files you select. A guest cannot open a host font path.

```powershell
.\examples\pm.cmd -font "$env:WINDIR\Fonts\arial.ttf" -font-info
.\release\PMAnywhere.exe -font "$env:WINDIR\Fonts\arial.ttf" -font "$env:WINDIR\Fonts\arialbd.ttf" -file-browser
.\release\PMAnywhereWeb.exe -font "$env:WINDIR\Fonts\cambria.ttc" -file-browser
```

On a static site, close the running program, drop a font onto the idle page and then open an EXE or sample. This selection stays in browser memory until you replace the font or reload the page. The loopback launcher can also send explicitly selected font files to its page. Any local process with access to its port could request them. Use the idle page's file drop to keep a custom font entirely in the browser.

Supported inputs include TrueType, OpenType outlines supported by Go's sfnt reader, TTC/OTC collections and a subset of OS/2 FOCA bitmap files (`.fnt`, variable-width CP850 cells up to 16 × 16). Allow up to 32 faces in a combined 16 MiB selection. The runtime uses CP850 and does not implement complex shaping, color glyphs or variable font axis controls. Fonts with different proportions may change the guest layout. Avoid combining `-font` and `-workplace`.

### Optional original WarpSans

**First test version in 1.1.** The scalable outlines can still show differences in letter shapes and spacing at small sizes. To compare the same File Browser window with the bundled fallback, run `./pm -workplace -file-browser` on macOS or Linux, or `.\examples\pm.cmd -workplace -file-browser` on Windows. This leaves your private font cache intact.

If you have a licensed OS/2 or eComStation installation with the supported display resources, copy its `DSPRES.DLL` to a private folder outside this repository. Run the importer once, then restart the native application or the local web launcher.

```powershell
go run ./cmd/warpfont "C:\OS2Files\DSPRES.DLL"
.\examples\pm.cmd -font-info
.\release\PMAnywhere.exe -file-browser
.\release\PMAnywhereWeb.exe -file-browser
```

The importer reads four 9-point bitmap resources, regular and bold at 96 and 120 dpi. It saves CP850 glyphs and metrics to `PM Anywhere/warpsans.bin` under the user's configuration directory. On Windows this is `%APPDATA%\PM Anywhere\warpsans.bin`. It never runs the DLL. A missing or invalid cache selects the bundled fallback.

`.\examples\pm.cmd -font-info` shows the selected family. The local web launcher prints its selection and the browser console reports the family actually loaded. Only the loopback launcher offers the validated cache to its page. The build never copies it into `web`. Use `-workplace` on any launcher to force the bundled font for one run.

With a valid cache, PM Anywhere builds scalable strokes locally from the four IBM screen fonts. The curves are reconstructions. The original bitmaps supply each character's advance and baseline. Small adjustments within a character cell improve pairs such as `at` and `Ta` without moving the caret or changing the line width. The local web launcher and native app use the same spacing. The Warp 4 title uses the bold face. The guest sees a 96 dpi display.

On macOS, the themed frame uses process-local outlines for common PM fonts on Retina displays. The standard font dialog lists physical families and styles from the bundled fonts, explicit session fonts and supported Mac system fonts. The browser lists bundled and session fonts. Other proportional requests can use Go Regular and monospaced requests use Go Mono. See [text measurement](runtime.md#text-measurement-and-popup-windows) for the supported character boxes.

## Sharing an installed system

Use `-system-drive` when two trusted OS/2 programs should share files,
`CONFIG.SYS`, DLL search paths and both OS/2 profiles. Choose a **new**
directory for the system. Only one process can use it at a time. These
commands import a program and a document, then open the installed program
in a separate launch.

```sh
pm -system-drive ./guest-system -import ./EDITOR.EXE -import ./NOTES.TXT
pm -system-drive ./guest-system -args 'C:\NOTES.TXT' EDITOR
```

Use `-vio` for an installed text-mode command interpreter or installer.
Choose a separate system directory for each set of programs that should
see one another's data. For a complete installation, see
[WarpIN and 4OS/2](text-browsers.md#install-4os2-on-a-shared-system).

## Native application launcher and saved workspaces

Run `./pm` in an extracted macOS or Linux package or double-click
`PMAnywhere.exe` on Windows. From a checkout, use `sh examples/run.sh launcher`
or `.\release\PMAnywhere.exe`. Use `-launcher` when adding launcher options.
The launcher uses the PM notebook, push buttons, scrollbars and drop-down
frames. Original program icons share one display size. On macOS the
workplace caption and system menu use the selected PM theme. At small
window sizes the program details and settings form scroll independently.
The Launch and Save preferences buttons remain accessible.

**Discover** recommends programs. Untested OS/2 classics are grayed out
and cannot be opened from the catalog. **Programs** includes applications,
games and utilities such as SysBench. **Tests** contains diagnostics only.
Right-click the notebook border or a tab for the page list.
Browse categories, search by feature,
add favorites or sort by name, date, package size or local usage.
Optional downloads show transfer and verification progress.

Dates come from original ZIP members when available. The
[archive catalog](https://hobbes.os2voice.org/sw/graphics/viewer/old/index.html)
dates the English PMView Pro 3.23 installer to January 17, 2006.
**Settings** saves the theme and language and shows the workspace and
archive-cache folders. **Help** explains storage and local usage statistics.
Starts count after the guest's first successful run. The launcher records
elapsed time on exit, including idle time, without tracking input.

### Which programs can see my files?

Check the drive next to the program name. A running program also lists it
in the macOS application menu or, on other platforms, its system menu.

| Drive | Who sees your work? | What survives a normal exit? |
| --- | --- | --- |
| **Private C:** | One program and its windows | That program's documents, settings and folder connections |
| **Shared C:** | Programs installed or registered together on that system | Their common files, OS/2 profiles and installed shortcuts |
| **Temporary C:** | One session | Only files you export or save outside the session |

For example, after WarpIN installs a program, close the installer and choose
**Files & Drives → Installed programs**. The new shortcut uses the same
writable C: as WarpIN. A separate private copy of that program keeps its own
drive. By default, only one installed session can open Shared C: at a time.
That session sees the previous program's saved files and settings.

To share documents between two private programs, mount the same host folder
in each workspace. Each program sees the folder as it was when it opened.
Save and close the writer before opening the other program to read new files.
Grant write access only to the program that needs it.

### Try two installed programs together

The **live desktop preview** requires a build with this feature. On a native
host, start PM Anywhere with `-launcher -live-desktop`. In a browser, open
the desktop with `?liveDesktop=1`. Use a test drive and programs you trust.

1. In the native Workplace, open **Files & Drives → Installed programs**.
   In the browser, use the installed shortcuts on the Start menu.
2. Start a graphical PM program, then start a second installed one from
   the same Workplace or browser tab. Check for **Live desktop · Shared C:**
   in the macOS application menu or the program's system menu elsewhere.
   Private and temporary shortcuts stay separate.
3. Try copying text between windows or opening a file the other program
   just saved. A task switcher can see the other program's windows.
   Close both programs normally to save the common drive.

This preview excludes command prompts, document shortcuts and programs
with command access. A second Workplace or browser tab cannot join it.

### See open programs and end a session

Open **Running** in the native Workplace. Each row shows the program,
drive, local start time, elapsed time and host process ID. You can reopen the
Workplace to see sessions started by this version. Windows belonging to the
same session use one row. The browser manages its own sessions separately.

Use **Close** for normal work so the program can offer to save. If it stops
responding, select its row in **Running** and choose **End session…**.
On macOS, the application menu next to the Apple logo also offers this
command. The OS/2 window icon keeps its original window operations.
On other platforms, use the running program's system menu. The confirmation
defaults to keeping the program open.

Ending a session closes all its windows. It skips the normal exit save and
can lose unsaved work. It leaves earlier saves and any changes already
synchronized to a host folder in place. To end a browser session, use its
own system menu.

On a live desktop, **End session…** on a program leaves its neighbors
running. **Shared C: keeps the last saved state for the whole group.**
Changes from any of those programs since the desktop opened will be lost.
If the whole desktop freezes, the native Workplace also has a **Desktop host**
row. Ending that row stops every program on that desktop.

### Reopen a program

**Open program…** remembers the path to a selected OS/2 EXE or ZIP. For an archive, choose
the original program by its full member path. **Open program** uses the
usual program and library selection. **Open as folder** adds the data files
beside that EXE and below it. The launcher remembers the selected member and
layout. Choosing two members called `VIEW.EXE` from different directories
gives each its own files and preferences. Keep the original in place. If the executable name, archive or linked DLLs change, choose a
new workspace. Standalone HLP and INF books and the SysBench example are
temporary. Windows of one guest share its files. An independent session
started by the guest gets a temporary copy of eligible C: files without
the parent's drive mappings or permission to save to its profile.

The built-in persistent examples supply sample documents on C:. PMView
opens `SPIRAL.BMP`, Bitmap Viewer opens `GALLERY.BMP`, and Editor+ and
MDI Editor receive `NOTES.TXT`. A ZIP supplies a private working copy of
its program folder in `C:\APPS`. Existing documents and a preexisting
`APPS` directory take precedence. Editing the copy leaves the source ZIP
unchanged. Use `-starter-files` for the same behavior on a direct launch.

By default, the launcher keeps profiles under `PM Anywhere/workspaces` in
your user configuration directory. With `-launcher`, `-workspace <folder>`
selects the parent directory. On a direct launch, the same option selects
one profile. To start File Browser with its own saved drive from a macOS
or Linux build, run the following command.

```sh
./release/pm -workspace "$HOME/PM Files" -file-browser
```

### Manage files and folders

Close the program, then select it in **Files & Drives**.

- **Mount folder…** lets you select a letter from D: through Z: and a host
  folder, even before first launch. Keep the folder separate from the
  workspace. Read-only is the default. Choose **Read-write** explicitly to
  allow the program to create, replace, rename and delete host files at
  synchronization. **Forget mapping** removes the connection and its
  saved OS/2 metadata. Host files stay in place.
- **View / Export files…** opens a separate dialog. Choose a drive, search
  for a name and select a row. **View file…** previews text, images or
  hexadecimal data. Close the preview to keep your search and selection.
  Both this dialog and **Shared C:…** support multiple selections. Hold Shift
  for a range or Command on macOS (Ctrl on Windows and Linux) for individual
  files. Right-click the list and choose **Select all** to select the visible
  results. The keyboard shortcuts are Command+A on macOS and Ctrl+A elsewhere.
  **Export…** saves one file directly or multiple files in one ZIP with their
  folders and OS/2 extended attributes. If you select files on several drives,
  the ZIP groups them by drive letter. Use **ZIP + EAs…** to keep the attributes
  of a single file. Choose a new destination for every export.
- After the first launch, use **Import file…** for a document in
  `C:\IMPORT` or **Import ZIP…** for an archive. Imports preserve existing
  destinations. **Close** returns to the Workplace.
- **Show in Finder** on macOS or **Show folder** on Windows and Linux
  opens the private `C` directory or a selected mount in the host file
  manager. Close the program before editing files there.
  Keep `workspace.db` with the profile. It holds OS/2 metadata, including
  extended attributes. Back up the whole closed profile and the original
  program and mounted folders separately.

### Start fresh or undo a reset

1. Close the affected private program. Check **Running** if a window is stuck.
2. Select it in **Files & Drives** and choose **Reset / Restore…**.
3. Choose **Reset workspace…** and confirm. The Workplace saves the private
   drive, settings and folder connections. The next launch starts fresh.
4. To undo the reset, close the program, reopen **Reset / Restore…**, select
   a dated copy and choose **Restore…**. Any current workspace is saved first.

The Workplace keeps these copies locally. Resetting a private workspace
leaves the original program and mounted host folders alone. A restored
connection sees the current host files. If an operation was interrupted,
choose **Finish…** before launching again. Shared C: and temporary sessions
have no private workspace to reset.

### Save and recover changes

During a run, **Drives…** also lets you mount a folder. A profile remembers
the letter, folder and access mode. From the command line, use
`-mount "D=<folder>"` for read-only access or `-mount-rw "D=<folder>"`
with `-workspace` for write access. Each launch takes a fresh snapshot.
Save open documents in the guest, then choose **Drives… → Save workspace
and sync writable drives** or exit the program successfully.

A host change can block synchronization. This includes replacing a file
with a new copy that has identical contents or adding a host attribute to
the original. Keep concurrent editors closed during a save. Some files
may already have changed. Close the program and use **View / Export files…** to save copies
of pending guest files before resolving the conflict. Relink a missing
folder in **Files & Drives**. With pending writes, select the original
directory and **Read-write** on the same letter. Keep the
[recovery files](runtime.md#recovering-an-interrupted-save) intact.

For an older JSON workspace, confirm conversion when opening the folder
or run `pm -migrate-workspace <profile-folder>` separately. Conversion saves
and verifies a copy of the JSON in `legacy-workspace.backup.gz`. This
backup covers only the JSON file.

Keep older launchers in a separate workspace. An older launcher can treat
a converted profile as empty and create a new `workspace.json` beside
`workspace.db`. An interrupted conversion can also leave both files.
PM Anywhere stops before opening either save in this situation.

Close all launchers and back up the entire profile, including hidden
recovery folders. Keep the original `C` directory and `workspace.db`
together in place. A copied directory has a different identity.
If an older launcher created a separate version 1 JSON image, move
that `workspace.json` into its own empty profile folder after backup.
Compare both saves before synchronizing writable drives. If the JSON
references a native directory or the conversion was interrupted, keep
all files together for recovery. The two formats may share files.

For a trusted local development catalog, `-launcher-catalog <file.json>`
accepts rows with `Key`, `Name`, `Detail`, `Program`, optional `Member`,
`ZIPFolder`, `ImportDir`, `Arguments`, `Imports`, `ClientSize`, `Category`, `Tags`, `Transient`
and `Demo`. Relative paths start in the catalog directory. Set `Demo` to
true for a diagnostic test and `Transient` to true to start with a fresh
drive every time. The two settings are independent.

Set `"ClientSize": "640x420"` or pass `-client-size 640x420` to request
a larger initial drawing area in logical OS/2 pixels. This sends a normal
resize after the guest creates its main window. For example, Mesh Tool
starts with a 100×100 frame. The override gives it more room for the model.
Omit the option to keep the application's initial size. Fixed dialogs,
desktop windows and full-screen sessions keep their own dimensions.

Each page offers the categories present on that page. An optional
`"Category": "Books"` adds Books to the filter. The name `All` clears the
filter and is reserved. Use a list such as `"Tags": ["Text", "Help"]`
for searchable features. These labels have no effect on how the program runs.
