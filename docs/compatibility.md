# Application compatibility

I started with [my own OS/2 programs](https://bratschi.net/) because I know their behavior well. This table also covers PMView, SysBench and Virtual Pascal. If an old favorite is missing, you can [assess its executable](assessment.md) and [contribute support](../CONTRIBUTING.md#bringing-your-own-program-to-pm-anywhere).

**Start with the [prepared desktop](https://cbratschi.github.io/pm-anywhere/).** Bitmap Viewer, File Browser, Editor+ and Mixomat run directly from [my original archives](../apps/README.md). Virtual Pascal is included too. The desktop offers DOOM, PMView Pro and SysBench separately. PM Anywhere implements a subset of the OS/2 APIs, so other programs may need additional work.

The initial startup checks ran on Windows x64. Individual entries identify additional hosts and tested workflows. A startup test ends when an executable exits, faults or waits for a PM message. A visible title or a zero exit code alone says little about the rest of the program.

| Executable | Verified behavior or first observed limitation |
| --- | --- |
| BITMAP.EXE 1.20 | Opens files from the virtual drive. New, Open, Stretch, Next, Previous, About and Quit run guest code. Tested in Windows and WebAssembly. |
| FBROWSER.EXE 1.01 | Windows and WebAssembly show the expandable drive tree, directory listing, file and folder icons, text, XML and built-in help. Tests cover navigation, mounting, rectangle selection, Shift-click, tree and toolbar resizing, clipped tree tips, hover redraw, folder animation, File Info, ZIP timestamps, conditional right-click menus, bookmark cascades, the Replace List and Colors pages and opening and closing a second frame. Both hosts give each standard frame its own window. The native system menu can also switch between them. |
| SDK/XMLCHECK.EXE | Parses the supplied hello.xml and produces console output. |
| FBTHUMB.EXE | Reaches the File Browser Thumb Nail message loop. Custom controls need work. |
| FBCENTER.EXE | The original FBCHOOK.DLL and Start menu run. Programs → FileBrowser starts the companion from the same package. Search → Files opens Find Objects. The Internet search passes a URL to File Browser. Search → Text still needs PMSEEK.EXE. See [session limits](runtime.md#independent-pm-sessions). |
| SDK/FBCenter/ADDICON.EXE | Exits with code zero when the caller supplies FBCHOOK.DLL from the root of the File Browser ZIP. An icon appearing in another process is unverified. |
| EDITOR.EXE | Editor+ 1.00 and 1.01 beta 2 open, edit and save documents on Windows and WebAssembly. Native tests include mouse placement, umlauts, Save As, an F2 save and a byte comparison of the backup. Tests also cover the calculator and the six-page Options notebook in 1.01 beta 2. Some shortcuts, clipboard operations, printing and other dialogs remain incomplete. |
| MDIEDIT.EXE | Creates a frame with four menus and reaches the message loop. Editing is unverified. |
| DUPEFINDER.EXE | Detects identical files imported to C: on Windows. Read-only mounts can produce false negatives because the program opens inputs for writing. |
| PIINFO.EXE | Prints startup or usage text and returns zero without arguments. |
| MCITEST.EXE | Returns zero without arguments. Multimedia functionality is unverified. |
| PMM2NS.EXE | Converts two messages to a mailbox on virtual C: with arguments or the original Source and Dest prompts. The console host accepts `-stdin`. See [command examples](guide.md#run-from-powershell). |
| MIXOMAT.EXE 2.00 | The original 72-control main dialog opens on Windows and WebAssembly. Confirm the first-run Settings notebook with port 220H to continue. The guest creates 18 pages. Navigation and reopening are tested. Tested the master levels, L/R lock, gain and exit. The native /CHECK switch identifies a virtual SB16 at 220h. |
| SCOPE.EXE | Sleeps between repaints and resumes after resize. The virtual SB16 returns digital silence. There is no host audio capture. |
| DOOM for OS/2 Warp 1.9b beta | [Start the shareware version](https://cbratschi.github.io/pm-anywhere/?launch=doom). Tested the original program on macOS and in the browser. New Game, Options, About, indexed DIVE video, keyboard and mouse input, digital effects and synthesized MIDI worked in these sessions. Multiplayer and a full playthrough remain untested. [Controls and native setup](guide.md#try-doom-for-os2). |
| LM78.EXE, LM78PM.EXE | The console utility reports no sensor at 290h. LM78PM reaches its message loop. Neither application has a real sensor or a driver service. |
| Virtual Pascal 2.1.279 VPC.EXE | Compiles and links console and PMApp examples using the original OS/2 DLL and an explicit local unit set. See [Pascal](pascal.md). |
| PMView Pro 3.23 English trial | Windows and Edge WebAssembly tests cover two independent PMView windows, opening and saving a BMP, the folder tree, thumbnail rendering, nested file options, Preferences, Info, About, System Information, resizing, full screen and Escape, Negative, Solarize and editing a 256-color palette. Selection, Copy, Paste as New Image, Crop, Undo and PNG conversion have pixel checks. Hovering over Next/Previous, Paste, Page and Zoom keeps captions and shortcuts separate. Both hosts open and dismiss nested format options. Additional tests cover multiple selection, rename, opening images in independent sessions and the guest slideshow controller. The four Help commands and eight dialog contexts open in the [Help Manager](runtime.md#help-manager). TWAIN, printer output and the fidelity of every codec remain unverified or unavailable. See [PMView checks](verification.md#pmview-pro-323). |
| SysBench 0.9.5d | Configuration notebook, result tree, About and **File → Do all tests** in Windows x64 and Edge WebAssembly. All eight PM graphics tests and all three DIVE tests returned positive scores. DIVE reads the guest display. The two raw disks and the CD use virtual timing. The archive's original CPU helper reads virtual counters. Zero CPU load can make the original CD score undefined. See [verification notes](verification.md#sysbench-095d). |
| Virtual Pascal 2.1.279 VP2.EXE | Native and browser 80 × 25 VIO editor, mouse, keyboard, F2 save, F9 compile and detached Ctrl+F9 launch. The debugger session is stubbed. Inspecting or stepping through the child is unsupported. VP.EXE, VPPM.EXE and the older commercial 2.0 RC2 are unverified for full use. |
| BillardGL 1.7 (2012) | The original IBM OpenGL beta and IBM GLUT reach Training → 8-Ball on Apple silicon and Wasm. The input test checks ball movement after the first shot. The WarpMesa executable reaches the table with DIVE but is slow on this Mac. Both programs and the IBM library are private test inputs. See [timings and checks](performance.md#billardgl-and-x87-arithmetic). |

## Bug report scope

Use the [1.4 comparison checklist](os2-checks-1.4.md) to record original
OS/2 behavior for window input, controls, the shells and rendering.

The compatible programs for bug reports are Bitmap Viewer, File Browser,
Editor+, Mixomat, XMLCHECK, DupeFinder, PMM2NS, Virtual Pascal (VPC and
VP2), the English PMView Pro trial and SysBench. Only the versions and
features verified in the table above are in scope. Other rows track
exploratory work. Please [contribute support](../CONTRIBUTING.md) for
other programs and missing APIs directly through pull requests.

## File Browser support

The original EXE creates the windows, reads directory records, selects its own pointer resources and maintains `FBROWSER.HST` on a private `C:` drive. PM Anywhere renders a subset of PMApp controls and GPI output. The [system menu](guide.md#try-file-browser-101) contains the host file picker and drive manager. Native and browser mounts are read-only copies. Each host also supports importing individual files into `C:\`.

The Address label opens the guest's bookmark menu. The Settings submenu uses the guest's hover timer. The General page supports text fields, checkboxes, push buttons and list selection. Other settings pages and custom controls are partially implemented. Right-click menus use the executable's menu resources and changes made through PM messages. A visible item may still call an unsupported feature.

The [worker scheduler](runtime.md#multiple-processors-in-one-os2-process) uses multiple processors automatically on supported native and browser hosts. Native `-cpus 1` selects serial execution. PM callbacks run on the owner thread. Sleeping drawing threads can resume on a host timer. General preemptive scheduling is unavailable.

File Browser has no general Workplace Shell desktop or network browser. The [installed-system mode](runtime.md#shared-system-drive) supports a subset of object registration and guest DLL discovery. The file pane receives ordinary mouse and keyboard events for every file. WinStartApp cannot launch external software. The guest can still show a file with its own viewer, subject to the same runtime and memory limits as any other program. [Extended attributes](runtime.md#virtual-file-metadata) persist in saved workspaces and OS/2 ZIP exports. Virtual files track creation, access and write times. Raw file exports copy the contents only. Drag autoscroll and full GPI clipping remain incomplete. File Browser draws the address label, underline, dropdown frame and history window. The host supplies the editable text field. WarpSans requests use an [explicit font selection](guide.md#screen-fonts), local outlines reconstructed from the optional IBM screen fonts or the bundled Workplace Sans fallback. The Warp 4 frame uses bold text. Other proportional faces such as Helvetica use Go Regular, and monospaced requests use Go Mono. Advanced font attributes, editable controls, menus and button effects can differ from OS/2. The application chooses its drive buttons independently of the tree.

The WebAssembly CPU previously trapped during startup after DosReleaseMutExSem. The build now limits x86 translation block length in the pinned CPU module. See [runtime details](runtime.md#webassembly-cpu). The application archive and executable are unchanged.

## Reproduce the checks

```powershell
.\scripts\get-apps.ps1 -More
.\examples\pm.cmd -headless -file-browser -mount "D=.\examples"
.\examples\pm.cmd -member SDK/XMLCHECK.EXE .\apps\fbrowser.zip .\examples\hello.xml
go test -count=1 ./runtime -run 'TestGallery|TestFileBrowser|TestMount|TestEditor|TestMixer|TestSoundBlaster|TestMail'
.\scripts\build-web.ps1 -Demo
node .\scripts\test-web.cjs
```

Use `-trace` before the program path for the OS/2 call sequence. Keep traces private if guest names or commands are sensitive. The optional `-More` switch verifies all eleven original ZIPs and restores missing files. The complete VP distribution ships unchanged. Extracted toolkits stay private.
