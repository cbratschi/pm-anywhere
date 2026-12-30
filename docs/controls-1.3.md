# Compare the PM controls on OS/2 and PM Anywhere

Use the same LX executables on both systems. Start with the OS/2 screen at its usual resolution and PM Anywhere at 100% with the matching theme. Record the font, code page, screen size, scale and OS version. Take a second set of PM Anywhere screenshots at 150% to isolate rounding and clipping. Do not resize or crop the reference captures before comparing them.

Use the [OS/2 comparison log](os2-checks-1.3.md) for detailed focus, input, font, toolbar and application cases. Retain the first difference even when later clicks appear to correct it.

## Build the 26 programs

On macOS or Linux, run `sh examples/run.sh --help` to see the examples grouped by purpose. In a source checkout with the native tools built, `sh examples/run.sh pmlist` compiles and starts the list test. Use any other probe's lowercase name to run it. A private launcher can instead select a matching set of precompiled EXEs for native, browser and eCS comparisons.

To keep the executables for eCS, build them in a fresh directory. Leave the reference files unchanged.

```sh
mkdir -p release/controls-test
./release/vpc -o release/controls-test/CONTROLS.EXE web/demos/pascal/CONTROLS.PAS
./release/vpc -o release/controls-test/PMCHECK.EXE examples/pascal/PMCHECK.PAS
./release/vpc -o release/controls-test/PMTRACE.EXE examples/pascal/PMTRACE.PAS
./release/vpc -o release/controls-test/PMENTRY.EXE examples/pascal/PMENTRY.PAS
./release/vpc -o release/controls-test/PMPANE.EXE examples/pascal/PMPANE.PAS
./release/vpc -o release/controls-test/PMPS.EXE examples/pascal/PMPS.PAS
./release/vpc -o release/controls-test/PMORDER.EXE examples/pascal/PMORDER.PAS
./release/vpc -o release/controls-test/PMKEYS.EXE examples/pascal/PMKEYS.PAS
./release/vpc -o release/controls-test/PMSTACK.EXE examples/pascal/PMSTACK.PAS
./release/vpc -o release/controls-test/PMCLIP.EXE examples/pascal/PMCLIP.PAS
./release/vpc -o release/controls-test/PMLIST.EXE examples/pascal/PMLIST.PAS
./release/vpc -o release/controls-test/PMBOOK.EXE examples/pascal/PMBOOK.PAS
./release/vpc -o release/controls-test/PMSTRIP.EXE examples/pascal/PMSTRIP.PAS
./release/vpc -o release/controls-test/PMPAGE.EXE examples/pascal/PMPAGE.PAS
./release/vpc -o release/controls-test/PMBAND.EXE examples/pascal/PMBAND.PAS
./release/vpc -o release/controls-test/PMDESK.EXE examples/pascal/PMDESK.PAS
./release/vpc -o release/controls-test/PMBOUND.EXE examples/pascal/PMBOUND.PAS
./release/vpc -o release/controls-test/PMDLG.EXE examples/pascal/PMDLG.PAS
./release/vpc -o release/controls-test/PMLIMIT.EXE examples/pascal/PMLIMIT.PAS
./release/vpc -o release/controls-test/PMSBMP.EXE examples/pascal/PMSBMP.PAS
./release/vpc -o release/controls-test/PMERASE.EXE examples/pascal/PMERASE.PAS
./release/vpc -o release/controls-test/PMRGN.EXE examples/pascal/PMRGN.PAS
./release/vpc -o release/controls-test/PMPIPE.EXE examples/pascal/PMPIPE.PAS
./release/vpc -o release/controls-test/PMTEXT.EXE examples/pascal/PMTEXT.PAS
./release/vpc -o release/controls-test/PMSIZE.EXE examples/pascal/PMSIZE.PAS
./release/vpc -o release/controls-test/PMTHREAD.EXE examples/pascal/PMTHREAD.PAS
./release/pm release/controls-test/CONTROLS.EXE
./release/pm release/controls-test/PMCHECK.EXE
./release/pm release/controls-test/PMTRACE.EXE
./release/pm release/controls-test/PMENTRY.EXE
./release/pm release/controls-test/PMPANE.EXE
./release/pm release/controls-test/PMPS.EXE
./release/pm release/controls-test/PMORDER.EXE
./release/pm release/controls-test/PMKEYS.EXE
./release/pm release/controls-test/PMSTACK.EXE
./release/pm release/controls-test/PMCLIP.EXE
./release/pm release/controls-test/PMLIST.EXE
./release/pm release/controls-test/PMBOOK.EXE
./release/pm release/controls-test/PMSTRIP.EXE
./release/pm release/controls-test/PMPAGE.EXE
./release/pm release/controls-test/PMBAND.EXE
./release/pm release/controls-test/PMDESK.EXE
./release/pm release/controls-test/PMBOUND.EXE
./release/pm release/controls-test/PMDLG.EXE
./release/pm release/controls-test/PMLIMIT.EXE
./release/pm release/controls-test/PMSBMP.EXE
./release/pm release/controls-test/PMERASE.EXE
./release/pm release/controls-test/PMRGN.EXE
./release/pm release/controls-test/PMPIPE.EXE
./release/pm release/controls-test/PMTEXT.EXE
./release/pm release/controls-test/PMSIZE.EXE
./release/pm release/controls-test/PMTHREAD.EXE
```

