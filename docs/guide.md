# Using PM Anywhere

[Back to the quick start](../README.md#quick-start) · [Launchers and required files](../README.md#launch-the-examples) · [Compatibility](compatibility.md)

These walkthroughs use a local checkout with the Windows launchers in `release/`. For an extracted native package, run its launchers from the package root and omit `release\`. For Linux and macOS, use [the shell launcher](../examples/run.sh). The optional OS/2 applications are separate downloads. The [offline playground](../demo/playground/index.html) needs none of them.

[Browser](#run-in-a-browser) · [File Browser](#try-file-browser-101) · [Bitmap Viewer](#try-bitmap-viewer-on-windows) · [Editor+ and Mixomat](#try-editor-and-mixomat) · [PMView](#try-pmview-pro) · [SysBench](#try-sysbench) · [Virtual Pascal](#virtual-pascal-playground-and-original-ide) · [Command line](#run-from-powershell) · [Frames](#frame-styles) · [Fonts](#screen-fonts)

## Run in a browser

Double-click **PMAnywhereWeb.exe** in the extracted package or under `release/` in a checkout. It opens a loopback URL in the default browser. Keep the console open while using the site. Close it or press Ctrl+C to stop the server. To choose a browser manually, run `.\release\PMAnywhereWeb.exe -open=false` and open the printed URL. The browser needs WebAssembly, BigInt and Canvas 2D. The [standalone desktop](../demo/index.html) and [playground](../demo/playground/index.html) also work directly from disk.

Use **Start** or a desktop shortcut to launch a program. The demo build opens Bitmap Viewer initially. Append `#file-browser` to start File Browser directly. Run `.\scripts\get-apps.ps1 -More` before `.\scripts\build-web.ps1 -Demo` to include Editor+ and Mixomat. Program icons come from the OS/2 executables. Choose **Start → Open program…** or drop an EXE or ZIP onto the desktop to launch your own copy. Multi-program archives prompt for an executable.

- Each launch gets its own Wasm runtime, CPU and in-memory drive. The desktop supports up to eight independently launched sessions, subject to available memory. Files and folder snapshots stay in the browser. The local server supplies static assets and an optional screen font.
- Click a task button to minimize or restore its window. Use the adjacent window-list button or **Ctrl+Esc** to switch tasks. Drag the title bar to move a window. Drag its right edge, lower edge or bottom-right corner to resize it. Double-click the title bar to maximize and restore.
- Warp 4 uses a WarpCenter-style strip at the top. Warp 3 uses a compact LaunchPad-style strip at the bottom. These are host controls. They do not provide Workplace Shell objects or services.
- In File Browser, right-click a file and choose **New window…**. Both windows share the same process and virtual drive. In the browser they can sit side by side. The native host displays one guest frame at a time. Select another frame in the system menu or close the active frame to return to the previous one.
- To try the guest settings, enter `about:settings(color)` or `about:settings(replacelist)` in the address field. Hover over a bookmark category to open its submenu. Hold the pointer near a clipped menu's upper or lower edge to scroll.

For a static site, serve the [web build](../web/demos/README.md) over HTTP or HTTPS with `application/wasm` for both Wasm files. You can also build the loopback launcher beside the web directory with `go build -o pmweb ./cmd/pmweb`. The first browser build downloads and checks the pinned Unicorn.js package. It needs neither the native CPU library nor Tk.

Use F10 or Alt with an underlined letter to open a menu, arrows to navigate and Escape to dismiss it.

![The optional local desktop with installed guest applications](desktop.png)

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
changes the letter layout to QWERTZ with umlauts and ß.

The layout still follows the original program. A larger screen helps
with small PM controls. Browser touch emulation has covered the operations
above. Physical tablets and phones still need testing.

## Try File Browser 1.01

On Windows, double-click [FileBrowser.cmd](../examples/FileBrowser.cmd) in the examples folder to open File Browser in its own seamless window. The default frame uses Warp 4. Run `.\examples\FileBrowser.cmd -native` for the Windows title bar. The script passes other options through, including `-lang de` and `-mount "D=C:\My Files"`.

After building the desktop and staging the optional web demos with `scripts\build-web.ps1 -Demo`, these commands launch the desktop and web versions respectively. Both launchers load the original `FBROWSER.EXE` from `apps\fbrowser.zip`. With the optional demos staged, you can also double-click **PMAnywhereWeb.exe** and select **File Browser** on the page.

```powershell
.\release\PMAnywhere.exe -file-browser
.\release\PMAnywhereWeb.exe -file-browser
```

1. Click the **+** next to `C:\` in the tree. Open `SDK`, then expand it to see `FBCENTER`. Select `FORMLET.PAS` in the file pane to read a Pascal source file from the application archive. For the [text view shown here](file-browser-text.png), open `C:\NOTES.TXT`.
2. Use the arrow in the address field to see File Browser’s own **Window History**. Select a row with the mouse or use ↑, ↓ and Enter. Escape closes the list. Use **Back** to return and open `HELLO.XML`. Enter a virtual path in the address field and press Enter. **Home** opens File Browser's own help. Use the mouse wheel or Page Up and Page Down to scroll.
3. Click the application icon at the top left to open the **system menu**. In native host-window mode use **Window**. Choose **Drives…**, select a free letter from D through Z and choose **Mount folder…**. Select a small folder, such as this repository's `examples` folder. File Browser opens its root. Expand a drive or select a folder in the [tree view](file-browser-tree.png). Click `..` or use Back to return. The system menu also lets you switch back to `C:\`.
4. To add a single document to `C:\`, use **Import…** in the system menu. The guest toolbar stays unchanged. Use Alt+Left and Alt+Right for history or F5 to reload the current virtual location.

Drag from empty space around a complete row, including its icon, to select a file. Shift-click toggles individual selections. The circular directory icon remains above the selected file information. Drag the right edge of the tree or the address control to resize it. Hover over a clipped tree label to see File Browser's full text.

Click **Address** to open File Browser Bookmarks. Hover over **Settings** and choose **General**. File Browser creates the controls inside its file pane. The green check applies changes and the red cross cancels them. Changes last for this session.

Right-click the tree, file list, text document or Address label for the corresponding guest menu. Right-click an enabled Back or Forward button to see its history. Mouse side buttons navigate where the host delivers them to the window. Alt+Left and Alt+Right also work.

Mounts are read-only snapshots of the selected folder and its subfolders. The guest can read every included file. Choose a folder you are comfortable sharing with that guest. The snapshot stays in memory until you close or replace the guest. Start a new session to pick up later host changes. Native mounts skip links and special files. Browser mounts require a directory-capable file picker and omit empty directories. The page never uploads the selection.

The 128-file and 32 MiB session limits include the EXE, history and examples. Each file must fit in 16 MiB. The host rejects an oversized selection, duplicate names after case folding and names outside code page 850. For other limitations see [compatibility](compatibility.md).

## Try Bitmap Viewer on Windows

![Bitmap Viewer 1.20 displaying the sample spiral in a Warp 4 window](warp.png)

1. Double-click **PMAnywhere.exe**. The launcher starts the original Bitmap Viewer 1.20 from `apps\bitmap.zip` with `C:\GALLERY.BMP`. Click the right arrow for the Julia set and the left arrow to return to the spiral. The original EXE controls navigation within this two-image OS/2 bitmap array.
2. Choose **File → Open…** to select `JULIA.BMP` or `SPIRAL.BMP` individually. Both arrows are disabled for a single picture. Reopen `GALLERY.BMP` to navigate again. Choose **Import…** to copy another BMP into the virtual drive. The folder button opens the same picker. Use **Bitmap → Stretch** and resize the window.
3. Click the upper-left icon for the system menu. Select a style or **Deutsch**. Double-click the title bar to maximize or restore. Double-click the icon to close the window. **Ctrl+Shift+T** cycles styles. **Ctrl+Shift+L** switches languages.
4. Close the application through **File → Quit**. Closing discards the virtual drive and all guest changes.

To try another program, drop its **OS/2 EXE** or a **ZIP containing one EXE** onto `PMAnywhere.exe` in Explorer. Dropping onto an already open guest window is outside this prototype. For archives with several programs, use `-member`. Compatibility depends on the APIs the guest actually calls.

## Try Editor+ and Mixomat

The extra archives stay in the ignored `apps` folder. Run these commands from the project directory after building the launchers.

```powershell
.\scripts\get-apps.ps1 -More
.\release\pm.exe -member MIXOMAT.EXE -args '/CHECK' .\apps\mixom200.zip
.\release\pm.exe -member MIXOMAT.EXE .\apps\mixom200.zip
.\release\pm.exe -export 'C:\HELLO.XML=edited.xml' .\apps\edp101b2.zip .\examples\hello.xml
```

**Mixomat 2.00** uses a private Sound Blaster 16 mixer. Its own check should show port 220, DSP 4.5 and status Ok! On first launch, confirm port **220H** with **OK**. Reopen **Settings** to navigate the notebook. Click the master meter, toggle L/R lock, then change one channel. The EXE reads and writes virtual registers. Host volume stays unchanged. The bundled `SCOPE.EXE` can refresh its trace using a silent signal. Direct audio playback and recording are future work.

**Editor+ 1.00 and 1.01 beta 2** use the original text buffer, menu commands and GPI drawing. In 1.01 beta 2, open **Tools → Calc** or select a notebook page from **Options**. Press F2 to save. The example exports the virtual file to a new `edited.xml`. Choose a fresh destination on each run. The source XML stays untouched. For a new document, choose **File → Save as** and give it a virtual filename.

**In a browser**, start `.\release\PMAnywhereWeb.exe`, drop the ZIP and select the EXE if prompted. In Editor+ open a text file, edit and save it, then use **system menu → Export copy** before closing. The raw download retains the original code page. The optional demo build also offers Editor+ and Mixomat in the Start menu.

## Try PMView Pro

PMView is optional. The local launcher supports the [English PMView Pro 3.23 trial listed by Hobbes](https://hobbes.os2voice.org/sw/graphics/viewer/old/index.html). The archive describes a 31-day evaluation. Use it under the publisher's terms. PM Anywhere ships no copy, registration data or license for PMView.

After building PM Anywhere, download the original OS/2 installer once with `.\scripts\get-apps.ps1 -PMView`. The script verifies the file before saving it under the ignored `apps` directory.

- Run [PMView.cmd](../examples/PMView.cmd) on Windows. It opens the spiral sample. You can also drop an image onto the script or run `.\examples\PMView.cmd .\apps\JULIA.BMP`.
- For WebAssembly, build with `.\scripts\build-web.ps1 -Demo` and start [WebDesktop.cmd](../examples/WebDesktop.cmd). Restart the local server if it was already running. Choose **Start → PMView Pro**. The local server supplies the verified trial, its icon, tips and help book. The public site excludes all four.
- In either window, try **Color → Negative**. The OS/2 program performs the transformation. The guest menus remain English when you change the desktop language.
- For offline use, build the [private desktop](release.md#private-offline-desktop), extract the ZIP and open `index.html`. Choose **Start → PMView Pro**. Keep this package private.

Drag a rectangle in the image. PMView shows the selection dimensions in a small, modeless window. **View → Show → Selection Info** is checked by default, even before you make a selection. Uncheck it to hide the window while keeping the rectangle. Check it again to show the window for the current selection. Click outside the rectangle to clear it.

Choose **File → New → PMView Window** for a second instance. Dismiss the trial's About and Tip of the Day dialogs. Open `JULIA.BMP` there and leave the spiral in the first window. Each [independent session](runtime.md#independent-pm-sessions) has its own CPU and a private copy of the original session's documents. Later edits stay in the window that made them.

Try **File → Open** and select `JULIA.BMP` by its thumbnail. In **File → Save as**, open **Options**, cancel that dialog, enter a fresh BMP name and save. Reopen the copy from the virtual drive. Choose **File → Convert**, select PNG, give the result a new name and export it from the system menu to keep a copy. Drag in the image to select an area. Reverse direction to shrink it. Release the mouse, then hover over a corner or the middle of an edge. The pointer follows the selected handle. Try Crop and Undo. **Color → Solarize** previews the filter in the image window. Cancel restores the original pixels. **View → Show → Tool Bar** hides and restores the 13 guest-painted buttons.

Try **Help → Keys Help** and select **General keys**. Use the mouse wheel or Page Down to move through the table. **Previous** returns to the shortcut list. For context help, open **View → Preferences** and press F1. Close Help to continue in the same dialog. The [Help Manager](runtime.md#help-manager) reads the trial's original English book. Changing the system language translates its navigation controls.

All 422 imports in this build have a runtime mapping. The [API assessment](assessment.md#pmview-pro-323) separates mappings, observed calls and direct tests. See [verified workflows](verification.md#pmview-pro-323) before reporting a problem. Scanning needs an unavailable TWAIN driver. Printer drivers, advanced help features and untested codec settings remain outside the verified scope.

## Try Sysbench

Run `.\scripts\get-apps.ps1 -Sysbench` for the optional [Sysbench archive](https://hobbes.os2voice.org/sw/util/benchmark/index.html). On Windows, run [Sysbench.cmd](../examples/Sysbench.cmd). For the web desktop, rebuild with `.\scripts\build-web.ps1 -Demo` and choose **Start → Sysbench** below the bratschi.net applications.

Confirm **Machine Info** with **OK**. For a short test, choose **CPU-int → Dhrystone**, wait for **Ready** and choose **File → Expand All**. For the full suite, choose **File → Do all tests** and leave the tab in the foreground. Both Windows x64 and Edge WebAssembly finished the ten test groups. See the [complete comparison](verification.md#sysbench-095d) and [all 115 result rows](sysbench-offline.csv). Scores reflect guest execution, host scheduling and virtual devices. Leave D: free for the virtual CD.

For a quick check of simultaneous disk I/O, start a fresh session, confirm **Machine Info** and select **Disk I/O → Simultaneous I/O test**. After about ten seconds, expand the results. Look for two drive speeds and a total. The original `DISKIT.EXE` runs once per drive in overlapping time slices. Direct disk and CD tests use [read-only virtual devices](runtime.md#benchmark-devices-and-processes). Scores reflect simulated transfer limits and host scheduling. They cannot measure the host disk or optical drive. Keep the ZIP and generated demo files out of source distributions.

## Virtual Pascal playground and original IDE

[Open the standalone playground](../demo/playground/index.html) to compile PMApp and console programs. The [compiler guide](pascal.md) covers the original VPC.EXE, VP2.EXE and how to rebuild the included framework. The following commands use a native Windows build.

```powershell
.\release\PMAnywhereWeb.exe -playground
.\release\vpc.exe -ide .\web\demos\pascal\HELLO.PAS
.\release\vpc.exe -o .\release\hello.exe .\web\demos\pascal\CONSOLE.PAS
.\release\pm.exe .\release\hello.exe
```

Run `examples\WebDesktop.cmd` and choose **Start → VP IDE** or the **VP IDE** desktop shortcut. The original VP2.EXE opens in its own desktop window. Press **F2** to save and **F9** to build. After **Success**, right-click the title bar and choose **Run EXE**. The program opens in a separate window while the IDE stays open. Export saved source from the same menu before closing the IDE.

In the playground, edit the interactive seascape or Game of Life and press **Ctrl+Enter**. Choose **VP IDE** for the original editor with keyboard and mouse input. Use **F2** to save, **F9** to build, **Ctrl+F9** to run and **Alt+X** to exit. If the file has changed, VP2 presents its own save prompt. VP2 gets a stub debugging session. Breakpoints and stepping are unavailable.

## Run from PowerShell

Open a terminal in the repository folder and put options before the program name.

```powershell
# Show the demo using German controls and eComStation styling.
.\release\pm.exe -lang de -theme ecs

# Launch a raw OS/2 executable with a selected local image.
.\release\pm.exe -theme warp3 C:\OS2Apps\BITMAP.EXE C:\Pictures\sample.bmp

# Start with the host window manager and a blank viewer.
.\release\pm.exe -theme native .\apps\bitmap.zip

# Run the original console XML parser on a private copy of hello.xml.
.\release\pm.exe -member SDK/XMLCHECK.EXE .\apps\fbrowser.zip .\examples\hello.xml

# Mount examples as D: and open it in File Browser. Repeat -mount for more drives.
.\release\pm.exe -file-browser -mount "D=.\examples"

# Load File Browser without sample documents.
.\release\pm.exe -member FBROWSER.EXE .\apps\fbrowser.zip

# Compare two private copies with different base names.
.\release\pm.exe -args 'C:\' .\apps\dupefinder.zip .\one.txt .\two.txt

# Convert two PMMail messages and export a new mailbox.
.\release\pm.exe -args 'C:\*.MSG C:\INBOX' -export 'C:\INBOX=converted.mbox' .\apps\pmm2ns.zip .\one.msg .\two.msg

# Or answer the program's Source and Dest prompts over standard input.
.\release\pm.exe -stdin -export 'C:\INBOX=prompted.mbox' .\apps\pmm2ns.zip .\one.msg .\two.msg

# Inspect a program without executing any instructions.
.\release\pm.exe -inspect -member FBROWSER.EXE .\apps\fbrowser.zip
```

Each extra file is copied to the root of the virtual drive. File Browser starts on the first mounted drive or `C:\`. For other programs the first file becomes the guest argument, for example `C:\HELLO.XML`. Use `-import` to add files before the program name and `-args` to override the guest command line. Use `-headless` to stop at the first idle PM message wait, `-trace` to log API calls and `-h` to list flags.

DupeFinder and PMM2NS request read/write handles. Import their inputs into virtual C: so read-only mounts do not cause skipped files. Pass both arguments to PMM2NS or use `-stdin`. Enter `C:\*.MSG` at **Source** and `C:\INBOX` at **Dest**. With `-stdin`, imported files stay on the drive and the first filename is no longer an implicit argument. Only this option lets the console host read UTF-8 lines for a blocking keyboard prompt. The console host exports one named virtual file after exit code zero. Only the user chooses the host path and existing files are protected.

## Frame styles

| `-theme` | Controls |
| --- | --- |
| [warp4](warp.png) | Default. Blue caption with beveled close, minimize and maximize buttons |
| [warp3](warp3.png) | Purple caption and two boxed buttons. Use the icon menu or double-click the icon to close |
| [candybarz](candybarz.png) | Centered caption, gradient and horizontal stripes |
| [ecs](ecs.png) | eComStation 1.2 style with smooth, DPI-scaled metallic buttons |
| native | Host decorations, menu and themed toolbar buttons |

A system-menu style applies to the windows, dialogs and child sessions
opened by that launch. Other launches keep their own styles. On the web
desktop, the style selector in the desktop bar changes every open application.

**Returning from Host window.** On Windows, click the icon on the native
title bar. Select **PM Anywhere – OS/2 Warp 4**.
**Ctrl+Shift+T** also returns to Warp 4 from the host style. The **Window**
menu (**Fenster** in German) offers the other styles on supported hosts.

The frame presets are independent recreations. The CandyBarZ preset models a striped theme and does not load plug-ins or external theme files. eComStation shipped with [eStyler](https://www.ecsoft2.org/styler2-and-estyler-ecomstation-ex-smart-windows). Visual references include [Warp 3](https://guidebookgallery.org/screenshots/os2warp3/), [Warp 4](https://guidebookgallery.org/pics/gui/desktop/full/os2warp4.png), [File Browser](https://bratschi.net/fbrowser/fbrowser.gif), [CandyBarZ](https://www.ecsoft2.org/candybarz) and [eComStation 1.2](https://www.operating-system.org/betriebssystem/_english/screen_gallery.php?bsgfx=ibm/ecs12_livecd-scr-01.jpg).

`-lang en` is the default. `-lang de` localizes the host controls, virtual picker and recognized menu labels. Guest-generated text, including About messages, stays in its original language. Add host translations in [locale.go](../internal/desktop/locale.go).

## Screen fonts

PM Anywhere bundles **[Workplace Sans](https://www.altsan.org/creative/fonts/workplace/index.html)** Regular and Bold by Alexander Taylor. A fresh checkout and a static browser deployment use these fonts automatically. Both hosts render scalable outlines at device resolution, including at 100% scaling. The embedded screen bitmaps supply logical font metrics. This also applies when a private WarpSans strike supplies the measurements. No host font installation is required.

### Choose your own fonts

Supply font files with `-font` before launching a guest. The first family replaces the default WarpSans request for this session. Repeat the option for a matching bold or italic face or for other families that a program requests by name. The launchers read only files you select. A guest cannot open a host font path.

```powershell
.\release\pm.exe -font "$env:WINDIR\Fonts\arial.ttf" -font-info
.\release\PMAnywhere.exe -font "$env:WINDIR\Fonts\arial.ttf" -font "$env:WINDIR\Fonts\arialbd.ttf" -file-browser
.\release\PMAnywhereWeb.exe -font "$env:WINDIR\Fonts\cambria.ttc" -file-browser
```

On a static site, close the running program, drop a font onto the idle page and then open an EXE or sample. This selection stays in browser memory until you replace the font or reload the page. The loopback launcher can also send explicitly selected font files to its page. Any local process with access to its port could request them. Use the idle page's file drop to keep a custom font entirely in the browser.

Supported inputs include TrueType, OpenType outlines supported by Go's sfnt reader, TTC/OTC collections and a subset of OS/2 FOCA bitmap files (`.fnt`, variable-width CP850 cells up to 16 × 16). Allow up to 32 faces in a combined 16 MiB selection. The runtime uses CP850 and does not implement complex shaping, color glyphs or variable font axis controls. Fonts with different proportions may change the guest layout. Avoid combining `-font` and `-workplace`.

### Optional original WarpSans

If you have a licensed OS/2 or eComStation installation with the supported display resources, copy its `DSPRES.DLL` to a private folder outside this repository. Run the importer once, then restart the native application or the local web launcher.

```powershell
go run ./cmd/warpfont "C:\OS2Files\DSPRES.DLL"
.\release\pm.exe -font-info
.\release\PMAnywhere.exe -file-browser
.\release\PMAnywhereWeb.exe -file-browser
```

The importer reads four 9-point bitmap resources, regular and bold at 96 and 120 dpi. It saves CP850 glyphs and metrics to `PM Anywhere/warpsans.bin` under the user's configuration directory. On Windows this is `%APPDATA%\PM Anywhere\warpsans.bin`. It never runs the DLL. A missing or invalid cache selects the bundled fallback.

`pm.exe -font-info` shows the selected family. The local web launcher prints its selection and the browser console reports the family actually loaded. Only the loopback launcher offers the validated cache to its page. The build never copies it into `web`. Use `-workplace` on any launcher to force the bundled font for one run.

Both hosts use the same measurements for guest text, including trailing spaces and underlines. The Warp 4 title uses the bold face. The guest sees a 96 dpi display. Both hosts use antialiased Workplace Sans outlines at the selected display scale while preserving imported bitmap advances and baselines. Editable fields, toolkit menus and dialogs, and other frame styles still use host fonts. Other proportional requests can use Go Regular and monospaced requests use Go Mono. See [text measurement](runtime.md#text-measurement-and-popup-windows) for the supported character boxes.
