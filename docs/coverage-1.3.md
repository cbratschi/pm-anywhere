# OS/2 API and application checks for 1.3

The baseline is [1.2 draft commit ae30c7d](https://github.com/cbratschi/pm-anywhere/commit/ae30c7d283e89eaf0201478a47df067f4fc0d439). The local 1.3 work adds 20 callable entries. Use the same Toolkit files and the same program archives for both sides of a comparison.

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
| Header ordinals | 468 | 295 | 486 | 277 | 19 |
| Including the two import libraries | 508 | 503 | 528 | 483 | 19 |

The second row includes the first. The expanded survey has 1,030 entries across 18 modules. Of these, 1,011 match a public prototype and 19 lack a matching declaration in the checked headers. All 782 header ordinals have a matching library alias. No confirmed slot has a conflicting runtime name. A mapping establishes dispatch only. A function can still reject flags, handle only some messages or return limited data. This survey excludes the 16-bit API set, undocumented calls, other libraries and dynamically discovered names outside the inputs.

## New behavior

| Area | Entry points and scope |
| --- | --- |
| Module lookup | `DosQueryModuleHandle` looks up loaded modules without loading a new DLL. |
| Message queues | `WinQueryCpList` and `WinSetCp` use the installed CP850 page. A conversion table alone does not install another queue code page. |
| Dialog items | `WinSetDlgItemShort`, `WinQueryDlgItemShort` and `WinQueryDlgItemTextLength` handle signed and unsigned 16-bit values and single-byte text lengths. The length call takes a full ULONG item ID. |
| Window data | `WinSetWindowPtr` stores a four-byte guest pointer or replaces the QWP_PFNWP procedure. |
| Rectangles | `WinSetRect`, `WinCopyRect`, `WinEqualRect`, `WinInflateRect`, `WinIntersectRect`, `WinIsRectEmpty`, `WinOffsetRect`, `WinSubtractRect` and `WinUnionRect` operate on signed guest RECTL fields. |
| Drawing | [WinOpenWindowDC](https://komh.github.io/os2books/os2tk45/pm2/1667_L2H_WinOpenWindowDCRemar.html) and [WinQueryWindowDC](https://komh.github.io/os2books/os2tk45/pm2/2382_L2H_WinQueryWindowDCRema.html) associate private spaces with a window. Destroying that window detaches them. DevCloseDC cannot close its DC. |
| Window profiles | [WinStoreWindowPos](https://komh.github.io/os2books/os2tk45/pm2/3336_L2H_WinStoreWindowPosRem.html) and [WinRestoreWindowPos](https://komh.github.io/os2books/os2tk45/pm2/2647_L2H_WinRestoreWindowPosR.html) retain geometry and local presentation parameters by application and key for the lifetime of the virtual drive. There is no persistent OS2.INI or host profile access. |

Use the [control checklist](controls-1.3.md) for visual and behavioral comparisons. Run the unit tests and application tests separately. A working startup says little about menus, editing, unloading a DLL or repeated window creation.

## Hobbes stress cases

These are **static import inventories**. No downloaded Hobbes program was run or bundled. The counts exclude discovered runtime callbacks and say nothing about the license to redistribute an application. Inspect each program's own terms before using it.

| Candidate | Distinct imports | Missing in 1.2 | Missing locally | What to try next |
| --- | ---: | ---: | ---: | --- |
| [PMCalc](https://hobbes.os2voice.org/sw/ews/index.html) · `pmcalc.zip` | 60 | 1 | 0 | Start from the extracted EXE, enter a calculation with the keyboard, switch focus, copy the result and close. WinSetCp was its last static gap. |
| [QPlay](https://hobbes.os2voice.org/sw/mmedia/players/index.html) · `qplay.zip` | 22 | 2 | 1 | Implement the MDM.2 string interface. Check open, play, stop, close and error replies using a short local WAV. |
| [PMTree](https://hobbes.os2voice.org/sw/ews/index.html) · `pmtree.zip` | 163 | 23 | 15 | Include PMTREEX.DLL. All remaining entries are in PMGPI. Test segment creation, replay, hit testing, repaint and window position restoration. |
| [PM123 1.41](https://hobbes.os2voice.org/sw/mmedia/players/pm123/index.html) · `pm123-1.41.zip` | 306 | 125 | 121 | These counts cover the isolated EXE. The full archive stops at an invalid object offset. Check DLL loading before audio, playlists or skins. LIBC065 and XIO123 account for most missing imports. |
| [Lucide 1.3.5 GA](https://hobbes.os2voice.org/sw/util/pdf/index.html) · `lucide-1_3_5_ga.zip` | 436 | 252 | 246 | Resolve the GCC, LIBC065, STDCPP and SOM dependencies first. Then test a local document, page navigation, zoom and text selection. |
| [FM/2 3.24.0](https://hobbes.os2voice.org/sw/util/filemanager/index.html) · `fm2-3-24-0.zip` | — | — | — | The ZIP contains a WarpIN package. Obtain the installed LX files and DLLs before assessing containers, drag and drop and extended attributes. |
| [PMDraw/2 1.97](https://hobbes.os2voice.org/sw/graphics/editors/index.html) · `pmdraw_197.zip` | — | — | — | PMDRAW.EXE has an NE header. Track it separately from the 32-bit LX loader. |

Both EWS archives use old ZIP compression. Supply the unmodified extracted members to the scanner. Use an otherwise empty private folder for each input set and follow [the application assessment guide](assessment.md) to reproduce these scans.

```sh
python3 scripts/assess.py "$ARCHIVES" --inventory --pm release/pm --json > archives.json
python3 scripts/assess.py "$EXTRACTED" --inventory --pm release/pm --companion "PMTREE.EXE=$EXTRACTED/PMTREEX.DLL" --json > extracted.json
```

The inventory command returns a nonzero status for any unresolved import or load failure. Keep those reports. An absent LX entry, a failed load and a fully mapped program are three different outcomes.

## Suggested implementation order

1. Verify PMCalc on real OS/2 and in the emulator. Compare each result and record the first discrepancy.
2. Exercise [MCI command strings](https://www.edm2.com/index.php/MMAPG_-_Media_Control_Interface) with QPlay. Share the existing guest audio devices and distinguish synchronous errors from asynchronous completion.
3. Implement retained GPI segments as a group for PMTree. Check transformations and tags as well as visible output.
4. Reproduce PM123's loader issue with a small local fixture. Implement mutex ownership and recursion before exposing DosQueryMutexSem. DosQueryModFromEIP needs verified module, object and offset boundaries.
5. Track third-party runtime libraries separately from missing OS/2 APIs when evaluating Lucide and FM/2.
