# OS/2 API and application checks for 1.3

The baseline is [1.2 release commit ae30c7d](https://github.com/cbratschi/pm-anywhere/commit/ae30c7d283e89eaf0201478a47df067f4fc0d439). The local 1.3 work adds 42 callable entries. Use the same Toolkit files and the same program archives for both sides of a comparison.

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
| Header ordinals | 468 | 295 | 507 | 256 | 19 |
| Including the two import libraries | 508 | 503 | 550 | 461 | 19 |

The second row includes the first. The expanded survey has 1,030 entries across 18 modules. Of these, 1,011 match a public prototype and 19 lack a matching declaration in the checked headers. All 782 header ordinals have a matching library alias. No confirmed slot has a conflicting runtime name. A mapping establishes dispatch only. A function can still reject flags, handle only some messages or return limited data. This survey excludes the 16-bit API set, undocumented calls, other libraries and dynamically discovered names outside the inputs.

## New behavior

| Area | Entry points and scope |
| --- | --- |
| Module lookup | `DosQueryModuleHandle` looks up loaded modules without loading a new DLL. |
| Message queues | `WinQueryCpList` and `WinSetCp` support CP850 and CP437. Caption decoding honors a dialog template's declared code page. The keyboard encodes characters for the active queue. |
| Dialog items | `WinSetDlgItemShort`, `WinQueryDlgItemShort` and `WinQueryDlgItemTextLength` handle signed and unsigned 16-bit values and single-byte text lengths. The length call takes a full ULONG item ID. |
| Window data | `WinSetWindowPtr` stores a four-byte guest pointer or replaces the QWP_PFNWP procedure. |
| Rectangles | `WinSetRect`, `WinCopyRect`, `WinEqualRect`, `WinInflateRect`, `WinIntersectRect`, `WinIsRectEmpty`, `WinOffsetRect`, `WinSubtractRect` and `WinUnionRect` operate on signed guest RECTL fields. |
| Drawing | [WinOpenWindowDC](https://komh.github.io/os2books/os2tk45/pm2/1667_L2H_WinOpenWindowDCRemar.html) and [WinQueryWindowDC](https://komh.github.io/os2books/os2tk45/pm2/2382_L2H_WinQueryWindowDCRema.html) associate private spaces with a window. Destroying that window detaches them. DevCloseDC cannot close its DC. |
| Window profiles | [WinStoreWindowPos](https://komh.github.io/os2books/os2tk45/pm2/3336_L2H_WinStoreWindowPosRem.html) and [WinRestoreWindowPos](https://komh.github.io/os2books/os2tk45/pm2/2647_L2H_WinRestoreWindowPosR.html) retain geometry and local presentation parameters by application and key for the lifetime of the virtual drive. There is no persistent OS2.INI or host profile access. |
| Presentation parameters | Foreground, background and button face and border colors reach the shared painting path. Standard frames can host a dialog without a separate client window. |
| Retained graphics | The [segment implementation](../runtime/segments.go) adds drawing, editing, initial and current attributes, segment tags, replay, deletion and correlation. GpiQueryDefCharBox and the default view matrix calls use logical PM units. See [retained drawing and metafiles](runtime.md#retained-drawing-and-metafiles). |
| Audio | [mciSendString](../runtime/mci_strings.go) opens a local PCM WAVE or Standard MIDI file and drives the original program's notification window. The [MCI command string reference](https://www.edm2.com/index.php/MMAPG_-_Media_Control_Interface) covers additional devices and flags outside this subset. |
| System help | [Help Manager](runtime.md#help-manager) routes the frame's help commands, including Keys and Index. An HLP or INF can also run in an independent reader with search, a keyword index and link history. |

Use the [control checklist](controls-1.3.md) for visual and behavioral comparisons. Run the unit tests and application tests separately. A working startup says little about menus, editing, unloading a DLL or repeated window creation.

## Hobbes stress cases

The counts are static import inventories. They exclude dynamically discovered callbacks. PMCalc, QPlay and PMTree ran from private files on macOS ARM64 and in offline WebAssembly sessions. The other rows are static assessments. All third-party test programs remain outside the public packages.

| Candidate | Distinct imports | Missing in 1.2 | Missing locally | Verified behavior and remaining work |
| --- | ---: | ---: | ---: | --- |
| [PMCalc](https://hobbes.os2voice.org/sw/ews/index.html) · `pmcalc.zip` | 60 | 1 | 0 | The original dialog computes with mouse and keyboard. Compare the button palette, π, exchange symbols, text and default border with the [original screenshot](https://www.ecsoft2.org/pmcalc) and eCS. Vertical proportions depend on the dialog font. |
| [QPlay](https://hobbes.os2voice.org/sw/mmedia/players/index.html) · `qplay.zip` | 22 | 2 | 0 | The original program plays a WAV without a visible window and exits after notification. MIDI also passed through the native guest test. Video and compressed codecs are outside this check. |
| [PMTree](https://hobbes.os2voice.org/sw/ews/index.html) · `pmtree.zip` | 163 | 23 | 1 | PMTREEX.DLL and PMTREE.HLP accompany the EXE. Desktop, tree navigation, both scroll axes, help and Save to Metafile work. PMGPI.411 (GpiPlayMetaFile) remains unmapped. No printer is installed in the virtual desktop. |
| [PM123 1.41](https://hobbes.os2voice.org/sw/mmedia/players/pm123/index.html) · `pm123-1.41.zip` | 306 | 125 | 121 | These counts cover the isolated EXE. The full archive stops at an invalid object offset. Check DLL loading before audio, playlists or skins. LIBC065 and XIO123 account for most missing imports. |
| [Lucide 1.3.5 GA](https://hobbes.os2voice.org/sw/util/pdf/index.html) · `lucide-1_3_5_ga.zip` | 436 | 252 | 245 | Resolve the GCC, LIBC065, STDCPP and SOM dependencies first. Then test a local document, page navigation, zoom and text selection. |
| [FM/2 3.24.0](https://hobbes.os2voice.org/sw/util/filemanager/index.html) · `fm2-3-24-0.zip` | — | — | — | The ZIP contains a WarpIN package. Obtain the installed LX files and DLLs before assessing containers, drag and drop and extended attributes. |
| [PMDraw/2 1.97](https://hobbes.os2voice.org/sw/graphics/editors/index.html) · `pmdraw_197.zip` | — | — | — | PMDRAW.EXE has an NE header. Track it separately from the 32-bit LX loader. |

Both EWS archives use old ZIP compression. Supply the unmodified extracted members to the scanner. Use an otherwise empty private folder for each input set and follow [the application assessment guide](assessment.md) to reproduce these scans.

```sh
python3 scripts/assess.py "$ARCHIVES" --inventory --pm release/pm --json > archives.json
python3 scripts/assess.py "$EXTRACTED" --inventory --pm release/pm --companion "PMTREE.EXE=$EXTRACTED/PMTREEX.DLL" --json > extracted.json
```

The inventory command returns a nonzero status for any unresolved import or load failure. Keep those reports. An absent LX entry, a failed load and a fully mapped program are three different outcomes.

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

Startup traces show Help Manager creation and association by PMTree, PMView and MDI Edit. MDI Edit requests HMHELP.HLP, which its test archive does not supply. An import alone cannot establish whether a program calls a library. The three tested Hobbes programs have no direct socket imports. PM123's XIO123, CDDAPLAY and PULSE123 libraries import SO32DLL and TCP32DLL. This inspection does not enable guest networking.

## Next comparisons

1. On eCS compare the [control samples](controls-1.3.md) and PMCalc at the same font and dialog metrics. Check PMTree's scrolling, node selection, help commands and proposed output drive with the same logical drive map.
2. In PMTree choose **Window → Save to Metafile…** and enter `C:\PMTREE.MET`. The guest uses the logical drive bitmap when suggesting the output letter. With A, B and C present it suggests G. Compare exported text baselines in a native OS/2 reader before changing the writer. LibreOffice Draw reads the file but places a second line below its box.
3. Verify additional GPI metafile orders, playback options and printer behavior on OS/2. Compare the split-panel help layout and external book links there as well.
4. Reproduce PM123's loader issue with a small local fixture. Implement mutex ownership and recursion before exposing DosQueryMutexSem. DosQueryModFromEIP needs verified module, object and offset boundaries.
5. Track third-party runtime libraries separately from missing OS/2 APIs when evaluating Lucide and FM/2.
