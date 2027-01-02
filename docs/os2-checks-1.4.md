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
| CL01 | Query WC_FRAME, WC_CONTAINER, WC_BUTTON, WC_STATIC and WC_MLE by name and class atom. Subclass an instance of each and restore its previous procedure. | Compare CLASSINFO.flClassStyle, cbWindowData and the relationship between pfnWindowProc, QWP_PFNWP and the previous procedure within the same process. |
| FM01 | In FM/2 3.02, select Utilities, Open Directory Container, then accept an existing directory with a known file. Open the INI Viewer separately. | Record which frame receives focus after dismissal, when the file appears and which profile sections and keys the viewer lists. |

### File tools and nested windows

- Start FM/2 3.02 with its own program directory. Record when the object
  windows become ready during creation, open the directory chooser, then
  close the main frame. Check that the client receives the close request.
- Open the same small binary in HEXEDIT and HexEdit/2. Compare the initial
  editor dimensions and the frame after dismissing a missing-file error.
- Open the IBM INI Editor with the user profile. Switch between **User**
  and **System**, open a key, return to the applications list and close
  the window. Check the path, values, visible frame and exit behavior.

## Sessions, command line and rendering

| ID | Action on OS/2 | What to record |
| --- | --- | --- |
| IN01 | Use OS/2 PrfOpenProfile and an independent editor to read a newly exported private INI. Add text, an embedded NUL value and an empty application. Reopen it in PM INI Editor. | Compare exact key case, byte counts, name enumeration, empty profile headers, binary values and the PM_SystemFonts defaults. Use disposable copies only. |
| IN02 | Query both profile paths with zero, short and full capacities. In PM INI Editor alternate User and System, then open a private copy. | Compare returned sizes and terminators, active paths and selected values. Record PM_ControlPanel, PM_SPOOLER and PM_SPOOLER_PORT defaults on a fresh installation without changing the live profiles. |
| EA01 | Extract a PM Anywhere ZIP on HPFS or JFS using OS/2 Info-ZIP. Repack the files there, then use Import ZIP as folder. | Compare DosEnumAttribute results, flags, .TYPE, .LONGNAME, icon data and directory EAs. Confirm compressed and stored fields, including an EA with embedded zeros. |
| FS01 | Query the initial write verification switch. Set it to 1, then 2, then 0, and query it after each call. Write through a duplicate handle and check the shared file offset. | Record return codes and the switch in a second process. Check whether the invalid value changes the previous setting. |
| FS02 | Compare `DosQueryFSAttach` and `FSALLOCATE` on JFS and HPFS with small files and files crossing a block boundary. | Note sector size, sectors per unit, allocation rounding, raw free counts and the sizes shown by File Browser. |
| FS03 | Create a sparse file beyond 4 GiB on JFS. Query find records and file status with both legacy and large-file levels. | Record high and low words, allocation and the exact errors returned to older callers. |
| MM01 | Reserve high memory with `OBJ_ANY`, with and without `OBJ_TILE`, under different `VIRTUALADDRESSLIMIT` settings. | Compare the selected regions, `QSV` values, commit and decommit behavior and selector aliases. |
| NLS01 | Call `DosGetMessage` for a missing executable with a guest catalog and with `OSO001.MSG`. Try short buffers and an invalid substitution count. | Save the byte count, provider prefix, code page, line endings, fallback order and return code. |
| WI01 | In a disposable OS/2 VM, install the 4OS/2 5.00.0 WPI once with a fresh target and once with an existing 4OS2.INI and 4START.CMD. Uninstall in each case. | Compare installed files, EAs, preserved user settings, CONFIG.SYS paths, program objects, shadows and the WarpIN database before and after each step. |
| WI02 | In an offline VM, run the original kLIBC Pathrewriters 1.0.2.1 and Arca Noae Package Manager 1.1.2 installers. Stop before downloading an RPM environment. | Compare the generated CID scripts, LIBPATH changes, VROBJ.DLL initialization, first-run prompts and the first visible ANPM window. Record the installed SOM and REXX versions. |
| RX01 | Launch the VX-REXX calculator with the original VROBJ 2.1d. Try all digits, `CE`, `C`, `12.5 / 5 =`, `200 * 10 % =` and `MC 8 M+ C MR 3 M- C MR`. Close and start again. | Capture the title, all 23 controls, focus, decimal separator, results before and after `=`, memory behavior and exit. Record the SOM and REXX versions for each run. |
| RX02 | Call `RexxStart` with source, then its token image alone, then incompatible tokens with and without source. | Compare both result fields, error codes and any changes to the two RXSTRINGs. Keep Classic REXX, Object REXX and Regina results separate. |
| RX03 | In the eCS VM, start ANPM 1.1.2 offline with **IBM Classic REXX**. Record the interpreter version and the first visible window or diagnostic. | Check whether VX-REXX uses its saved tokens or retries with source. Compare the first error with the two interpreter results below. Stop before RPM setup. |
| FS04 | Fill the output buffer with a known pattern, then call `DosSearchPath` for a missing DLL in a defined path. Repeat with `SysSearchPath` from REXXUTIL. | Record the return code, the first bytes of the buffer and the script result. PM Anywhere returns error 2 and writes a leading NUL to a valid output buffer on a search miss. |
| PM02 | Give two threads their own PM queues. Post a private message to each, wait on different message ranges, then close one queue with a timer and WM_QUIT pending. | Check QWL_HMQ, thread IDs, message order, cursor samples, code pages, timer cancellation and which caller receives WM_QUIT. |
| SH01 | Run the same 4OS2 version with and without its demo INI. Try `DIR`, `MD TEST`, `HISTORY /?` and `HELP`. Set a title, change drives and return to the original prompt. | System version, locale, date order, spacing, filename colors, command recall, title and the viewer executable and topic. Compare `CLS` with scrollback. A full-screen VIO editor should keep control of its own viewport. |
| SH02 | Compare CMD.EXE and PM Cmd in a directory with a long name, times before and after noon, hidden files, zero-byte files and a subdirectory. | Capture all 80 columns, blank lines, separators, totals, wildcard behavior and free space. Use the same locale and drive type. |
| PM01 | Run an ordinary worker and a PM owner. Repeat during a nested `DosEnterCritSec`, matching exits and termination of the worker. | Record ordering, return codes, ownership and whether another thread gets a turn after the last exit. Keep any intentionally blocked program in a disposable VM. |
| GL01 | On each supported display driver, try both 2012 BillardGL executables with identical data and settings. Enter Training → 8-Ball. Place the white ball, aim and take a shot. | Record the executable, OpenGL library, driver and client size. Compare time to the first controllable frame, font textures, table colors, mouse selection, keyboard input and motion after the shot. Keep the WarpMesa DIVE and IBM PGL timings separate. |
| GL02 | Use IBM OpenGL 1.1 to submit signed integer colors and normals, vertex arrays, immediate vectors and a display list with a modified source buffer. | Compare current attribute values, vector widths, driver errors, edge coverage, wrapping and bilinear sampling. The emulated renderer has a finite texture pool. |