The browser desktop can import each EXE. On eComStation or OS/2, copy the 26 EXEs into an empty folder and run them one at a time. Each program has a **Help** button with instructions. Dismiss it and check where keyboard focus returns. Running the programs requires no compiler.

- [PM Controls 1.0](../web/demos/pascal/CONTROLS.PAS) opens a gallery, implements a guest menu and calls the standard dialog APIs.
- [PM Control Checks 1.0](../examples/pascal/PMCHECK.PAS) uses PMApp subclasses for the numeric fields, scrolling list, vertical scroll bar and slider. The guest reports the result of each operation at the bottom of the window.
- [PM Input Trace 1.0](../examples/pascal/PMTRACE.PAS) records focus transfers, control notifications, button API results, mouse capture and queue filtering. Compare the message order and coordinates in UI14, UI20, UI21 and FB09 of the [comparison log](os2-checks-1.3.md). The display holds fourteen lines. Save the numbered rows before they wrap.
- [PM Entry Probe 1.0](../examples/pascal/PMENTRY.PAS) tests three entry field styles and an editable combo. Compare the first visible character, returned offset and notifications before and after a focus transfer in UI23.
- [PM Pane Probe 1.0](../examples/pascal/PMPANE.PAS) pairs a clipped board with a board that omits child and sibling exclusions. UI26 and UI27 compare their initial paint, the owner of each click and the result of immediate drawing through WinGetPS.
- [PM PS Probe 1.0](../examples/pascal/PMPS.PAS) records colors, fonts, save levels and positions for UI28. UI29 compares eight WinGetClipPS requests and reports each sibling handle before and after reversing the outer windows.
- [PM Order Probe 1.0](../examples/pascal/PMORDER.PAS) compares child enumeration before and after moving siblings, the saved WC_STATIC procedure and the default window procedure, and radio button focus and grouping after a change in Z-order. Record UI30, UI31 and UI35.
- [PM Keys Probe 1.0](../examples/pascal/PMKEYS.PAS) displays each QMSG before and after WinTranslateAccel. Compare explicit and current tables, disabled items and duplicate IDs in the action and system menus in UI38. None of the translated commands are dispatched.
- [PM Stack Probe 1.0](../examples/pascal/PMSTACK.PAS) compares overlapping controls, parent clipping and panel repaints in UI42 and UI45. Hold the mouse down and compare the bevel with WM_COMMAND at release. The radio button records WM_CONTROL separately.
- [PM Clip Probe 1.0](../examples/pascal/PMCLIP.PAS) tests overlapping stock entries, list and multiline editor scrollbars, and buttons in UI44. In UI51 select text backwards, click Read and type again without clicking in the field. Compare the focus, selection offsets and next key with the readout.
- [PM List Probe 1.0](../examples/pascal/PMLIST.PAS) compares a text list, a permanent combo and an owner-drawn list in UI52 through UI56. Read the top and selected indices, row tags, flags, measure and draw counters after each step.
- [PM Notebook Probe 1.0](../examples/pascal/PMBOOK.PAS) checks immediate, deferred and shared dialogs, a veto, tab and status text and short query buffers. Click **Now**, move the focus cursor with Right and press Enter to compare dialog creation with the first mouse turn. Use UI57 through UI60 and UI66 through UI68 in the comparison log.
- [PM Strip Probe 1.0](../examples/pascal/PMSTRIP.PAS) places stock fields in the client and a separate frame control. Read the four values, move a nested field between parents and toggle both frame controls. Use UI74 through UI76 to compare input, clipping and the first repaint.
- [PM Page Probe 1.0](../examples/pascal/PMPAGE.PAS) compares automatic and manual notebook page sizing in the same frame. Use the printed coordinates and hit counters for UI70 and UI77 through UI79.
- [PM Frame Controls 1.0](../examples/pascal/PMBAND.PAS) uses the same nine stock controls twice, in a frame band and in its client. Compare the two reports, border geometry, selection, capture and keyboard traversal in UI80 through UI86. Cover cycles from open to partly covered, fully covered and back. After 2s changes the cover during a stationary press.
- [PM Desktop Layers 1.0](../examples/pascal/PMDESK.PAS) places three registered windows on the desktop, including a transparent hit target. Record both words of each button message while holding Shift. Compare the raised window, owner and keyboard focus before and after changing the stacking order in UI95 through UI97.
- [PM Entry Bounds 1.0](../examples/pascal/PMBOUND.PAS) compares eleven entry fields with explicit and automatic sizes, margins, narrow and wide text and empty content. Compare the old and new SWP records after both a redundant and a real move.
- [PM Dialog Template 1.0](../examples/pascal/PMDLG.PAS) creates a hidden dialog from a packed DLGTEMPLATE. It records the initial focus, parent, owner and eight entry sizes. Reuse and Edit hidden record both waits on the same dialog, including the text and focus after dismissal. Early ends the dialog in WM_INITDLG. Owner checks which windows survive when a separate owner closes.
- [PM Entry Limits 1.0](../examples/pascal/PMLIMIT.PAS) compares three text limits. The owner logs the selection, text and notification order. It can refuse a change, increase the limit and retry, or increase it without retrying.
- [PM System Bitmaps 1.0](../examples/pascal/PMSBMP.PAS) requests each bitmap twice. It compares headers and pixel indices, draws five color variants and enlarges the cells of the checkbox and radio button sheet.
- [PM Erase 1.0](../examples/pascal/PMERASE.PAS) compares a clipped bitmap with window and paint presentation spaces. Record the four color samples, the visible child and the reported bounds in GP13.
- [PM Regions 1.0](../examples/pascal/PMRGN.PAS) measures a ring made of four rectangles. Select Solid, Exclude, Offset and Repeat. Compare the blue bitmap, visibility and the two sets of bounds in GP42 through GP44. Launch it locally with `sh examples/run.sh pmrgn`.
- [PM Named Pipes 1.0](../examples/pascal/PMPIPE.PAS) drives a local server and client. Save the Connections and Messages tables from the same run for GP19.
- [PM Text Services 1.0](../examples/pascal/PMTEXT.PAS) compares the queue and process code pages and prints exact return values and bytes for case conversion, message insertion, translation, character navigation and dialog substitutions. Compare the six tables on eCS using GP11, GP12, GP23, GP24 and GP38 in the [checklist](os2-checks-1.3.md).
- [PM Frame Size 1.0](../examples/pascal/PMSIZE.PAS) requests a square outer frame, fits the same square inside the client, repeats the request and restores the initial size. Compare the frame and client readings, activation and resize message counts in UI107.
- [PMApp Worker Threads](../examples/pascal/PMTHREAD.PAS) starts four calculations. The PM thread paints their progress and reports whether the checksum matched. Compare input and resizing while work is pending.

