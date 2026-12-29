package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestChoiceNavigation keeps a provisional combo selection on a complete
// row. Page changes use the rendered viewport and never modify the input.
func TestChoiceNavigation(t *testing.T) {
    const (
        rows     = 15 // More than two four-row pages, plus a partial last page.
        visible  = 4
        home     = 0
        middle   = 6
        last     = rows - 1
        finalTop = rows - visible
    )

    view := ChoiceViewport{First: middle, Visible: visible, Total: rows}

    type step struct {
        cursor, key, row, top int
    }

    tests := []step{
        {middle, vkEnd, last, finalTop},
        {last, vkHome, home, home},
        {middle, vkUp, middle - 1, middle - 1},
        {middle, vkDown, middle + 1, middle},
        {middle, vkPageDown, middle + visible, middle + 1},
        {middle, vkPageUp, middle - visible, middle - visible},
        {litNone, vkDown, home, home},
        {middle, vkEsc, litNone, middle},
    }

    for _, test := range tests {
        row, top := view.Navigate(test.cursor, test.key)

        if row != test.row || top != test.top || view.First != middle {
            t.Fatalf("cursor %d, key %d yielded row %d at %d, want %d at %d",
                test.cursor, test.key, row, top, test.row, test.top)
        }
    }

    if row, _ := (ChoiceViewport{}).Navigate(litNone, vkDown); row != litNone {
        t.Fatal("an empty list acquired a selection")
    }
}

// TestChoiceBar compares the entire drop-down bar with a frame bar and
// drives both repeat phases and a captured thumb beyond the lower edge.
func TestChoiceBar(t *testing.T) {
    const (
        total    = 45 // PMView's file type list.
        visible  = 8  // Rows in the open drop-down.
        height   = 144
        scaled   = 144 // 150 percent.
        center   = ChoiceBarWidth / 2
        downY    = height - 3 // Inside the bottom arrow.
        firstRow = 0
    )

    p := newPresentation()
    view := ChoiceViewport{
        Total:   total,
        Visible: visible,
        Height:  height,
    }
    rows := scrollbar{
        last:    total - visible,
        visible: visible,
        total:   total,
    }
    bar := rows.layout(0, ChoiceBarWidth, height, svCyVScrollArrow, false)
    client := ClientView{Width: ChoiceBarWidth, Height: height}

    client.drawFrameBar(bar, p.controlFace())

    for _, dpi := range []int{logicalDPI, scaled} {
        control, first, delay := p.ChoiceBar(view, dpi, "open", center, downY)

        if control == nil || first != firstRow || delay != noScrollRepeat {
            t.Fatal("missing or pressed initial drop-down bar")
        }

        reference := image.NewRGBA(control.Bounds())

        client.paintControls(reference, dpi)

        if !bytes.Equal(reference.Pix, control.Pix) {
            t.Fatalf("different frame and drop-down pixels at %d dpi", dpi)
        }

        pressed, first, pause := p.ChoiceBar(view, dpi, "press", center, downY)

        if first != firstRow + 1 || pause <= 0 || bytes.Equal(control.Pix, pressed.Pix) {
            t.Fatal("down arrow did not move or depress")
        }

        view.First = first
        _, first, repeat := p.ChoiceBar(view, dpi, "repeat", center, downY)

        if first != view.First + 1 || repeat <= 0 || repeat >= pause {
            t.Fatal("drop-down arrow did not repeat")
        }

        view.First = first
        _, _, delay = p.ChoiceBar(view, dpi, "release", center, downY)

        if p.choiceDrag != nil || delay != noScrollRepeat {
            t.Fatal("arrow kept repeating after release")
        }

        view.First = firstRow

        p.ChoiceBar(view, dpi, "press", center, bar.top + bar.length / 2)

        _, last, delay := p.ChoiceBar(view, dpi, "drag", center, height + bar.length)

        if last != total - visible || delay != noScrollRepeat {
            t.Fatalf("thumb stopped at row %d", last)
        }

        p.ChoiceBar(view, dpi, "release", center, height + bar.length)

        if p.choiceDrag != nil {
            t.Fatal("thumb kept capture after release")
        }
    }

    view.Total = visible

    if bar, _, _ := p.ChoiceBar(view, logicalDPI, "open", center, downY); bar != nil {
        t.Fatal("a short list showed a scrollbar")
    }
}

