# Verification notes

PM Anywhere runs original guest programs in a private virtual drive. The
[compatibility table](compatibility.md) defines the supported scope. These
notes separate specific checks from work still needed for a release.

## DOOM launch and playback

After [building a local demo](release.md#repository-demo), open `demo/index.html?launch=doom` in a fresh browser profile. Check for the original program icon and one launch prompt. Canceling it must leave an empty desktop without an external request. Reopen the link, choose **Download and start** and verify a single `DOOM.EXE` session. A truncated or modified download must open the manual file picker. Reload the offline demo with networking disabled. When browser storage is available, the cached ZIP must start without a second request.

In a new game, switch between **1** and **2**, fire with **Ctrl** and the left mouse button, and open and close **Options** and **About**. Check that music continues and the pistol still produces sound. Use **Mixomat** at **220H** to test **Voice** and **MIDI** separately. The [performance procedure](performance.md#measure-indexed-video) measures DIVE delivery with muted audio. Keep the optional archive and render captures outside the test fixtures.

## Virtual Pascal

The native and WebAssembly tests start the original VP2, save source, build
with F9 and launch the resulting MAIN.EXE twice with Ctrl+F9. After each
launch, F10 must open an IDE menu again. The test runs the executable and
checks its Hello World output. The debug stub only answers lifecycle calls
for an authorized launch. No breakpoint, register, memory or host debugging
interface is available. See the [Pascal demo](pascal.md) for the interactive
PMApp variant.

The [Windows keyboard check](../internal/desktop/vio_test.go) and
[offline browser check](../scripts/test-offline.cjs) modify a file, press
**Alt+X**, wait for VP2's save prompt and cancel it with Escape. After F2,
a second **Alt+X** must exit the IDE. The test sends the host key sequence
and lets VP2 decide whether to prompt.

## Public package checks

The [release checks](../scripts/release_checks.py) verify the public demo manifest and scan locally compiled binaries for profile and build paths. The package step also checks the original VP archive and both Pascal license notices. The [tests](../scripts/test_release.py) use synthetic filenames and payloads, so a clean checkout can run them without private applications. Follow the [release checklist](release.md#preparing-the-first-public-commit) for the separate history, image, and archive review.

## Presentation Manager

Use the [OS/2 comparison log for 1.3](os2-checks-1.3.md) to record native, browser and real-system results separately. It includes the remaining reference captures and the FBThumb drive-root comparison.

The [native resize test](../internal/desktop/frame_test.go) drives the right
and lower edges at seven logical pixels from the frame and its corner at
fourteen pixels on both axes, with 150% scaling. The web test exercises
the same distances and the old four-pixel grip. A side drag must leave the
other dimension unchanged. Maximized and fixed frames have no resize areas.

- [PMView Pro](#pmview-pro-323) exercises guest-owned file dialogs, image controls
  and nested windows on Windows and WebAssembly.
- Editor+ uses the guest's flash and frame flags for the insertion cursor.
  PM buttons reverse the bevel during a press. Resource dialogs can display
  the suspended client behind them. The retained owner is read-only. Full
  window management and exact toolkit menu parity remain open.
- The desktop separates the author's programs from other applications.
  English and German launcher groups were checked at 1000 and 320 pixels.
  The logo uses the PM initials and a period-style window frame.
- File Browser's navigation, selection and drawing paths have regression
  tests. Pixel-level parity for every theme, drag sequence, context menu,
  font and display scale has not been established.

### PM Controls on macOS and WebAssembly

Build [PM Controls](pascal.md#pm-controls-10) from the current source.
The [native controls test](../internal/desktop/controls_test.go) runs on the
main Tk thread with `PMANYWHERE_UI_TEST=1` and `PMANYWHERE_TEST_CONTROLS`
set to the absolute path of a freshly compiled private `CONTROLS.EXE`.
Use `go test -count=1 ./internal/desktop -run '^TestWindowTransitions$'`.
The broader suite uses the optional PMView and SysBench fixtures documented
below. Keep all generated test programs and the trial out of public packages.

At 150%, give an entry focus, choose a disabled item, toggle the check mark,
open Help, then open the Message submenu. Dismiss each dialog and click the
push button. On Aqua the popup can take over mouse delivery while keyboard
focus stays on the editor. Verify both forms of input after each close.
Repeat on the Selection Info icon with Esc and clicks in both windows. The
[offline check](../scripts/test-offline.cjs) exercises the browser variant
with `node scripts/test-offline.cjs demo --pascal`. The reference for the
menu rules, conditional cascade and selection palette is the original
English PMView Pro 3.23 help artwork.

The [native document test](../internal/desktop/documents_test.go) selects
**New window…** from the original File Browser context menu. It checks that
both windows stay mapped, enters a new address in the second window,
switches through the system menu and closes the pair in both orders.
The surviving window must keep its own address and lose the closed entry.
Changing the theme, language or Mac scale must update both windows.
The [guest test](../runtime/browser_test.go) applies a new Home location in
the second window and uses it in the first.

Keep the pointer over a tree folder, then move to the address field.
The [folder test](../runtime/browser_folder_test.go) checks pixel positions
across the wrapped edges and compares the resting image after pointer exit.
The native and offline browser tests check that the displayed pixels change.

### File Browser status, file information and fonts

- Open File Info for `C:\FBCHOOK.DLL` from its context menu. Check the write time against the entry in the original ZIP. Compare the logical and allocated sizes, then return to the file pane and repeat. Generated `C:\AUTOEXEC.BAT` should have a session date. Verify both empty diskette drives report unavailable media.
- Compare `about:pm`, `about:system` and `about:viewers` at 100% and 150%. Check lowercase `a` in words and pairs such as `aa`, `at`, `av`, `Ta` and `Wa`, including bold text. Check that adjacent file attributes remain distinct and that the status bar keeps `KB` together. Use `-font-info` to record the active family.
- Run `go test ./internal/pmfont -run 'TestWarpVector|TestPersonalCache' -count=1` with `PMANYWHERE_TEST_FONT` pointing to a private, validated cache to include all four IBM strikes. The private test skips when the variable is unset. Keep the cache and comparison images outside public artifacts.

### Pending comparison in an OS/2 VM — File Browser year fields

Use the original File Browser 1.01 and its `FBCHOOK.DLL` on virtual drive
`C:`. Open `about:filesettings(C:\FBCHOOK.DLL)` and record a screenshot of
**File Edit**. Include **Creation**, **Last Access** and **Last Write**.
Note the OS/2 release, system font, screen DPI and client size. Check the
four-digit Year field against the Second field below it, the right edge of
each group and the outer frame. Repeat after resizing the window.

In PM Anywhere, the guest requests a 40-pixel field for IDs 112, 122 and
132. With a 128-pixel tree, each field spans x = 325 through 364 and each
inner group spans x = 139 through 356 in unscaled client coordinates.
The fields extend 8 pixels past the group and 2 past the outer frame. The
same overlap is visible at 150%. The original CBXML uses four characters
for Year and two for Second. Leave the guest coordinates intact until a
comparison with the original OS/2 session establishes the expected layout.

## PMView Pro 3.23

The [runtime test](../runtime/secondary_frame_test.go) checks the pointer
immediately after release and at all eight handles of a selection. The
[Windows test](../internal/desktop/pmview_test.go) sends mouse motion through
Tk at 150% scaling. The offline test moves the pointer at 125% device scale
over the four corners, four sides, center and outside. It also checks that
hover preserves the bitmap element and its pixels.

Use the [English trial and the two sample BMPs](guide.md#try-pmview-pro).
Keep all test files in the private desktop or the guest's virtual drive.
Check that the desktop requests the installer only when you launch PMView.
The original executable owns its menus, resources, file readers and filters.

| Workflow | What to check |
| --- | --- |
| File → New → PMView Window | Follow the New cascade. Close the trial's About and Tip dialogs, open JULIA.BMP in the new instance, then close it. The first instance keeps its image and geometry. |
| File → Open | Both BMPs have different colored thumbnails. Filtering changes the displayed records. Expand Drive C and an imported subfolder. Select the nested image and open it. |
| File Open context menus | Right-click the thumbnails. Open Info with the file selector still visible. Change Thumbnail Size, start Rename and press Escape. Check the temporary editor disappears. Drag the divider and resize the dialog. Compare the tracking pattern on an OS/2 system. |
| Multiple images | Ctrl-click and Shift-click thumbnails. Double-click one image and check it opens. Repeat with Open in New Window for two images. Confirm each window shows the intended file. |
| Slideshow | Create a thumbnail and refresh. Open the slideshow. Check File, View and Help in the original frame and four buttons, a position slider and the thumbnail in the separate controller. Play, pause, close the controller and click the main window. |
| File → Save as | Open Options and cancel. Type a new BMP name, save it and reopen the copy. Compare the pixels with the source. |
| File → Copy to, Save and Move to | Try to edit the source directory. It must stay read-only while the target accepts a path. Copy SPIRAL.BMP to another folder, apply Negative and save over the original. Move that file and check the backup, the destination and the next image. |
| File → Convert | Open each enabled format's options and return to the original selection. Cancel Browse for Folder. Write a PNG on the virtual drive and decode the result. Compare all 268,800 pixels with the 640 × 420 source. |
| First selection | Start with a large window and drag in the image before opening a menu. Selection Info must appear above the image and leave keyboard focus in the document. Release the button and move the pointer. The rectangle should stay put. Clear the selection, check View → Show → Selection Info, then repeat the drag and toggle the option twice. |
| Selection | Drag a growing rectangle, reverse both directions and release. Check the old outline disappears. Close Selection Info, crop, undo and compare the restored image with the original. |
| Menu tracking | Press File, release the button and hover over Next/Previous. Move away without clicking. Repeat with View → Page, Zoom and Show. Confirm the program stays open, shortcuts clear their captions and Escape releases the menu. |
| Guest clipboard | On a fresh launch, Paste is disabled. Select part of the image and choose Edit → Copy. Hover over Paste and check that Ctrl+V is separate from As Selection. Choose As New Image and compare the dimensions and pixels with the selected region. The [runtime test](../runtime/initial_menu_test.go) checks every pixel in a 147 × 103 selection. |
| Preferences and Info | Visit multiple notebook pages. Check the filename, dimensions, byte count and preview. Reopen each dialog in the same process. |
| Help | Open Help Contents, General Help, Keys Help and Using Help. Follow General keys, page down, return with Previous and dismiss the reader. Press F1 in Preferences. Check both owner windows before and after closing Help. |
| About and System Information | Check the original logo, final line of the evaluation text, monospaced columns, virtual address limit and boot drive. |
| Solarize | Switch Darken and Brighten. Verify the image behind the dialog updates, Cancel restores the source, and OK preserves the last preview. |
| Edit Palette | Use a 256-color indexed BMP. Drag Red beyond the top of the shaft. Entry zero changes to red and the next entry keeps its original color. |
| View → Page | Open a two-page TIFF, dismiss Goto Page and advance to the second page. |

The Windows run uses real Tk widgets at 144 DPI. The offline browser run uses Edge at a device scale factor of 1.25. For Save and Convert, each host walks 38 choices per dialog, opens all 24 enabled Options dialogs in each and checks the additional FAX3 and FAX4 dialogs. Each close must restore the previous size, position and selection. The other 14 choices in each list have Options disabled.

A native menu sweep visited all six headings and hovered over their first available cascades. The Windows test retained the same owner handle and returned to the original 865 × 615 window at (105, 110). The corresponding [browser checks](../scripts/test-offline.cjs) exercise owner restoration and image editing on a desktop opened from a local file URL.

The Solarize test samples a previously light area and a dark area of the document behind the dialog. The initial Darken preview and the subsequent Brighten preview must each reach the owner. In a separate Windows stress run, all 88 previews across 44 openings matched the guest at the sampled points. The instrumented GDI path reported a positive row count for every one of 149 transfers. The [Windows bitmap test](../internal/desktop/blit_windows_test.go) also checks channel order, scaling, white background composition and reuse of the native pixel buffer.

The [second window test](../internal/desktop/sessions_test.go) checks that About and Tip of the Day leave enough room for the document. Enlarge and shrink the frame while the image stays at 100%. PMView can move its image window without repainting. A 640 × 420 image in a 1,030 × 712 client belongs at (195, 146). Allow one pixel of rounding for odd margins. The offline test drags the resize grip and compares the displayed bounds with the guest coordinates after each change.

The [selection test](../runtime/secondary_frame_test.go) keeps the marked rectangle through five size changes, checks that the original image and selection buffers are reused, then crops and undoes the edit. On Debian x64 with Xvfb, the inactive owner also received focus when its snapshot appeared. The [dialog test](../internal/desktop/pmview_test.go) checks that the active window gets the next F1 and the reconstructed Copy field regains focus after Help closes. This X11 check does not cover a physical desktop or a Wayland compositor.

Both host tests check that File Copy preserves all 806,454 bytes and rejects edits to the source path. After typing the destination, select its final character. F1 must open the Copy/Move File panel. Closing Help must leave the text, focus and selection intact. Confirm Copy and check the actual output. The guest may remember **Use same directory as original** in Convert. Clear it to enable **Browse**. The [file operation tests](../runtime/entry_field_test.go) also check the negative's 806,400 color bytes after Save, confirm that Move removes the old path and verify that the backup is intact.

The [help checks](../runtime/help_test.go) decode all 320 topics and 13 picture references in the English trial's private help book. In a separate pass on Windows and offline Edge, F1 selected the expected topic for Info, Preferences, Open, Convert, Solarize, Save as, Copy to and Move to. The seven dialogs with a Help button also reached that topic by mouse. The tests check the active dialog again before returning to the document. Using Help is the runtime's localized guide. See the [reader limits](runtime.md#help-manager).

A separate native runtime pass requested conversion to all 38 formats. Each produced a nonempty file. The original PMView reopened all 37 readable outputs. For 15 outputs, the reopened image matched every source RGB pixel. Other defaults change color depth, dimensions or compression. [PMView documents EPS as write-only](https://www.pmview.com/pdf/PMViewPro.pdf#page=82). A separate check decoded the EPS color planes and matched all 268,800 pixels. These checks use one sample and the default format settings. A TWAIN request reported a missing module. No scanner, printer or host file association was used.

A repeated startup check opened the first command immediately after loading the guest. All 40 independent sessions showed the source image and the requested dialog (13 Open, 14 Save, 13 Convert). The [worker tests](../runtime/worker_test.go) also run two consecutive short sleeps and a continuous polling loop to guard against dropping a command or starving the UI.

A separate 144 DPI stress test sampled the client device context while the
selection grew and shrank. In 1,169 samples, all 23,435 sampled points outside
the moving area kept their original colors. The selection appeared in 1,132
samples. File Browser opened the Documents cascade 25 times. The 1,890
sampled points in the bookmark banner stayed unchanged in all 1,256 samples.
These samples cover the application window before desktop composition.
They cannot detect every frame delivered by a monitor or graphics driver.

On Windows, observe the original document handle, owner links, focus changes and unmap events during a selection and while opening a nested dialog. During File Browser's bookmark cascade, the original menu canvas must stay mapped. The [native menu tests](../internal/desktop/browser_test.go) right-click the tree, cancel with Escape, then reopen and activate Rescan. A retained window and stable pixels are useful regression checks. A timing-sensitive display artifact can still depend on the compositor, driver and DPI.

Run the [API scenarios](assessment.md#pmview-pro-323) separately from the UI
checks. Build the [private offline package](release.md#private-offline-desktop)
and extract it into `release/private/Browser` before the last command.

```powershell
go test -count=1 -v ./runtime -run 'TestPMView'

$env:PMANYWHERE_UI_TEST = '1'
go test -count=1 -v ./internal/desktop -run TestWindowTransitions
Remove-Item Env:PMANYWHERE_UI_TEST

node scripts/test-offline.cjs release/private/Browser
```

The Go tests skip absent private fixtures. The offline suite also expects
the other locally installed samples. The 43-command audit and format pass
are additional exploratory checks. The permanent tests exercise representative
paths and report the assertion that failed.

## Browser pixel uploads

The [Wasm tests](../cmd/wasm/view_js_test.go) check that packed frames avoid a second Go image, that partial transparency survives conversion and that cropped frames exclude padding. The upload test changes the original frame after uploading it and reads the JavaScript array back. Run these checks in a fresh PowerShell session with Go and Node.js available. The [Node test runner](../scripts/wasm-exec.cjs) keeps large host environment blocks out of Go's Wasm startup buffer.

```powershell
$env:GOOS = 'js'
$env:GOARCH = 'wasm'

go test -count=1 -exec 'node ../../scripts/wasm-exec.cjs' ./cmd/wasm
```

## Shared installation and drive modes

Prepare the [private WarpIN inputs](text-browsers.md#install-4os2-on-a-shared-system).
To include the wizard, add `WARPIN.EXE` and `warpin-1-0-26.zip` to that directory.
The low-level tests exercise a separately supplied interpreter and its
absence. Build the fixture with `release/pm -vpc -o release/guest/warpin/CMD.EXE examples/pascal/PMCMD.PAS`.
The Workplace tests use the protected interpreter and omit this file.
[TestWarpINUI](../runtime/warpin_ui_test.go) checks the ZIP and extracted
executable hashes. It opens the license page and cancels. It then uses
the standalone program on a separate drive to install the 4OS/2 WPI.
The graphical and WIC tests check the installed
files and commands, the missing-interpreter case, backup of the boot file,
Workplace Shell registrations, a fresh boot, dynamic DLL loading and shell
redirection. The browser adapter tests check drive transfer, binary EAs,
malformed snapshots, conflicting imports and two launches of Editor+.

```sh
export PMANYWHERE_TEST_WARPIN="$PWD/release/guest/warpin"
go test -count=1 -run '^Test(WarpINUI|PresentationTransfer|WarpINInstallation|SystemDrive|InstalledLibrary|WorkspaceVolumeImage)' ./runtime ./cmd/pm
GOOS=js GOARCH=wasm go test -count=1 -exec "node $PWD/scripts/wasm-exec.cjs" \
    -run '^Test(WarpINUI|PresentationTransfer|WarpINInstallation|SystemTransfer|BrowserInstalledProgram|SystemDrive|InstalledLibrary)' ./runtime ./cmd/wasm
```

With that environment and a regenerated `demo/`, run
`PM_TEST_APPS=warpIN node scripts/test-offline.cjs demo --desktop` to check
the wizard in an offline browser. It uses the local chooser, checks the
centered guest frame, opens the license page, returns to the welcome page
and confirms the exit. Use `PM_TEST_APPS=warpINWorkplace` and
`node scripts/test-offline.cjs demo --desktop` for registration, WPI
association, the install wizard, startup from the saved program object,
and rejected writes from a stale browser tab. No installer is included
in the demo.

To exercise download discovery, start the current `pmweb` with
`-open=false -port 8787` on loopback using the built web assets. Verify
that the port belongs to your server. With the private fixtures above,
run the following against that local server only.

```sh
PM_TEST_APPS=warpIN,warpINWorkplace node scripts/test-offline.cjs \
    http://127.0.0.1:8787/ --desktop --online
```

The first test requests setup and cancels at the license stage. The second
uses the original installed files, requests the WPI from the catalog and
checks the registered shortcut, startup files and drive persistence. The
server can fetch missing archives from eCSoft/2 and Hobbes. For a complete
first installation use a fresh browser profile and follow the
[Workplace steps](text-browsers.md#download-and-install) yourself. Review
each license before proceeding. Keep private fixtures out of public builds.

After building the web assets, run `node scripts/test-web.cjs` for JFS
and `node scripts/test-web.cjs --hpfs` for the alternate geometry. The
original File Browser displays the same logical size on both. Its
40-byte startup script occupies 4 KiB on JFS or 512 bytes on HPFS.
Set `PMANYWHERE_SKIP_SYSBENCH_SCORES=1` for startup checks without
the longer performance measurements.

## SysBench 0.9.5d

**Interpreting the recorded results.** The historical comparisons below
used the earlier virtual-media model. Current development builds default
to unpaced reads. The optional [controller timings](runtime.md#benchmark-devices-and-processes)
can be selected with `-pace-media` or `?launch=sysbench&pace-media=1`.
Keep results from the two modes separate. Neither measures physical
hardware. In a fast unpaced run, each helper reached the end of its
1 GiB disk and reported a read error despite a successful exit status.
The native and browser checks reject these failures before saving a full
run. The comparison also rejects a zero transfer rate or total in the
simultaneous disk group. Zero CPU use remains valid. Guest counter overflow
is a separate risk.

The [dialog regression test](../runtime/sysbench_test.go) compares the
scrolled result tree pixel by pixel after **File → Machine data** and
**File → About** at 790 × 515, 480 × 250 and 825 × 705. The first paint must
reach both edges. The [Windows test](../internal/desktop/sysbench_test.go)
captures the actual client area at two sizes and checks the position of the
owner while the dialog is open and after closing it. The short offline
test compares screenshots of the resized result pane. The timed full run
starts separately with the default size.

The [scrollbar tests](../runtime/scrollbar_test.go) exercise signed ranges,
arrow presses and repeats, dragging beyond both endpoints and the release
of a stationary slider. They compare each overlapping ridge across consecutive
positions at several display densities and verify that the live strip and
the inactive owner use identical pixels. The original eCS geometry is the
reference. The arrows have smoother edges on purpose.

The Windows and browser checks change the theme while a dialog is active.
They verify that the owner changes immediately, including the two levels
behind PMView's bitmap options. The Windows test invokes the return command
through the actual title-bar system menu. The browser test checks that the
menu is visible during the original click and that a separate launch keeps
its own theme.

Use a local copy of the original archive and leave D: free for the virtual CD.
Confirm **Machine Info** with **OK**, choose **File → Do all tests** and
keep the browser tab in the foreground. Wait for **Ready**, then choose
**File → Expand All**. A single command runs the complete suite.

### Offline desktop compared with Windows x64

The [recorded comparison](sysbench-offline.csv) uses the original guest's
**Do all tests** command on the same Windows x64 host. Both sessions reached
**Ready** with ten completed groups. The Windows test checked for pending
guest warnings and verified a clean exit. The browser test rejected a visible
error notice, unexpected termination or a modal interruption at each poll.

The native runtime used Unicorn without the Tk presentation loop. The offline
test used a local file URL, headless Edge 159.0.4402.78, a 1440 × 960 viewport
at 100% and networking disabled. Windows took 31 min 6 s and
Edge took 41 min 39 s, excluding startup. The browser was polled
about every 1.5 seconds.

| Group | Windows x64 | Offline WebAssembly | Offline / Windows |
| --- | ---: | ---: | ---: |
| PM Graphics | 1269.226 | 199.003 | 15.68% |
| CPU integer | 101.738 | 12.441 | 12.23% |
| CPU floating point | 6.156 | 1.435 | 23.31% |
| DIVE | 88.149 | 10.278 | 11.66% |
| File I/O | 3136374.246 | 187766.924 | 5.99% |
| Memory | 128.262 | 23.076 | 17.99% |
| Simultaneous I/O | 48.633 | 37.500 | 77.11% |
| Disk 1 | 410.888 | 114.868 | 27.96% |
| Disk 2 | 507.104 | 117.463 | 23.16% |
| CD-ROM | 817.281 | 380.076 | 46.50% |

Dhrystone measured 125.500 on Windows and 14.200 in Edge, in VAX 11/780
MIPS equivalent. The [comparison script](../scripts/sysbench.cjs) pairs
105 individual measurements and 10 totals by group, test and unit. All
115 pairs are positive and finite. Both runs include all eight PM graphics
and three DIVE tests. See [rendering checks](#rendering-checks) for the
independent visual comparison.

These are single runs. Fixed test intervals and virtual media affect the
totals. Access time and CPU load favor lower values. The memory-backed
drive and the [virtual counters](runtime.md#benchmark-devices-and-processes)
do not measure the host's hardware. A zero CPU load caused infinite scores
in an older build. In that comparison, Disk 1, Disk 2 and CD-ROM reported 0.14%, 0.10% and
0.19% on Windows and 6.45%, 6.22% and 2.85% in Edge.

An early offline run stopped during the 64 KiB file test because each memory
write allocated a new JavaScript array buffer. Both transfer directions now
reuse a 64 KiB view of the CPU module's transfer area. Unicorn checks the
guest range for each chunk. The new run completed all 40 file tests.

### Earlier comparison with the served browser desktop

Both sessions ran the original SYSBENCH.EXE without extra arguments on
the same Windows x64 machine. The native session used the Go runtime
without the Tk presentation loop. The browser session used the PM Anywhere
desktop in headless Microsoft Edge 159.0.4402.78 at 1440 × 960.
The Windows run took 30 min 59 s and the Edge run took 40 min 15 s.
Both returned to **Ready** without a guest error dialog.

The [earlier comparison](sysbench.csv) pairs the guest's 105 individual results
and 10 totals by group, measurement name and unit. Edge returned 115 finite,
positive values. Windows reported zero CD CPU load and an infinite CD score.
Both rows are excluded from the ratios. The CSV preserves the original values.
The final column is the Edge score divided by the Windows score.
Higher group scores are better. For access time and CPU load in the CSV,
lower values are preferable.

| Group | Windows x64 | Edge WebAssembly | Edge / Windows |
| --- | ---: | ---: | ---: |
| PM Graphics | 1160.592 | 185.793 | 16.01% |
| CPU integer | 93.007 | 11.938 | 12.84% |
| CPU floating point | 6.161 | 1.421 | 23.06% |
| DIVE | 91.323 | 10.508 | 11.51% |
| File I/O | 3747016.045 | 167593.858 | 4.47% |
| Memory | 126.751 | 24.530 | 19.35% |
| Simultaneous I/O | 48.633 | 34.863 | 71.69% |
| Disk 1 | 170.106 | 114.125 | 67.09% |
| Disk 2 | 170.198 | 115.037 | 67.59% |
| CD-ROM | infinity | 356.877 | n/a |

Dhrystone measured 120.500 on Windows and 14.100 in Edge, in VAX 11/780
MIPS equivalent. The 40 File I/O cases cover 4, 8, 16, 32 and 64 KiB buffers.
The 27 memory cases cover copying, reading and writing. Two instances of
DISKIT.EXE run concurrently in the simultaneous I/O test.

### Rendering checks

All eight PM graphics tests and all three DIVE tests returned positive
scores. A score alone cannot show whether the application drew the right
image. The checks below use original guest drawing calls, captured pixels
and [small regression tests](../runtime/raster_test.go).

- The two BitBlt tests move colored patterns. Copying into a memory bitmap
  preserves its unmodified pixels. Copying back uses the correct origin
  even when the screen and the memory bitmap have different heights.
- A solid rectangle and a halftone fill have different pixel distributions.
  At 100% zoom the visible Edge client contained exactly 509,922 colored
  pixels alternating with 509,922 white pixels inside the one-pixel border.
  The 1280 × 800 reference frames for the same color phase matched across
  the two runtimes. Downscaling can blend adjacent dots.
- The vertical, horizontal and diagonal line frames matched pixel for pixel
  at the same color phase. The diagonal has 798 pixels after retracing.
  The previous renderer produced 1,594 by rounding the two directions
  differently.
- The text background replaces earlier glyphs, including space characters.
  Screenshots at different scroll positions are expected to differ.
- DIVE reads a copy of the guest client. Captures showed the image moving,
  compressing and flipping in Dive Fun. A separate test writes known colors
  into the first and last BGR4 pixels, then checks the displayed colors,
  orientation and dimensions after releasing the buffer.

A separate run through the Windows Tk host returned 1114.251 PM-Graphics-marks.
At 150% desktop scaling the drawing area was 1920 × 1200 device pixels.
After completion the original window geometry was restored. The Edge desktop
returned to a 640 × 457 client after showing the full 1280 × 800 guest display.
The two hosts share the same rasterizer. Their initial client sizes and
scroll positions differ, so the whole DIVE image cannot be compared byte
for byte. These checks do not establish pixel parity with an independent
OS/2 or eComStation installation.

An independent comparison used the same SYSBENCH.EXE in an isolated copy
of eComStation 2.0 Silver and the Windows runtime. Both captured all eight
PM and three DIVE tests at 1600 × 1200. A test-only display override matched
the VM resolution. After correcting the black background, the rectangle
and pattern fill matched at every pixel in frames of the same color.
All three lines matched apart from eleven cursor pixels in the VM capture.

SysBench requests an 8 × 16 pixel System VIO cell in `GpiCreateLogFont`.
The old substitute used 7 × 14. The guest advanced by 17 pixels per row
on that face and 19 on eCS. The [fixed-cell tests](../runtime/text_test.go)
now check the packed metrics, independent axis requests and the positions
of all characters in a string. The Windows runtime and three captured
offline Edge frames now match the eCS spacing of eight pixels per column
and 19 per row. We checked the repeated text by comparing pixels one row
down and one character to the left. The substituted glyphs still differ
from the eCS bitmap shapes.

The two BitBlt tests move a block of pixels continuously. A test probe
compared the original VM captures with the Windows surface after each
screen copy. It used sample points to find likely matches and compared
the full RGB data outside a 6 × 6 cursor area at the lower right. A
missing endpoint on an overpainted line had left gaps in the first row
of the source bitmap. The [raster test](../runtime/raster_test.go)
checks that the copied line now reaches the top edge.

| eCS captures matching a single copy | Before | After |
| --- | ---: | ---: |
| Screen to screen | 13 of 20 | 14 of 20 |
| Memory to screen | 0 of 17 | 13 of 17 |

Six more captures contained complete rows from several nearby copies.
Four contained nine rows in total that did not match a whole row from
any of the nearby copies. Each pixel in those rows occurred at the same
position in at least one of those copies. We count all ten as unmatched
frames. The DIVE tests used different desktop contents and capture times.
The captures show activity but cannot establish pixel parity for DIVE
or measure performance.

The first full runs preceded a further fix to incremental result-table repainting.
SysBench uses WinDrawText with DT_ERASERECT to replace rows without a new
WinBeginPaint. After four draws the runtime retained 47 labels instead of
188. The Edge graphics group and a live disk update were checked separately
after this fix. The recorded Windows and offline runs include this fix.
They predate the System VIO cell correction.

### How to interpret the numbers

The recorded runs used an in-memory drive for File I/O. Disk and CD scores
in those runs include [virtual seek, transfer and controller delays](runtime.md#benchmark-devices-and-processes).
Today, large native files can use disk-backed storage. The separate virtual
disk and CD timing model is optional. The current runtime runs `SBCPUSE.RUN`
before and after each virtual disk and CD CPU-load interval. Each guest CPU
has its own counter record. The helper reports the average utilization
across the processors. A single busy thread accounts for a smaller share
of total capacity as the guest CPU count increases. Waiting for the virtual drive counts
as idle. A lower CPU load can raise the disk marks even at similar transfer
speeds. Use the individual throughput rows to compare the virtual controllers.

The original comparisons used separate Dhrystone passes to estimate CPU
load. Three Windows runs in the served-browser comparison reported zero
CD CPU load, producing an infinite CD score. Those results belong to the
older implementation. A later diagnostic run returned to **Ready** with six
`DosExecPgm` warnings. It was excluded. The current tests check warnings
as well as the final status and reject nonfinite values.

In the earlier runs, hardware discovery could report **Unknown disk** and log unsuccessful
`CONFIG.SYS`, `OEMHLP$` and device control requests. The guest has no access
to a physical disk or the host screen. The benchmark runs overlapped with
other tests and screenshot capture. Results describe these sessions and
should not be used as a hardware ranking.

Run `go test ./runtime -run '^Test(Raster|OpaqueText)' -count=1` with the CPU backend
available to exercise the pixel checks. With the local archive present,
`go test ./runtime -run '^TestSysbenchParallelIO$' -count=1` checks that the
two disk helpers overlap and the parent collects both results. The
`TestSysbenchCounterHelper` test starts the original RUN file twice, checks
the per-CPU record sizes and average load, and rejects a renamed copy. The Node suite checks
WebAssembly Dhrystone, simultaneous disk I/O and CD CPU load. Run
`node scripts/test-web.cjs` and `node scripts/test-web.cjs --pace-media`
to verify that the browser adapter requests delays only when enabled.
The short tests can verify the end-of-disk error without reporting a
valid speed. A paced test must finish with positive disk rates.

A separate Virtual Pascal probe called `DosOpen` in eComStation 2.0 Silver
and PM Anywhere. The seven return codes agreed. An absent file in an
existing directory returns 110, which lets the helper retry with the create
flag. An absent parent returns 3. The probe also covered an invalid sharing
mode and successful creation. The output action after an invalid sharing
mode was excluded from the comparison.

### Reproduce the full offline comparison

Use a source checkout with the original SysBench ZIP, the native CPU library,
the [private offline desktop](release.md#private-offline-desktop), Node.js,
Playwright and Edge. Run each host separately on the same machine. The
following PowerShell commands refuse to overwrite existing result files.

```powershell
$env:PMANYWHERE_UNICORN = (Resolve-Path release/unicorn.dll).Path
$env:PMANYWHERE_SYSBENCH_RESULT = "$PWD/native.json"

try {
    go test -count=1 -timeout 60m -v -run '^TestSysbenchAll$' ./runtime
    if ($LASTEXITCODE) { throw "The native benchmark failed" }

    $env:PMANYWHERE_SYSBENCH_RESULT = "$PWD/edge.json"

    node scripts/test-offline.cjs release/private/Browser --sysbench-all
    if ($LASTEXITCODE) { throw "The offline benchmark failed" }
} finally {
    Remove-Item Env:PMANYWHERE_SYSBENCH_RESULT
}

node scripts/sysbench.cjs native.json edge.json comparison.csv
```

The [native test](../runtime/sysbench_all_test.go) and the
[offline workflow](../scripts/test-offline.cjs) issue the original **Do all
tests** command. Both check for guest warnings before accepting the expanded
results. The [comparison](../scripts/sysbench.cjs) requires all ten groups,
105 measurements and ten finite totals, then pairs values by label and
unit. The CD speed multiplier is another representation of the measured
rate. It varies between runs and is excluded from the unit. A zero native
baseline leaves the ratio empty. The JSON files preserve the guest's text
and record the `mediaPacing` setting. The CSV includes a `virtual_media`
column. The comparison rejects mixed modes. A pair of older files without
this field is marked `unspecified`.

For a shorter native check, run only the two simultaneous I/O helpers.
Each measurement lasts up to about ten seconds and can end early at the
device boundary. These results describe memory-backed virtual devices.

```sh
go test -v -count=1 -run '^TestSysbenchParallelIO$' ./runtime
go test -v -count=1 -run '^TestSysbenchParallelIO$' ./runtime -args -pace-media
```

For a comparison with simulated controller delays, append
`-args -pace-media` to the native `go test` command and `--pace-media` to
the offline browser command. Leave both off to run unpaced. In either
case use new result paths. Check for guest byte counter overflow before
drawing conclusions from a high transfer rate or an unexpectedly low score.

## Distribution

Windows x64 has native and browser coverage. A Debian 12 x64 VM with
Xvfb and no network ran the packaged CPU and GUI libraries without system
installations of Unicorn or Tcl/Tk. Checks covered native CPU execution,
SysBench startup and parallel I/O, PMView independent sessions, window transitions, VP editor input and
compiling and launching Afterglow. This is a virtual X11 display test.

A separate check ran the Linux ARM64 binaries under QEMU user-mode
emulation on a Debian x64 VM. The packaged ARM64 CPU bridge ran the
guest instruction test. The package started Bitmap Viewer, File Browser,
Mixomat, Editor+, SysBench and Afterglow. With a prepared private VP kit,
it compiled and ran all four Pascal examples.

The original limits stopped the first PMApp build and PMView startup
under emulation. After the [runtime changes](runtime.md#pmview-pro),
a clean launch built the units from the bundled distribution, compiled
the console example and printed `Hello World!`. Separate tests ran the
original VP2 IDE, loaded a bitmap in PMView, opened the help library,
checked context help and selected a rectangle.

File Browser exposed another startup limit. We ran the old and new
Linux ARM64 launchers alternately in the same VM, with the virtual CPU
capped at 55%. All six runs with the old three-second limit stopped while
building the first window. All six runs with the new ten-second startup
limit reached the directory listing. At full speed, both versions reached
the listing in all six trials.

A second test opened File Browser's `about:settings(general)` page after
using its address history and bookmark submenu. In the same ARM64 test
environment at 70% CPU, all three attempts with the previous three-second
input limit stopped while building the page. All three passed with the
[one-time window allowance](runtime.md#execution-path). A separate
regression checks that additional controls share the first extension and
a new event receives a fresh limit.

In the same capped guest, the first build for the VP IDE reached the
old 150-second ceiling while VPC.EXE was still writing output. The
[IDE test](../internal/vp/vp_test.go) then completed in 183 seconds with
the revised limit. That time includes editing, compilation and launching
the resulting program. An inactive batch still stops after one minute
without initial output.

These tests check compatibility under load. Linux ARM64 still needs
testing on hardware.

On Apple silicon, the native source build was tested at 150% scale with
[PM Controls](#pm-controls-on-macos-and-webassembly), File Browser and
PMView Pro. Checks included dismissing menus and dialogs and returning
input to the owner window. Starting with 1.3, native macOS verification covers
Apple silicon only; earlier Intel packages remain historical.

## Offline application checks

Build and extract the [private desktop](release.md#private-offline-desktop)
with all local fixtures. To repeat the checks, make the optional Playwright
Node package available to the test runner and run the following command
from the checkout. Pass another extracted directory as the first argument
if needed. Edge (`msedge`) is the default. Set `PM_BROWSER` to another
installed Chromium channel, `firefox` or `webkit`. The latter two use
Playwright's browser builds. Install the browsers once on the test
machine before disconnecting. Running the demo itself requires only a
browser.

```sh
node scripts/test-offline.cjs release/private/Browser
node scripts/test-offline.cjs demo --desktop --scale-150
node scripts/test-offline.cjs demo --pascal
node scripts/test-offline.cjs release/private/Browser --touch
node scripts/test-offline.cjs demo --pascal --touch
```

To exercise the other engines in PowerShell, run `npx playwright install firefox webkit`
during setup. Set `$env:PM_BROWSER = 'firefox'` or `$env:PM_BROWSER = 'webkit'`
before a command. Run `Remove-Item Env:PM_BROWSER` to restore the default.

The [runner](../scripts/test-offline.cjs) opens file URLs at 125% scale
by default in separate browser contexts. Use `--scale-150` to check the
File Browser color swatch and drag the Editor+ Find dialog back to its
original pixel at 150%. Full SysBench runs always use 100% scale.
Edge and Firefox use offline mode. WebKit
also blocks file URLs in this mode, so the runner intercepts HTTP, HTTPS
and WebSocket connections instead. It disables service workers in all
three engines. Network attempts, browser errors and failed assertions
fail the run. The checks use original guest menus and controls and read
back the virtual file or displayed content where applicable. WebKit on
Windows does not establish compatibility with Safari on a Mac.

The [touch checks](../scripts/test-touch.cjs) use browser-generated touch
input. All three engines exercise taps, the SysBench arrows, Editor+
typing, the German keyboard, and VP2 navigation in a desktop window and
in the playground. Editor+ runs in separate `de-CH` and `de-DE` contexts.
The checks compare the Control key labels, the regional keys on the letter
layout and the text written by the guest. The Chromium test also sends a
continuous finger sequence for swiping, dragging the results thumb, File
Browser selection and long press, and moving the sun before release. These
checks do not cover a physical touchscreen or the device's own soft keyboard.

At 125% scale a browser may round a one-pixel border to 0.8 CSS pixels.
The [frame](../web/style.css) reserves space independently of the painted
edge. The PMView check starts with a 650 × 507 window. All three engines
must report a 640 × 409 client with the 624 × 409 image at (8, 0).
The check also compares the displayed image bounds with the coordinates
reported by the guest after each resize.

| Program | Checked interaction |
| --- | --- |
| Bitmap Viewer | Next and Previous change and restore the bitmap. Open selects JULIA.BMP. The German menu switches back to English. |
| File Browser | Hover changes the status line. Shrinking a selection keeps all four edges. The context menu opens and closes a cascade by keyboard. The address field opens NOTES.TXT and Back restores the directory. Open General, verify the localhost replacement and choose a red background in the color picker. Check the rendered swatch and its selection border. |
| Editor+ | F10 works immediately and after dismissing the task switcher. A partial translation leaves the original menu intact. F2 saves the edit. Save As rejects path separators and accepts a new filename. Calc computes 7 + 3 in another window. |
| Mixomat | The fixed dialog disables Maximize and hides the resize grip. Refresh and General switch pages. A mixer click changes the drawn controls. |
| SysBench | Close Machine Info and About, run Dhrystone and expand the results. |
| PMView | Open a separate PMView window through File → New, load the second image and close it. Repeat Preferences, Info, Open, Save as and Convert. Resize the second window in both directions. Check F1 and nested BMP options, edit the copy destination, and verify all 268,800 converted PNG pixels. Save and reopen a BMP, switch TIFF pages and compare the displayed bitmap with the original. After Crop and Undo, close About and System Information. Verify the restored window position, stacking order, bitmap bounds and pixels. Navigate submenus, switch tasks during Solarize, verify Cancel and compare the committed preview. Check Negative and Undo. |
| VP IDE | Preserve text on maximize and restore. Edit, save, compile and launch the result in another desktop window. Close both windows, reopen the IDE with the prepared kit and verify that MAIN.PAS appears. |
| Pascal playground | Move the sun, change the sky color in the source and compile it. Advance and reset Life, switch the greeting to German and check the console example. |

A separate offline Edge run completed **Graphics → All**, **DIVE → All**,
Dhrystone and the 5 kB memory copy. The full offline comparison above
is a separate measurement. Additional checks covered opening XML from
the file pane, navigating a second File Browser window independently,
and recovering from a Pascal syntax error before exporting an EXE.
Earlier offline checks in Edge covered English and German, all four PM
frame styles, and maximizing and restoring a window at 610 × 400.
Other commands still need individual verification.