## What to compare

Each row corresponds to a class named in the [runtime class table](../runtime/pm_identifiers.go). Record the first action that differs, the text on the result line and a screenshot of both states. An empty result on real OS/2 means the case has not been evaluated.

| OS/2 class | Action and observation | Program |
| --- | --- | --- |
| WC_FRAME | Move, cover and uncover the frame. Compare the flat border, corners, client origin and activation change. | Both |
| WC_TITLEBAR | Open the system menu from the upper left. Move over the entries, press Esc, then repeat and click outside. Click an entry field next. | Both |
| WC_MENU | Compare mnemonic lines, right-aligned Help and the separator. Toggle the check mark, try the disabled item and open the submenu. Click the text and arrow of Default action separately. | Controls |
| WC_BUTTON | Tab through the push button, checkbox, three-state box and radio pair. Compare dotted focus, Space, arrow keys, disabled state and the default outline. | Controls |
| WC_STATIC | Compare group captions, label baselines, the break in each border and the result line after switching focus. | Both |
| WC_ENTRYFIELD | Select, type, copy and paste. Verify that focus does not move the field. Copy from the read-only field and try to overwrite it. | Both |
| WC_COMBOBOX | Compare the selection-only and editable lists. Test typing, arrow keys, Esc, a click outside and focus after dismissal. | Controls |
| WC_LISTBOX | Compare the four planets with the 24 numbered rows. Record the visible row count and disabled bar. Scroll, hold an arrow, drag the thumb and select the last row. | Both |
| WC_MLE | Insert a third line, select across a newline, paste and undo where supported. Check the line count and caret after refocusing. | Controls |
| WC_SCROLLBAR | Exercise both orientations. Compare arrow repeats, page steps, the grip and the final position after a drag. | Both |
| WC_SPINBUTTON | Start at 25. Try a single press, a held arrow, keyboard changes and direct entry. Compare feedback and bounds. | Controls |
| WC_SLIDER | Drag along both axes. Click the track and use the keyboard. Record arm shape, stop positions and the reported step. | Both |
| WC_VALUESET | Select each color by mouse and keyboard. Compare selection outlines and focus at the edges. | Controls |
| WC_CONTAINER | Select Folder, Document and Picture. Compare row spacing, selection, keyboard focus and the result line. This exercises text records only. | Controls |
| WC_NOTEBOOK | Try classic right and left tabs, Warp 4 top and bottom tabs and spiral binding. Select One, Two and Three in each style. Compare tab contours, stacking and page text. | Controls |

