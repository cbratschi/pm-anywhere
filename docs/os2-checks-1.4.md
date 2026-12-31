# OS/2 comparison checks for 1.4

Use an original OS/2 or eComStation guest with the same program versions,
display size, font, code page and locale. Record the operating system and
fix level. Start at the original resolution. Compare the same logical
rectangles at 150% and 200% in PM Anywhere. Record window coordinates in
client pels and note whether the window was active before the first click.

These are open comparisons. The observations below come from PM Anywhere.
Keep screenshots, private program files and results outside the public tree.
The [1.3 checklist](os2-checks-1.3.md) covers the original control matrix.

## Presentation Manager

| ID | Action on OS/2 | What to record |
| --- | --- | --- |
| FB17 | In File Browser, drag the divider to the right of the address field from the middle and near its bottom. Repeat at a screen edge. | Toolbar and outer frame bounds before and after. Check the resize cursor and the first click after releasing the divider. |
| FB18 | In FBCenter with the default horizontal bar, click the left side of the Start icon and the middle of the text separately. Repeat each point twice without moving. Repeat after activating another window. | Record down, up, capture, focus and the first visible popup. In a 1280 × 30 emulated bar the original button occupied x=3–50 and y=5–26. Only x=14–50 and y=5–22 opened the menu in the observed layout, measured from the top left. Compare the same pels before changing hit testing. |
| FB19 | Open Start, hover over Programs, Settings and Search, then return to Programs → FileBrowser. Right-click near both ends of each docked edge. | Submenu delay, hover, outside dismissal, popup bounds and session creation. Compare the available work area on OS/2 with the Mac work area above the Dock. |
| FB20 | Try Search → Files, The Internet and Text. In Find, search for `*.EX?`, `*.*` and a name without an extension in one folder and its children. | Distinguish a desktop operation from a launched executable. Check the initial folder, result order, recursion, mask preservation, Return, disabled controls and what happens on double-click. Record whether PMSEEK.EXE is installed. |
| PV01 | Open PMView 3.23 Preferences → Display, switch tabs and return. Repeat after moving the dialog. | Capture the frame ends at the three checkbox labels. Compare foreground order with an overlapping `SS_GROUPBOX` and `WC_BUTTON` on a plain test page. |
| PV02 | On the Directory page, try selecting each path before and after clearing its automatic Open or Save option. | Record the enabled state, focus, drag selection, caret, Tab and Shift+Tab. The original EXE initially disables both fields here. |
| CT01 | Run the current PM Controls entry example. Click the field and its label, select text and change focus. | Record the requested editing rectangle, outside `ES_MARGIN` frame and label baseline. Confirm the border remains intact. |
| HP02 | In PMTree Help compare Services, Options and Help from the first topic, a link, Previous and Index. | Compare selected headings, enabled and disabled rows and the first state in which Viewed pages can be selected. Native Warp 4 tests used `#210890` for all enabled highlights. |
| SB01 | Start only SysBench DIVE Fun. Capture the owner, the first frame, the moving or flipped image and the return to the main window. | Separate the guest's transformed screen image from any stationary PM text or boxes above it. Compare black regions and the restored client. No scores are needed. |
| SB02 | Open SysBench Settings. Compare all seven adjacent labels and entry fields at normal size. | Check the upper bevel and letter descenders where one dialog unit overlaps an ES_MARGIN border. Repeat with a plain control pair and explicit WS_CLIPSIBLINGS. |
| MD01 | Create four documents in MDIEditor and record each WinQueryWindowPos call on normal, maximized, minimized and restored frames. | Determine whether normal frames report SWP_RESTORE. The PM reference describes a narrower flag set, but MDIEditor tests this bit before offsetting its next child. Confirm both step and direction at 96 dpi. |
| FB21 | Open FBCenter About and compare its original text, group and URL. | Check whether any icon is drawn outside the original dialog resource. |
| WM01 | Compare Warp 3 and Warp 4 minimize, maximize, restore and close title buttons on a standard frame. | Record left-to-right order, availability, pressed image, hit rectangles and state after restore. Check the native launcher against the same reference. |

## Sessions, command line and rendering

| ID | Action on OS/2 | What to record |
| --- | --- | --- |
| IN01 | Use OS/2 PrfOpenProfile and an independent editor to read a newly exported private INI. Add text, an embedded NUL value and an empty application. Reopen it in PM INI Editor. | Compare exact key case, byte counts, name enumeration, empty profile headers, binary values and the PM_SystemFonts defaults. Use disposable copies only. |
| IN02 | Query both profile paths with zero, short and full capacities. In PM INI Editor alternate User and System, then open a private copy. | Compare returned sizes and terminators, active paths and selected values. Record PM_ControlPanel, PM_SPOOLER and PM_SPOOLER_PORT defaults on a fresh installation without changing the live profiles. |
| EA01 | Extract a PM Anywhere ZIP on HPFS or JFS using OS/2 Info-ZIP. Repack the files there, then use Import ZIP as folder. | Compare DosEnumAttribute results, flags, .TYPE, .LONGNAME, icon data and directory EAs. Confirm compressed and stored fields, including an EA with embedded zeros. |
| SH01 | Run the same 4OS2 version with and without its demo INI. Try `DIR`, `MD TEST`, `HISTORY /?` and `HELP`. Set a title, change drives and return to the original prompt. | System version, locale, date order, spacing, filename colors, command recall, title and the viewer executable and topic. Compare `CLS` with scrollback. A full-screen VIO editor should keep control of its own viewport. |
| SH02 | Compare CMD.EXE and PM Cmd in a directory with a long name, times before and after noon, hidden files, zero-byte files and a subdirectory. | Capture all 80 columns, blank lines, separators, totals, wildcard behavior and free space. Use the same locale and drive type. |
| PM01 | Run an ordinary worker and a PM owner. Repeat during a nested `DosEnterCritSec`, matching exits and termination of the worker. | Record ordering, return codes, ownership and whether another thread gets a turn after the last exit. Keep any intentionally blocked program in a disposable VM. |
| GL01 | On each supported display driver, try both 2012 BillardGL executables with identical data and settings. Enter Training → 8-Ball. Place the white ball, aim and take a shot. | Record the executable, OpenGL library, driver and client size. Compare time to the first controllable frame, font textures, table colors, mouse selection, keyboard input and motion after the shot. Keep the WarpMesa DIVE and IBM PGL timings separate. |
| GL02 | Use IBM OpenGL 1.1 to submit signed integer colors and normals, vertex arrays, immediate vectors and a display list with a modified source buffer. | Compare current attribute values, vector widths, driver errors, edge coverage, wrapping and bilinear sampling. The emulated renderer has a finite texture pool. |