// TestListBoxBar checks the permanent WC_LISTBOX bar, including an empty
// list and a second active control while the pointer is captured.
func TestListBoxBar(t *testing.T) {
    const (
        visible  = 4   // Rows shown by the short PM Controls list.
        height   = 96  // Logical pels available to the vertical bar.
        list     = 101 // Synthetic WC_LISTBOX handle.
        center   = ChoiceBarWidth / 2
        downY    = height - 3 // Inside the bottom arrow.
        firstRow = 0
    )

    p := newPresentation()
    view := ChoiceViewport{
        Visible:    visible,
        Height:     height,
        ListHandle: list,
    }

    disabled, _, _ := p.ChoiceBar(view, logicalDPI, "open", center, downY)

    if disabled == nil {
        t.Fatal("an empty WC_LISTBOX must retain its disabled bar")
    }

    view.Total = visible

    pressed, first, delay := p.ChoiceBar(view, logicalDPI, "press", center, downY)

    if pressed == nil || !bytes.Equal(disabled.Pix, pressed.Pix) ||
        first != firstRow || delay != noScrollRepeat || p.choiceDrag != nil {
        t.Fatal("a disabled list bar responded to a press")
    }

    view.Total = visible * 3

    active, first, delay := p.ChoiceBar(view, logicalDPI, "press", center, downY)

    if active == nil || bytes.Equal(disabled.Pix, active.Pix) ||
        first != firstRow + 1 || delay <= noScrollRepeat {
        t.Fatal("the active list bar did not move by one row")
    }

    other := view
    other.ListHandle = nullHandle

    for _, action := range []string{"open", "paint", "repeat", "release"} {
        _, row, repeat := p.ChoiceBar(other, logicalDPI, action, center, downY)

        if row != firstRow || repeat != noScrollRepeat {
            t.Fatalf("combo inherited a list press during %s", action)
        }
    }

    view.First = first

    _, next, delay := p.ChoiceBar(view, logicalDPI, "repeat", center, downY)

    if next != first + 1 || delay <= noScrollRepeat {
        t.Fatal("redrawing a different list broke the original repeat")
    }

    view.Total = visible

    _, first, delay = p.ChoiceBar(view, logicalDPI, "paint", center, downY)

    if p.choiceDrag != nil || first != firstRow || delay != noScrollRepeat {
        t.Fatal("shrinking the list did not stop its repeat")
    }
}

// TestListBoxHeight checks the whole-row layout on WinCreateWindow and
// WinSetWindowPos, including apps that request exact dimensions or owner drawing.
func TestListBoxHeight(t *testing.T) {
    const (
        listID  = 101 // First user-defined control ID in this dialog.
        width   = 120 // Logical pels, wide enough for text and the scroll bar.
        borders = 4   // Two one-pel bevels at the top and bottom.
        rows    = 4   // Start with four complete rows and part of the next row.
        half    = 2   // Request an extra half-row at each size.
        absent  = 0   // Zero extent during dialog setup.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.frameFlags = fcfDlgBorder
    row := m.face(m.clientHWND).Metrics().Height()
    aligned := rows * row + borders * systemValue(svCyBorder)
    requested := aligned + row / half

    for i, tc := range []struct {
        style, want int
    }{{
        style: wsVisible,
        want:  aligned,
    }, {
        style: wsVisible | lsNoAdjustPos,
        want:  requested,
    }, {
        style: wsVisible | lsOwnerDraw,
        want:  requested,
    }} {
        window := params{
            m.clientHWND, systemClassPrefix | wcListBox, nullPointer, tc.style,
            0, 0, width, requested, m.clientHWND, nullHandle, listID + i,
        }
        h := m.childWindow(window)

        if got := m.sizes[h][1]; got != tc.want {
            t.Fatalf("style %#x created height %d, want %d", tc.style, got, tc.want)
        }

        m.setWindowPosition(params{h, nullHandle, 0, 0, width, requested + row, swpSize})

        if got := m.sizes[h][1]; got != tc.want + row {
            t.Fatalf("style %#x resized height %d, want %d", tc.style, got, tc.want + row)
        }

        items := m.clientItems()

        if len(items) <= i {
            t.Fatalf("resized list %d missing from %v", h, items)
        }

        if item := items[i]; item.Handle != h || item.H != tc.want + row {
            t.Fatalf("resized list and painted dialog disagree: %+v", item)
        }

        for _, tiny := range []int{absent, row / half} {
            if got := m.listBoxHeight(h, tc.style, tiny); got != tiny {
                t.Fatalf("style %#x changed tiny height %d to %d", tc.style, tiny, got)
            }
        }
    }
}

// TestComboSystemBitmap checks that the PM bitmap and the standard
// drop-down share their vector tip and leave the lower corners untouched.
func TestComboSystemBitmap(t *testing.T) {
    const (
        inset = 4 // Blank space on all sides of the 8-pel system bitmap.
        side  = comboCell + 2 * inset
    )

    m := newRasterMachine(t, side, side)
    h := m.clientHWND
    center := side / 2
    glyph := systemArrow(center, center, true, false, false)

    m.mark(h, 0, 0, side, side, clrWhite, false)
    m.words(rasterPage, inset, inset)

    if m.drawBitmap(params{h, comboDown, nullPointer, rasterPage}) != pmTrue ||
        len(m.marks[h]) != 2 || m.marks[h][1] != glyph {
        t.Fatalf("wrong OS/2 combo bitmap: %+v", m.marks[h])
    }

    if m.markColor(h, inset, inset + 1) == glyph.RGB || m.markColor(h, center, center) != glyph.RGB {
        t.Fatal("combo bitmap has a solid bounding box or missing center")
    }
}

// TestChoiceWheel verifies that precise wheel requests move the guest's
// visible rows without selecting a different item or escaping the range.
func TestChoiceWheel(t *testing.T) {
    const (
        total   = 18
        visible = 5
        initial = 3
        delta   = 2
        height  = 90
    )

    p := newPresentation()
    view := ChoiceViewport{First: initial, Visible: visible, Total: total, Height: height}

    for _, test := range []struct{ rows, want int }{{delta, initial + delta}, {-delta, initial - delta}, {total, total - visible}, {-total, 0}} {
        layer, row, delay := p.ChoiceBar(view, logicalDPI, "wheel", test.rows, 0)

        if layer == nil || row != test.want || delay != noScrollRepeat {
            t.Fatalf("wheel %d: got %d, want %d", test.rows, row, test.want)
        }
    }
}