## Dialogs and numeric limits

1. Exercise **Open**, **Save as**, **Font** and **Message** with the menu and buttons where available. Check Tab and Shift+Tab, the default button, Cancel and Esc. Confirm that the next menu still works. The file sample reports a path without writing a file. Record the fonts actually installed on each machine.
2. In PM Control Checks, choose **Check values**. The initial signed and unsigned values are `-32768` and `65535`. Try `32767` and `0`, then `32768` and `-32769` in the signed field. Restore a valid signed value before testing `65536` and `-1` in the unsigned field. Record the guest result. Compare whitespace and an empty field separately.
3. Press **Reset**. Check the original numbers, Item 1, position 25 and the center of the eleven slider stops. Scroll without selecting. Record whether the selection stays on Item 1 until a row is chosen.
4. Close each program, open it again and repeat one command. Compare the inactive title bar, the first paint and the absence of stale selection or dialog pixels.

## Coverage boundaries

`TestControlGallery` verifies twelve live client classes plus the frame, title bar and menu. `TestControlChecks` exercises the guest command procedure and the overflowing list. Set `PMANYWHERE_TEST_CONTROLS` and `PMANYWHERE_TEST_PMCHECK` to absolute paths to the corresponding EXEs before running the tests. The native UI suite additionally requires `PMANYWHERE_UI_TEST=1` and a window manager.

The [OS/2 Toolkit class list](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/h/pmwin.h#L241-L275) includes five other named classes outside this gallery. They are `WC_APPSTAT`, `WC_KBDSTAT`, `WC_PECIC`, `WC_DBE_KKPOPUP` and `WC_CIRCULARSLIDER`. Range markers for pen, multimedia and other extensions do not identify controls. Creating a class does not establish support for every style, message or notification.

The list tests use the Toolkit descriptions of [list box scrolling](https://komh.github.io/os2books/os2tk45/pm4/1593_L2_AboutListBoxes.html) and [height adjustment and LS_NOADJUSTPOS](https://komh.github.io/os2books/os2tk45/pm4/1595_L3_CreatingaListBoxWind.html). Keep owner-drawn lists and application-specific controls in separate cases. The real OS/2 comparison is still open.
