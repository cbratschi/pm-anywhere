# Virtual Pascal for OS/2

PM Anywhere can compile and run a single UTF-8 Pascal file without an OS/2 installation. The original 32-bit OS/2 VPC.EXE and VPCOMP21.DLL compile and link the source in guest memory. The resulting LX executable can run on a fresh private drive with no compiler installed.

## Try it

**[Open the Pascal playground](https://cbratschi.github.io/pm-anywhere/playground/)** or [open the PM Anywhere desktop](https://cbratschi.github.io/pm-anywhere/). To work offline, [build a local copy](release.md#repository-demo) and open `demo/playground/index.html`.

I wrote **PMApp** to build applications for OS/2 Presentation Manager in Pascal. It shipped with Virtual Pascal. Afterglow, Game of Life, PM Controls and the windowed Hello World example use it. The console example runs without it.

In a PMApp client, use the inherited `Attr.W` and `Attr.H` for the current dimensions. Call `Redraw` to invalidate the window or `RedrawAll` to include its children. PMApp translates both methods into the matching PM request. The [worker example](../examples/pascal/PMTHREAD.PAS) leaves repainting to the window thread.

The playground starts with [COAST.EXE](../web/demos/pascal/COAST.EXE), compiled from the included source. You can move the sun while the browser prepares the compiler in a worker. You can edit immediately. Building the compiler units the first time takes tens of seconds on many computers and can take several minutes on slower browsers. The line below the program shows how many units VPC has finished, the last completed unit and elapsed time. PMApp is the largest unit, so the name may stay the same for a while. The preview stays usable if compilation fails. See the [PMApp MIT license](../internal/vp/pmapp/LICENSE) and [Virtual Pascal agreement](../web/pascal/VP-LICENCE.txt).

For the optional loopback server, build the web assets and server in a checkout.

```powershell
.\release\PMAnywhereWeb.exe -playground
```

The browser starts **Afterglow**. Click or tap to place the sun. Drag it with the left mouse button or a finger to move it continuously. Change a color in the Pascal source and choose **Run** or press **Ctrl+Enter**. The compiler output appears under the preview. A syntax error leaves the previous preview available and provides a link to the offending line. **Save PAS** saves UTF-8 source. **Save EXE** downloads the compiled OS/2 program.

| Source | What to try |
| --- | --- |
| [COAST.PAS](../web/demos/pascal/COAST.PAS) | Resize the PM frame, move the sun and edit the RGB palette. The program draws GPI strips from bottom-left PM coordinates. |
| [LIFE.PAS](../web/demos/pascal/LIFE.PAS) | Toggle cells, then click Next generation or Reset. The Pascal program maintains the board and handles hit testing. |
| [HELLO.PAS](../web/demos/pascal/HELLO.PAS) | Click the client to alternate English and German greetings. PMApp handles the paint and mouse messages. |
| [CONTROLS.PAS](../web/demos/pascal/CONTROLS.PAS) | Test PM controls, menus and standard dialogs. The status line reports the guest's response. |
| [CONSOLE.PAS](../web/demos/pascal/CONSOLE.PAS) | Edit the string and see the text emitted by the generated executable. |

## UTF-8 text in the original editor

Choose **UTF-8 · PMApp and GPI** in the playground, or run
`sh examples/run.sh utf8` on Linux or macOS. On Windows, compile
`web\demos\pascal\UTF8.PAS` with `examples\pm.cmd -vpc -o UTF8.EXE`
followed by that source path. Click the sample to switch between the text
and the bytes the program sends to GPI.

[UTF8.PAS](../web/demos/pascal/UTF8.PAS) contains only ASCII. In
`'Z'#$C3#$BC'rich'` the two numeric characters encode **ü**. VP can
edit those bytes without understanding Unicode. The guest creates an
`IBM-1208` converter, checks the round trip through UCS-2, then selects
code page 1208 for the presentation space with `GpiSetCp`. Its message
queue keeps the original code page. This example covers one-, two- and
three-byte sequences representable in UCS-2. Fonts determine which glyphs
appear. The original VP editor still uses its single-byte encoding.

## TCP/IP examples

These two development examples run from a checkout with a current native
`release/pm`. The launcher compiles the selected source
in a temporary directory. Neither example needs a new host library.

```sh
sh examples/run.sh netcheck
sh examples/run.sh pmhttp -internet
```

[NetCheck 1.0](../examples/pascal/NETCHECK.PAS) is a VIO program.
It checks address conversion, byte order, the UDP echo service entry,
descriptor lifetime and the error after a duplicate close. It sends no
packets. A successful run prints three lines ending in `OK`.

[PM HTTP 1.0](../examples/pascal/PMHTTP.PAS) is a small PMApp text browser.
Choose **Go** to load [CERN's first website](http://info.cern.ch/).
Select a row marked `>` to see its target. Double-click it or press Enter
to follow it. **Back** revisits a previous address. **Help** works while
a worker waits for the server. Leave **Proxy** empty for direct access.
To try a classic web archive, enter its public HTTP proxy as `host:port`.
The proxy receives the complete URL. Use public pages only. HTTP sends
the request and response in clear text.

The reader requests HTTP/1.0 and displays uncompressed plain text and
basic HTML, up to 32 KiB including headers and 256 rows. It shows a
redirect as a link. It does not execute scripts, load images, send cookies,
submit forms, decode chunked bodies or implement HTTPS. It keeps up to
16 addresses in memory. The address and proxy fields accept up to 208
characters each. The only network code in the host implements the
[OS/2 socket calls](runtime.md#outgoing-tcpip).

Omit `-internet` to exercise the denied request. The WebAssembly tests
also build and run the two Pascal programs offline. On real OS/2, compile
the same sources with Virtual Pascal and PMApp. The installed OS/2 stack
controls network access there.

## PM Controls 1.0

Use the [OS/2 comparison checklist](controls-1.3.md) for all fifteen
runtime classes and the companion PM Control Checks program.

Choose **PM Controls · Dialogs** in the current offline playground and press
**Run**. From a current source build on macOS or Linux, run
`sh examples/run.sh controls`. On Windows, run `examples\Controls.cmd`.
The launchers compile a private temporary LX executable from
[CONTROLS.PAS](../web/demos/pascal/CONTROLS.PAS) and remove it on exit.
Keep the source file with the launcher when testing an extracted package.

`TControlsApp` creates a `TControlsFrame` and a `TControlsView`. The view
constructs PMApp controls in tab order and calls the inherited `SetupWindow`
to create their handles. Its `Paint` method fills the update rectangle with
`SYSCLR_DIALOGBACKGROUND` to match the group captions. An ordinary
`TWindow` uses `SYSCLR_WINDOW`. `TDemoBook` adds pages, `TDemoContainer` inserts
records and `TDemoScrollBar` reports changes in `SetPositionCall`.
`TDemoMenu` builds cascades without a resource compiler. The standard file
and font dialogs use PMApp's `GetFileName` and `GetFontName`.

1. Edit **Entry field** and press Enter. Try the editable combo and the
   selection-only drop-down list. Click outside an open list to dismiss it.
2. Use Tab and Shift+Tab to navigate. Check the dotted focus rectangle on
   the push button. Press the spin arrows, drag the slider and scroll bar,
   and click **Document** in the container. Check the selection in the
   status line.
3. Change **Notebook style** and select each page. The active tab moves in
   front of its neighbors. Test the page-turn corner where present.
4. In **Menu tests**, toggle **Check mark**, try the disabled entry and
   follow **Submenu**. Click **Default action** to execute the first
   command or its framed arrow to choose a command yourself.
5. Open **Open**, **Save as**, **Font** and **Message**. Check the font
   preview, cancel a dialog with Esc and try another control. The main
   window should keep its size and position.

## Afterglow from source to a running PM window

![The original OS/2 compiler's output running in the browser beside COAST.PAS](afterglow.png)

Open [COAST.PAS](../web/demos/pascal/COAST.PAS) in the playground. Change `SkyTop` from `$251752` to `$092E54` and press **Ctrl+Enter**. Resize the preview. The water, horizon and reflection are redrawn using the current PM client rectangle.

1. The worker places the source and the locally installed units in a virtual file system. The original OS/2 VPC.EXE uses VPCOMP21.DLL to compile and link a PMApp executable.
2. A separate preview instance loads the resulting LX bytes. The guest creates its frame and client. The browser displays the GPI operations emitted by the Pascal paint method.
3. Hold the primary mouse button and drag across the client. The Pascal code requests capture on `WM_BUTTON1DOWN`, updates `SunX` on `WM_MOUSEMOVE` and releases capture on `WM_BUTTON1UP`. The runtime delivers these messages to the actual guest window.
4. `SunX` starts at 670 thousandths of the client width. `MoveSun` clamps the position to `Attr.W` and calls `RedrawAll` when the value changes. Resizing retains the relative position. To try a different starting point, set `SunX := 250` and rebuild.

Use **Save PAS** for the source and **Save EXE** for the compiled OS/2 program. Open the EXE on a separate PM Anywhere desktop or move it to an OS/2 machine. No compiler is required to run it.

### Local Afterglow launchers

On Windows, open `examples\VPAfterglow.cmd` to load the source in VP2 or `examples\Afterglow.cmd` to run the same bundled demo as the browser preview. To try a private build in a checkout, run `.\release\PMAnywhere.exe .\apps\COAST.EXE` explicitly. The IDE launcher opens the VIO editor through `PMAnywhere.exe -vpc -ide`. Use `.\examples\pm.cmd -vpc` for compiler output in your terminal.

On Linux and macOS the extracted native package includes the toolchain. Both example launchers use the bundled files, even when a previous build is present in `apps/`. To try your own build, run the last three commands from an extracted package. In a checkout, use `./release/pm` in place of `./pm`. Inside the Mac app, run `../MacOS/pm` from Resources and put output files outside the bundle.

```sh
sh examples/run.sh vp-afterglow
sh examples/run.sh afterglow

mkdir -p apps
./pm -vpc -o apps/COAST.EXE web/demos/pascal/COAST.PAS
./pm apps/COAST.EXE
```

## Original text IDE

Open the [desktop](https://cbratschi.github.io/pm-anywhere/) and choose **Start → VP IDE** or click its desktop shortcut. Opening the shortcut again restores the existing IDE window.

VP2 starts with the Afterglow sample in `C:\MAIN.PAS`. Press **F10** for menus, **F2** to save on the virtual drive and **F9** to build. After **Success**, right-click the title bar and choose **Run EXE** to launch the last linked program alongside the IDE. Use **Ctrl+Esc** to switch tasks. The installation persists, but closing the IDE or refreshing the desktop discards its virtual drive. Before closing, press **F2** and choose **Export saved MAIN.PAS…** from the title bar menu.

[Launch VP IDE on the desktop](https://cbratschi.github.io/pm-anywhere/#vp-ide) to start with the original editor. On a fresh visit, VP2 starts as soon as its editor files are ready. It waits until you choose **Make** or **Run** to build the compiler units. The desktop task button reports elapsed time and the last completed unit while the IDE shows its own compiler screen.

**Why does the editor pause?** VP2 waits for the original OS/2 compiler to return. The first build also prepares PMApp and the system units. Later builds reuse them. You can move or resize the window and use other programs during a build. The host discards typing during the compiler call so it cannot change the source or dismiss a diagnostic when the editor resumes. Press **Esc** to leave the compiler messages and return to your source.

Inside the playground, choose **VP IDE** to open the current buffer. **F2** saves MAIN.PAS into the virtual drive and copies the saved file back to the playground. Press **F9**, wait for **Success** and choose **Run EXE** to launch the program. Save changes before using **Back** or closing the tab.

The native host opens VP2 from the bundled distribution and waits for the first build to prepare any missing units. Its title bar shows elapsed time during compilation. Close the host window after saving and compiling to export the named files. The export switches are optional and accept new destinations only.

```powershell
.\examples\pm.cmd -vpc -ide -save-source .\edited.pas -o .\release\edited.exe .\web\demos\pascal\HELLO.PAS
.\examples\pm.cmd .\release\edited.exe
```

Press **Alt+X** in VP2 to exit. If you edited the current file, VP2 asks whether to save it. **Escape** cancels the exit. **F2** saves to the virtual drive. Export the source before leaving if you need the file outside the session.

VP2 supports mouse input in the 80 × 25 VIO grid, including dragging and menu clicks. Both desktop hosts fit the full grid when you resize the window. The browser draws a single background behind the text so fractional display scaling leaves no gaps between adjoining cells. F9 displays the original **Compiling...** message while the compiler runs. **Ctrl+F9** can launch the current `C:\MAIN.EXE` in a separate sandbox. The runtime acknowledges VP2’s debugging session and announces the main module so the editor stays interactive. This lifecycle stub has no access to the child’s memory or registers. Breakpoints and stepping are unavailable. On the browser desktop, you can also press **F9** and choose **Run EXE** in the system menu.

PM Anywhere 1.0 supports editing, building and running the supplied examples in VP2. Debugging, tracing, online help and multi-file projects are outside the tested subset. The other launchers VP.EXE and VPPM.EXE have additional dependencies. Opening a raw VP executable alone lacks the required units and DLLs.

## Command line

```powershell
.\examples\pm.cmd -vpc -o .\release\hello.exe .\web\demos\pascal\CONSOLE.PAS
.\examples\pm.cmd .\release\hello.exe
.\examples\pm.cmd -vpc -o .\release\coast.exe .\web\demos\pascal\COAST.PAS
.\release\PMAnywhere.exe .\release\coast.exe
```

Source files are limited to 256 KiB and characters representable in CP850. VPC sees MAIN.PAS and only the prepared PMApp, system and OS/2 interface units. Include files and neighbouring directories are never collected from the host. A source file cannot select an output path on the host.

## What ships in the repository

- I’ve included the core of my [PMApp](../internal/vp/pmapp/README.md) framework under the MIT license. You’ll find four Pascal units, the compiled resource and the source files for that resource in the repository. Go embeds the required files in the native compiler host and Wasm runtime.
- [vp21b279.zip](../web/pascal/vp21b279.zip) is the complete, unchanged [original Virtual Pascal distribution](https://outpostbbs.net/files/vp21b279.zip). Its SHA-256 is `786b4f5da3863ea4cedc614aaf94c90004dc67b7e1ae09d8c829a84199262ac9`.
- [Prepare](../internal/vp/prepare.go) checks the size and hash before reading any of the six needed solid RAR components. The [built-in reader](../internal/vp/solid.go) works only on those trusted inputs. It verifies member CRCs in memory. No external extractor, toolkit headers or adjacent PMApp repository are required.
- VPC compiles the supplied units on a private OS/2 drive. Only a small set of tools, compiled units and libraries enters the temporary runtime kit. The browser worker uses this kit for subsequent builds. The preview receives the compiled application alone.

The first build can take longer than later edits because the original VPC builds PMApp from source. The bundled Afterglow executable runs while this happens. You can submit an edit immediately. The worker finishes preparing the compiler before building the edited source. If setup fails, the output pane shows the original diagnostic and **Run** allows another attempt.

After a successful setup, the online desktop and playground can reuse the compiler files in the same browser profile. The browser checks the saved kit's checksum and the active runtime matches its build recipe against the bundled VP distribution, compiler options, required units, PMApp sources and resource. An older or incompatible kit triggers a fresh build from the original distribution. It stores only the tools, libraries and compiled units in IndexedDB, with Cache Storage as a fallback. Your edited source and the resulting application stay on the session’s virtual drive. Clearing site data removes this cache. If storage is unavailable or you opened the offline copy from disk, the current desktop still reuses the prepared tools until you close or reload it. Each launch gets a fresh OS/2 process. The original VP archive stays unchanged.

## Optional developer overrides

Run `.\examples\pm.cmd -vpc -pmapp internal\vp\pmapp -o release\example.exe web\demos\pascal\HELLO.PAS` to compile against working files. The directory can contain `src/` and `res/` or the original flat layout.

On Windows, `scripts\setup-vp.ps1 -IDE` creates an optional reusable `apps/vp21-local.zip` after the native dependencies are built. It refuses to overwrite an existing cache. Omit `-IDE` for the compiler alone. Use `-pack FILE` with vpc to select a private kit or the original archive explicitly. Native launchers skip an outdated automatic cache, leaving it untouched. Kits prepared explicitly from an extracted compiler or a PMApp override remain local development installations. To use an older kit, select its path explicitly.

To update the initial program after changing COAST.PAS, compile it to a new file with vpc, verify the resulting LX, then replace `web/demos/pascal/COAST.EXE`. Rebuild the web host and run `python -B scripts/demo.py`. The web demo never reads private kits or guest applications when generated.

## Distribution

The PM Anywhere source license does not cover Virtual Pascal. VP 2.1 is freeware. Its license permits sharing the complete unchanged distribution under its terms and distributing applications you compile. Shipping a modified distribution or embedding part of VP requires written permission. Keep the private archive, extracted units, local fonts and toolkit binaries out of Git, public web builds and releases.

## Verification

`go test ./...` and `node scripts/test-web.cjs` exercise the original archive, PMApp build and compiled examples. Build the web demos with `scripts/build-web.ps1 -Demo` before the Node checks. The optional Tk window tests exercise a real F9 key event. The tests use locally generated EXEs, including a new console program built in the IDE.