## WarpIN comparison

### WI01 · Graphical WarpIN and WIC

Both installers produced identical 4OS/2 and JPOS2DLL binaries in native
and WebAssembly tests. The graphical test registers the standalone
installer on a fresh drive and opens the 4OS/2 WPI. A separate test opens
the original self-extractor, reads the license page, goes back and cancels.
It does not install WarpIN itself or accept any license.

Compare the following with the original on eCS before claiming parity.

- Record the splash and main frame bounds, menu layout, arrow glyphs,
  paragraph wrapping, scroll position and navigation after Back.
- Compare the first cursored package and its emphasis notifications on
  insert. Check hit testing over the icon, label, empty area and a second
  row. Compare the four columns and three rows of `SBMP_CHECKBOXES`,
  particularly pressed and mixed states.
- Toggle both configuration options independently. Check the resulting
  guest boot file, backup, Workplace Shell objects, installer database and
  progress dialog through the last worker notification.
- Compare upgrade, existing configuration and uninstall behavior separately.
  Record file hashes and profile changes for each path.

### WI02 and RX03 · Arca Noae Package Manager

**Installation passed with two optional kLIBC settings disabled.**
On native and WebAssembly, WIC 1.0.26 generated the response files and
ran both original installers on a fresh offline drive with IBM Object
REXX from May 1999. For kLIBC Pathrewriters 1.0.2.1 we set
`REGISTERWPSCLASSES` and `CREATEWPSOBJECTS` to `NO` in its generated
response. The default path needs `WinRegisterObjectClass` (PMWP.200)
and the custom kLIBC settings class, which are still unsupported.

ANPM 1.1.2 used its default selections. Its first plan selected the
application and eight DLL packages. After a restart, the next plan
recognized all eight libraries. The installed `C:\TOOLS\ANPM\ANPM.EXE`
matched the separately extracted program byte for byte. The program,
folder and System Setup shadow resolved on the restored drive.

**The ANPM window did not open.** The process returned zero, so check the
actual window and the first interpreter diagnostic before recording success.

| OS/2 interpreter | First diagnostic from `yumie.VRM` |
| --- | --- |
| Regina 3.9.7 | Error 38 on line 2429 while parsing a variable template. |
| IBM Object REXX, May 1999 | Error 35.1 on line 9675 at a leading `*` after a closed comment. A later error in `VRERRTXT` hides the first diagnostic. |
| IBM Classic REXX | Pending the eCS VM comparison in RX03. |

The original programs and scripts stayed unchanged. No RPM repository
was contacted. Compare the installed versions, active interpreter,
token handling and first prompt on eCS before attributing the difference
to the program or the emulator.

