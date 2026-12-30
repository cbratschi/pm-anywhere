# OS/2 API and application checks for 1.3

The baseline is [1.2 release commit ae30c7d](https://github.com/cbratschi/pm-anywhere/commit/ae30c7d283e89eaf0201478a47df067f4fc0d439). The local 1.3 registry maps 104 additional entries in the expanded Toolkit survey. Use the same Toolkit files and the same program archives for both sides of a comparison.

## Reproduce the API survey

Use the [OS/2 Toolkit 4.5 headers](https://github.com/bitwiseworks/os2tk45/tree/c0ec7250eded133e9152416a7ae8906c319f7dd6/h) and [import libraries](https://github.com/bitwiseworks/os2tk45/tree/c0ec7250eded133e9152416a7ae8906c319f7dd6/lib) from the same revision. The survey used `c0ec7250eded133e9152416a7ae8906c319f7dd6`. Retain their original lowercase filenames. Set `TOOLKIT` to the directory containing `h` and `lib`.

```sh
python3 scripts/os2_coverage.py "$TOOLKIT/h"
python3 scripts/os2_coverage.py "$TOOLKIT/h" --libraries "$TOOLKIT/lib"
python3 scripts/os2_coverage.py "$TOOLKIT/h" --libraries "$TOOLKIT/lib" --csv > api-coverage.csv
```

The first pass matches flat API ordinals in [bseord.h](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/h/bseord.h) against declared names and the [runtime registry](../runtime/ordinals.go). It expands five documented truncated names and uses PMCTLS for the PMSTDDLG exports. The optional pass reads [OMF](https://komh.github.io/os2books/os2tk45/omfref.htm) import records from `os2386.lib` and `mmpm2.lib` as data. It verifies the first pass and adds only unambiguous declared names with exact spelling. Uppercase compatibility aliases cannot introduce a second copy of a flat function.

| Survey | Mapped in 1.2 | Missing in 1.2 | Mapped locally | Missing locally | Unconfirmed |
| --- | ---: | ---: | ---: | ---: | ---: |
| Header ordinals | 468 | 295 | 565 | 198 | 19 |
| Including the two import libraries | 508 | 503 | 612 | 399 | 19 |

The second row includes the first. The expanded survey has 1,030 entries across 18 modules. Of these, 1,011 match a public prototype and 19 lack a matching declaration in the checked headers. All 782 header ordinals have a matching library alias. No confirmed slot has a conflicting runtime name. A mapping establishes dispatch only. A function can still reject flags, handle only some messages or return limited data. This survey excludes the 16-bit API set, undocumented calls, other libraries and dynamically discovered names outside the inputs.

The runtime has 777 registered entry points across all modules, up from 546 in 1.2. The total includes 122 OpenGL entries outside the survey. Use the table above when comparing the same set of OS/2 declarations across versions.

## New behavior

| Area | Entry points and scope |
| --- | --- |
| Module lookup | `DosQueryModuleHandle` looks up loaded modules without loading a new DLL. [DosQueryModFromEIP](../runtime/module_address.go) returns the module, zero-based object number and byte offset for a mapped address. |
| Mutexes | [DosQueryMutexSem](../runtime/mutex.go) reports the owning process, thread and recursive request count. |
| Named pipes | [DosQueryNPipeInfo and DosSetNPHState](../runtime/pipe_state.go) expose the local pipe's packed metadata and per-endpoint mode. Duplex clients and servers use separate, bounded queues. Tests include the original LM78 PM and redirected compiler output. |
| Menu templates | [WinCreateMenu](../runtime/pm_system.go) and WinLoadMenu share template decoding, code pages and frame menu replacement. |
| Device regions | [GpiQueryRegionBox, GpiEqualRegion, GpiPtInRegion and GpiRectInRegion](../runtime/region_query.go) compare disjoint bands. [GpiQueryRegionRects](../runtime/region_enumerate.go) supports bounded count requests and four enumeration directions. |
| World clipping | [GpiPtVisible, GpiRectVisible and GpiOffsetClipRegion](../runtime/clip_visibility.go) apply point or displacement transforms. [GpiExcludeClipRectangle](../runtime/clip_rectangle.go) removes an inclusive world rectangle. A clip query includes the final visible pel. |
| Device erase | [GpiErase](../runtime/graphics_erase.go) resets clipped device regions. Retained playback respects DCTL_ERASE. Readback includes visible bitmap layers. |
| Message queues | `WinQueryCpList` and `WinSetCp` support CP850 and CP437. Caption decoding honors a dialog template's declared code page. The keyboard encodes characters for the active queue. |
| Text translation and navigation | [WinCpTranslateChar, WinCpTranslateString, WinNextChar and WinPrevChar](../runtime/pm_translate.go) handle nine single-byte pages and two extra EBCDIC destinations. Compare exact capacity and pointer boundaries in GP23 and GP24. DBCS and the remaining EBCDIC destinations are open. |
| Case conversion | [WinUpper and WinUpperChar](../runtime/upper.go) use the process default or a supplied single-byte table. DosMapCase honors COUNTRYCODE.codepage and processes bytes beyond an embedded NUL. |
| Dialog text | [WinSubstituteStrings](../runtime/pm_substitute.go) requests substitutions from the guest window procedure. Both dialog resource loading and in-memory templates expand child labels before entry sizing and WM_INITDLG. |
| Window and coordinate arrays | [WinMultWindowFromIDs](../runtime/pm_window.go) returns an inclusive array of HWNDs with a null slot for each missing child. [WinMakePoints and WinMakeRect](../runtime/pm_rect.go) check the in-place buffers for the flat 32-bit aliases. |
| Repainting | [WinValidateRegion and WinExcludeUpdateRegion](../runtime/pm_update.go) distinguish removing damage from a pending paint and excluding it from the caller's drawing clip. |
| Guest clipboard | [WinSetClipbrdViewer and WinQueryClipbrdViewer](../runtime/clipboard.go) manage one viewer per machine. Closing after a change sends WM_DRAWCLIPBOARD. Replacing transferred pointer data releases the old buffer after its last format reference. |
| Formatted messages | [DosInsertMessage](../runtime/message_insert.go) expands up to nine strings in a caller-supplied buffer, preserves missing fields and returns partial text on overflow. It does not require a message catalog. |
| Dialog items | `WinSetDlgItemShort`, `WinQueryDlgItemShort` and `WinQueryDlgItemTextLength` handle signed and unsigned 16-bit values and single-byte text lengths. The length call takes a full ULONG item ID. |
| Window data | `WinSetWindowPtr` stores a four-byte guest pointer or replaces the QWP_PFNWP procedure. |
| Rectangles | `WinSetRect`, `WinCopyRect`, `WinEqualRect`, `WinInflateRect`, `WinIntersectRect`, `WinIsRectEmpty`, `WinOffsetRect`, `WinSubtractRect` and `WinUnionRect` operate on signed guest RECTL fields. |
| Drawing | [WinOpenWindowDC](https://komh.github.io/os2books/os2tk45/pm2/1667_L2H_WinOpenWindowDCRemar.html) and [WinQueryWindowDC](https://komh.github.io/os2books/os2tk45/pm2/2382_L2H_WinQueryWindowDCRema.html) associate private spaces with a window. Destroying that window detaches them. DevCloseDC cannot close its DC. |
| Device lookup | [WinWindowFromDC](../runtime/device.go) (PMWIN.898) resolves a live window DC opened by WinOpenWindowDC. A memory DC, borrowed presentation space or destroyed association produces PMERR_INV_HDC. |
| Palette queries | [GpiQueryPaletteInfo](../runtime/palette.go) (PMGPI.597) reads a palette or the display defaults. Size-only requests, flagged RGB values, starting offsets, index pairs and short buffers are covered by [palette tests](../runtime/palette_info_test.go). |
| Window profiles | [WinStoreWindowPos](https://komh.github.io/os2books/os2tk45/pm2/3336_L2H_WinStoreWindowPosRem.html) and [WinRestoreWindowPos](https://komh.github.io/os2books/os2tk45/pm2/2647_L2H_WinRestoreWindowPosR.html) retain geometry and local presentation parameters by application and key for the lifetime of the virtual drive. There is no persistent OS2.INI or host profile access. |
| Presentation parameters | Foreground, background and button face and border colors reach the shared painting path. Standard frames can host a dialog without a separate client window. |
| Retained graphics | The [segment implementation](../runtime/segments.go) adds drawing, editing, initial and current attributes, segment tags, replay, deletion and correlation. GpiQueryDefCharBox and the default view matrix calls use logical PM units. See [retained drawing and metafiles](runtime.md#retained-drawing-and-metafiles). |
| Audio | [mciSendString](../runtime/mci_strings.go) opens a local PCM WAVE or Standard MIDI file and drives the original program's notification window. The [MCI command string reference](https://www.edm2.com/index.php/MMAPG_-_Media_Control_Interface) covers additional devices and flags outside this subset. |
| Multimedia streams | [mmioWrite and mmioQueryHeaderLength](../runtime/mmio.go) add bounded, in-place writes to caller-owned memory files and header length queries on the existing MIDI path. File-backed codecs, growing buffers and writable MIDI remain open. |
| OpenGL | [PGL visual enumeration](../runtime/opengl_visual.go), typed vertex and color arrays, float texture parameters and [automatic texture coordinates](../runtime/opengl_texgen.go) are separate from the Toolkit survey. |
| System help | [Help Manager](runtime.md#help-manager) routes the frame's help commands, including Keys and Index. An HLP or INF can also run in an independent reader with search, a keyword index and link history. |

Use the [control checklist](controls-1.3.md) for visual and behavioral comparisons. Run the unit tests and application tests separately. A working startup says little about menus, editing, unloading a DLL or repeated window creation.

## Hobbes stress cases

The counts are static import inventories. They exclude dynamically discovered callbacks. PMCalc, QPlay and PMTree ran from private files on macOS ARM64 and in offline WebAssembly sessions. The other rows are static assessments. All third-party test programs remain outside the public packages.

| Candidate | Distinct imports | Missing in 1.2 | Missing locally | Verified behavior and remaining work |
| --- | ---: | ---: | ---: | --- |
| [PMCalc](https://hobbes.os2voice.org/sw/ews/index.html) · `pmcalc.zip` | 60 | 1 | 0 | The original dialog computes with mouse and keyboard. Compare the button palette, π, exchange symbols, text and default border with the [original screenshot](https://www.ecsoft2.org/pmcalc) and eCS. Vertical proportions depend on the dialog font. |
| [QPlay](https://hobbes.os2voice.org/sw/mmedia/players/index.html) · `qplay.zip` | 22 | 2 | 0 | The original program plays a WAV without a visible window and exits after notification. MIDI also passed through the native guest test. Video and compressed codecs are outside this check. |
| [PMTree](https://hobbes.os2voice.org/sw/ews/index.html) · `pmtree.zip` | 163 | 23 | 0 | PMTREEX.DLL and PMTREE.HLP accompany the EXE. Desktop, tree navigation, both scroll axes, help and Save to Metafile work. The [PMTree test](../runtime/hobbes_test.go) also replays saved output through [GpiPlayMetaFile](../runtime/metafile_play.go). No printer is installed in the virtual desktop. |
| [PM123 1.41](https://hobbes.os2voice.org/sw/mmedia/players/pm123/index.html) · `pm123-1.41.zip` | 306 | 125 | 110 | The isolated EXE needs 96 LIBC065 and 14 XIO123 imports. All 16 peer DLLs relocate. The full set still needs 242 imports, detailed below. Startup, playback and plug-ins remain unverified. |
| [Lucide 1.3.5 GA](https://hobbes.os2voice.org/sw/util/pdf/index.html) · `lucide-1_3_5_ga.zip` | 436 | 252 | 240 | Rechecking the saved list of 252 unresolved imports leaves LIBC065 (153), STDCPP (69), SOM (10) and GCC446 (8). The archive was unavailable for a fresh scan. |
| [FM/2 3.24.0](https://hobbes.os2voice.org/sw/util/filemanager/index.html) · `fm2-3-24-0.zip` | — | — | — | The ZIP contains a WarpIN package. Obtain the installed LX files and DLLs before assessing containers, drag and drop and extended attributes. |
| [PMDraw/2 1.97](https://hobbes.os2voice.org/sw/graphics/editors/index.html) · `pmdraw_197.zip` | — | — | — | PMDRAW.EXE has an NE header. Track it separately from the 32-bit LX loader. |

The EXE alone, its imported DLLs and all DLLs beside the EXE can give different totals. The [linker](../runtime/link.go) resolves guest-to-guest references, counts each remaining host import once and also links optional peer DLLs. The [archive reader](../program/libraries.go) skips subdirectories and reserved system DLLs.

| Static input | Distinct host imports | Unresolved by module |
| --- | ---: | --- |
| PMTREE.EXE alone | 168 | PMTREEX (9) |
| PMTREE.EXE with PMTREEX.DLL | 163 | None |
| PM123.EXE with XIO123.DLL | 345 | LIBC065 (132), SO32DLL (8), TCP32DLL (4) |
| PM123.EXE with all 16 peer DLLs | 470 | LIBC065 (219), SO32DLL (17), TCP32DLL (6) |

Both EWS archives use old ZIP compression. Supply the unmodified extracted members to the scanner. Use an otherwise empty private folder for each input set and follow [the application assessment guide](assessment.md) to reproduce these scans.

```sh
python3 scripts/assess.py "$ARCHIVES" --inventory --pm release/pm --json > archives.json
python3 scripts/assess.py "$EXTRACTED" --inventory --pm release/pm --companion "PMTREE.EXE=$EXTRACTED/PMTREEX.DLL" --json > extracted.json
```

The inventory command returns a nonzero status for any unresolved import or load failure. Keep those reports. An absent LX entry, a failed load and a fully mapped program are three different outcomes.

## Software-rendered graphics

Three further original OS/2 executables reached the native event loop on Apple silicon with all static imports resolved. Both WMGL viewers drew the supplied model in offline Chrome. BillardGL rendered four successive software frames after selecting **No** at the DIVE prompt. Browser rendering took seconds per frame on this machine. These are startup and drawing checks. The separate IBM OpenGL benchmark in [performance](performance.md) uses a different executable.

| Private original | Entry | Static imports resolved | Input |
| --- | --- | ---: | --- |
| `20120731_os2.zip` | `MESHCONV/OS2/WMGL/ogf_glut.exe` | 99 of 99 | `vag_cist.ogf` then `OGFViewer.cfg` |
| Same archive | `MESHCONV/OS2/WMGL/ogf_gluta.exe` | 99 of 99 | Same model and configuration |
| `bgl_120131.zip` | `bglm_os2.exe` | 98 of 98 | Open the ZIP as a folder to include the data files. |

Use unmodified private copies of the model in `MESHCONV/SAMPLES` and the configuration in `MESHCONV`. Pass them as additional files in that order. To test a different folder layout, use the [ZIP folder option](guide.md). Keep each archive, extracted file and screenshot outside the public packages.

## Original IBM OpenGL samples

The RGBA path now handles linear and exponential fog, returns typed state values, and applies fog after texturing. Model-view, projection and texture stacks have independent transforms. [Matrix queries](../runtime/opengl_matrix_query_test.go) check the guest buffer size and all 16 components in column order. The [GL Logo check](../runtime/opengl_logo_test.go) rejects a pending GL error at startup or after pointer rotation. The software renderer also preserves exact clip-plane endpoints across architectures. In a 640 by 420 comparison of Mesh Tool, the first image and 20 orbit frames matched pixel for pixel between native and WebAssembly. Switching colors can depend on the guest clock. Compare the geometry separately in that mode.

The optional Wave Demo fixture contains unmodified `SAMPLES/TK/WAVE.EXE` and `DLL/LIBTK.DLL` from IBM OpenGL Gold as siblings at the ZIP root. Set `PMANYWHERE_TEST_WAVE` to this private ZIP. The [guest test](../runtime/opengl_wave_test.go) checks the original member digests, initial focus, a filled animated frame, a lighting change and both contour modes. The normal color rendering path reached no missing function in the test. The executable and library still refer to 14 unavailable functions on other paths, including bitmap text, attribute stacks, GLU quadrics and indexed palettes.

```sh
go test -count=1 -run '^TestOpenGL(WaveWindow|Texgen|Luminance|Visual|Triplets|PerspectivePeriod|FloatParameters|LogoWindow|Fog|ClipBoundary|LineEndpoint|ViewportBoundary)' ./runtime
```

For an offline comparison, open the private ZIP as a folder. In Wave Demo, press Space to pause, L to change lighting, then C three times to cycle the two contour modes and turn contours off. With animation paused, the last image should return to the untextured result. Compare the original environment in [GP25–GP29](os2-checks-1.3.md#graphics-and-system-interfaces). Keep sample binaries, source data and rendered captures out of release packages.

## Reproduce the application checks

Set `PMANYWHERE_TEST_PMCALC`, `PMANYWHERE_TEST_QPLAY` and `PMANYWHERE_TEST_PMTREE` to the three local executable paths. Leave PMTree's DLL and help file in its directory. For the optional split-panel reader test set `PMANYWHERE_TEST_GPI` to [GPI2.INF from Toolkit 4.5](https://github.com/bitwiseworks/os2tk45/tree/c0ec7250eded133e9152416a7ae8906c319f7dd6/book). Unset variables skip the corresponding private tests.

```sh
go test -count=1 ./internal/ipf
go test -count=1 -run 'Test(PMCalc|PMTree|QPlay|HelpViewer|Metafile)' ./runtime
```

Run the [browser checks](../scripts/test-hobbes.cjs) with Playwright and an offline private fixture directory containing pmcalc.html, pmtree.html, qplay.html, help.html, controls.html and pmcheck.html. Each launcher passes local files to the offline desktop. Set `PMANYWHERE_TEST_HLP` and `PMANYWHERE_TEST_INF` to the PMView and PM123 manuals to test additional books. The checks use an offline profile, reject HTTP requests, capture screenshots when given an output directory and verify the direct MET download.

```sh
node scripts/test-hobbes.cjs "$PRIVATE_PAGES" "$CAPTURES"
```

For the full offline pass, prepare separate pages for MDI Edit, FBCenter, FBThumb and all [26 control probes](controls-1.3.md). The [application checks](../scripts/test-hobbes.cjs) include guest Help, focus after dismissal, menu owner changes, over-limit edits, ZIP folder selection and launching a second original EXE. Optional pages `wave.html`, `gllogo.html` and `mesh.html` exercise the first keyboard event, texture generation, mouse rotation and the original requested client sizes. Prepare the last two with the archive mounted as a folder. Pass `2101.3DS` as a relative argument to Mesh Tool. On a Chromium test host without an advancing audio output clock, use `PM_TEST_AUDIO_SINK=none` to exercise Web Audio without a speaker. This completed 75 packets with 33,075 PCM frames on the test machine. The default output clock stalled there. A separate listening test is still needed.

Startup traces show Help Manager creation and association by PMTree, PMView and MDI Edit. MDI Edit requests HMHELP.HLP, which its test archive does not supply. An import alone cannot establish whether a program calls a library. The three tested Hobbes programs have no direct socket imports. PM123's XIO123, CDDAPLAY and PULSE123 libraries import SO32DLL and TCP32DLL. This inspection does not enable guest networking.

## Next comparisons

1. On eCS compare the [control samples](controls-1.3.md) and PMCalc at the same font and dialog metrics. Check PMTree's scrolling, node selection, help commands and proposed output drive with the same logical drive map.
2. In PMTree choose **Window → Save to Metafile…** and enter `C:\PMTREE.MET`. The guest uses the logical drive bitmap when suggesting the output letter. With A, B and C present it suggests G. Compare exported text baselines in a native OS/2 reader before changing the writer. LibreOffice Draw reads the file but places a second line below its box.
3. Verify additional GPI metafile orders, playback options and printer behavior on OS/2. Compare the split-panel help layout and external book links there as well.
4. Compare the seven relocated operands in PM123’s REALEQ.DLL with the [OS/2 loader results requested in LD01](os2-checks-1.3.md#pm123-equalizer-loader-comparison). Verify library prerequisites separately from startup and playback.
5. Track third-party runtime libraries separately from missing OS/2 APIs when evaluating Lucide and FM/2.
