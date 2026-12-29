# Compare the PM controls on OS/2 and PM Anywhere

Use the same LX executables on both systems. Start with the OS/2 screen at its usual resolution and PM Anywhere at 100% with the matching theme. Record the font, code page, screen size, scale and OS version. Take a second set of PM Anywhere screenshots at 150% to isolate rounding and clipping. Do not resize or crop the reference captures before comparing them.

## Build the two programs

From a source checkout with the native tools already built, run the following commands. Use a fresh output directory so the reference executables remain unchanged.

```sh
mkdir -p release/controls-test
./release/vpc -o release/controls-test/CONTROLS.EXE web/demos/pascal/CONTROLS.PAS
./release/vpc -o release/controls-test/PMCHECK.EXE examples/pascal/PMCHECK.PAS
./release/pm release/controls-test/CONTROLS.EXE
./release/pm release/controls-test/PMCHECK.EXE
```

The browser desktop can import each EXE. On eComStation or OS/2, copy the two EXEs into an empty folder and start them directly. Close the first window before launching the second one. These programs do not need the compiler at run time.

- [PM Controls 1.0](../web/demos/pascal/CONTROLS.PAS) opens a gallery, implements a guest menu and calls the standard dialog APIs.
- [PM Control Checks 1.0](../examples/pascal/PMCHECK.PAS) uses PMApp subclasses for the numeric fields, scrolling list, vertical scroll bar and slider. The guest reports the result of each operation at the bottom of the window.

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