The [ANPM download page](https://www.arcanoae.com/resources/downloadables/arca-noae-package-manager/)
lists the prerequisites. The OS/2 Toolkit import libraries identify
[the REXX entry point](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/lib/rexx.lib)
and [the SOM entry point](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/som/lib/somtk.lib).

### 4OS/2 and PMView

A read-only archive probe checked both local installers against their known
SHA-256 digests and decoded all members in memory. The sizes below are sums
of the unpacked file lengths. These are reference measurements for the VM
test, not a claim that PM Anywhere can install arbitrary WarpIN packages.

| Original archive | Package index | Stored files | bzip2 files | Unpacked bytes |
| --- | ---: | ---: | ---: | ---: |
| 4OS/2 5.00.0 WPI | 1 | 0 | 16 | 1,185,868 |
| PMView Pro 3.23 English trial EXE | 1 | 49 | 14 | 4,832,136 |
| PMView Pro 3.23 English trial EXE | 30000 | 0 | 4 | 843,496 |

In PM Anywhere, the original WIC 1.0.26 generated and ran the 4OS/2
configuration script on a fresh system in native and browser tests.
The shell and its DLL matched the package. The installed startup files
matched the samples, the original `CONFIG.SYS` survived as `CONFIG.001`
and six Workplace Shell identifiers were present after a new boot. With
`CMD.EXE` missing, WIC printed `SYS0002` and still returned zero. Compare
the same failure on OS/2 and record the exact output, installer database,
`PM_Workplace:Location` entries, shadow targets and return status.

Use the [WarpIN command-line utility](https://trac.netlabs.org/warpin/wiki/WarpIn%20Project%20Information)
to inspect the script and extract a reference tree before installing.
Compare member names, file contents, timestamps and extended attributes.
Verify which packages the original installer selects. The presence of a
member in an archive does not establish that it belongs in the target.

- For WI01, check PATH, DPATH, HELP, BOOKSHELF and LIBPATH after a restart.
  Confirm each path occurs once after reinstallation. Check that the
  original program and manual shortcuts open the intended targets.
- For PMView, record profile writes, migration results, object targets and
  which helper files remain. Compare a clean profile with an existing
  profile. Keep the trial files and all profile exports private.
- Test cancellation and an unavailable target in a disposable copy.
  Record which files and installer database entries survive. Restore the
  VM snapshot before comparing another installation.

## Text and installed programs

- Compile the ASCII [UTF-8 example](../web/demos/pascal/UTF8.PAS) with VP2.
  Record the original `UniCreateUconvObject` and `GpiSetCp` results for
  IBM-1208. Compare byte counts, glyph widths and missing-glyph behavior
  using the same font. Record the queue code page before and after painting.
- Install 4OS/2 with WarpIN. Check the windowed and full-screen program
  objects, their shadows, names, working directories and parameters after
  restarting the Workplace. Record the default handler and secondary choices
  for a WPI file when multiple objects match its file name and type.

### System files and profile services

- Record `SET TEMP`, `SET TMP`, `SET DESKTOP`, `PATH`, `DPATH` and `LIBPATH`
  on Warp and eCS. Compare `WinQueryObject` and `WinQueryObjectPath` for
  `<WP_DESKTOP>` with the corresponding `PM_Workplace:Location` value.
- Compare `DosFindFirst` attribute masks, `DosSearchPath` and module names
  for `PMWIN.DLL`, `VIEW.EXE`, `CMD.EXE` and `OSO001.MSG`. PM Anywhere
  represents API-only services without executable bytes. Use a scratch
  folder for write tests and leave the OS/2 installation unchanged.
- Open a copy of each profile in IBM INIEdit. Check stem enumeration,
  `USER`, `SYSTEM` and `BOTH` lookup order, binary values and return codes
  for missing keys. Use a new scratch INI for deletion tests.
- On an installation with the euro update, compare the byte in a 4OS/2
  redirected file with the displayed character and reported code page.

## Two installed programs on the same desktop

- Register FBCenter and File Browser on the same test system. Start each
  first in turn. Compare the switch list, caption, icon, owner PID and
  minimized window activation. Launch another copy from FBCenter, then
  close its parent before closing the new window.
- Trace `HK_SENDMSG` for frame creation, icon replacement and destruction.
  Check when the observer can still query the target window. Compare the
  event order with PM Anywhere's deferred frame notifications.
- Copy text between two editors and close the producer before pasting.
  Try an exclusive file open from one process, a conflicting open from
  another and a retry after close. Record the OS/2 return codes.
- Put one worker to sleep while its siblings exchange messages, then
  repeat with the UI thread asleep. Record which thread receives each
  callback and when normal close reaches the frame and its client.

## Open32 in a later release

Keep Win32 compatibility separate from native PM message semantics. Capture
paired traces on Windows and on OS/2 with the original Open32 libraries.
Identify the library and version used by each test. Record the thread,
owner, active frame, focus, capture, message order and nested callbacks.

- Change focus between two children and activate a second frame, both in
  the same queue and across queues. Trace `WM_ACTIVATE`, `WM_KILLFOCUS`
  and `WM_SETFOCUS`, including callbacks that redirect focus.
- Dismiss a menu with Escape, a click outside and a command that opens a
  modal dialog. Check capture release and the next click.
- Open and close a modal dialog while its owner is inactive. Check stacking,
  owner reactivation and keyboard focus. Repeat with a nested dialog.
- Start a drag, cross a window boundary and complete or cancel the drop.
  Verify capture, the target and continued keyboard and mouse delivery.

Compare native and browser event traces with the same guest scenarios
before enabling the compatibility layer.
