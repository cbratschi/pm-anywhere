package pm

import (
    "bytes"
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestChoiceRows compares the actual glyph and selection pixels of a list
// with those of an expanded combo. Moving a pending highlight cannot commit it.
func TestChoiceRows(t *testing.T) {
    const (
        listID             = 53 // Separate control IDs on the same test dialog.
        comboID            = 54
        origin             = 0   // Lower-left client origin.
        width              = 111 // Odd width checks fractional DPI rounding.
        height             = 76  // Control bounds, independent of the temporary popup.
        first              = 0
        second             = 1
        selectedBackground = 0x135792 // Distinct inherited PM selection brush.
        background         = 0xf4f3e7 // Field background distinct from stock white.
        scaledDPI          = 144      // 150 percent.
    )

    p := newPresentation()
    list := p.addSystemControl(listID, wcListBox, lsNoAdjustPos, "", origin, origin, width, height)
    combo := p.addSystemControl(comboID, wcComboBox, cbsDropdown, "", origin, origin, width, height)

    p.windows.parameters = map[pair][]byte{
        {p.clientHWND, ppHiliteBackgroundColor}: le.AppendUint32(nil, selectedBackground),
        {list, ppBackgroundColor}:               le.AppendUint32(nil, background),
        {combo, ppBackgroundColor}:              le.AppendUint32(nil, background),
    }
    p.controls[list].items = []string{"Ångström", "Bücher", "Third"}
    p.controls[combo].items = p.controls[list].items
    p.controls[list].selection = second
    p.controls[combo].selection = first
    cell := p.face(list).Metrics().Height()
    view := ChoiceRows{
        Handle:    list,
        Width:     width,
        Height:    cell * len(p.controls[list].items),
        Highlight: second,
    }
    popup := view
    popup.Handle = combo
    popup.Focused = true

    var painter pmfont.Painter

    for _, dpi := range []int{logicalDPI, scaledDPI, maxControlDPI} {
        regular := p.ChoiceImage(view, dpi, &painter)
        expanded := p.ChoiceImage(popup, dpi, &painter)

        if regular == nil || expanded == nil || !bytes.Equal(regular.Pix, expanded.Pix) {
            t.Fatalf("list and combo paint differ at %d dpi", dpi)
        }

        right := regular.Bounds().Max.X - 1
        row := cell * dpi / logicalDPI

        if regular.RGBAAt(right, row / 2) != rasterColor(background) ||
            regular.RGBAAt(right, row + row / 2) != rasterColor(selectedBackground) {
            t.Fatalf("field background or inherited highlight missing at %d dpi", dpi)
        }

        containsInk := false

        for y := range row {
            for x := range right {
                if regular.RGBAAt(x, y) != rasterColor(background) {
                    containsInk = true

                    break
                }
            }
        }

        if !containsInk {
            t.Fatalf("no text on the first row at %d dpi", dpi)
        }

        preview := popup
        preview.Highlight = litNone
        blank := p.ChoiceImage(preview, dpi, &painter)

        if blank.RGBAAt(right, row + row / 2) != rasterColor(background) ||
            p.controls[combo].selection != first || len(p.queue) != 0 {
            t.Fatal("an unconfirmed combo preview changed the guest")
        }
    }
}

// TestChoiceRowCursor checks the independent LIT_CURSOR mark, selection
// persistence and exact clipping at a partly hidden top row.
func TestChoiceRowCursor(t *testing.T) {
    const (
        first = iota
        second
        third
    )

    const width = 90 // Logical width including empty paper to the right.

    m, h := selectionList(t, lsMultipleSel | lsExtendedSel)

    m.send(h, lmSelectItem, first, pmTrue)
    m.send(h, lmSelectItem, third, pmTrue)

    list := m.controls[h].listState()

    list.choose(second, vkUp, kcCtrl, true)

    cell := m.face(h).Metrics().Height()
    view := ChoiceRows{
        Handle: h,
        Width:  width,
        Height: cell * len(m.controls[h].items),
    }

    var painter pmfont.Painter

    unfocused := m.ChoiceImage(view, logicalDPI, &painter)
    view.Focused = true
    focused := m.ChoiceImage(view, logicalDPI, &painter)
    brushes := m.editorColors(h)
    right, center := width / 2, cell / 2

    if focused.RGBAAt(right, first * cell + center) != rasterColor(brushes.selectedPaper) ||
        focused.RGBAAt(right, second * cell + center) != rasterColor(brushes.paper) ||
        focused.RGBAAt(right, third * cell + center) != rasterColor(brushes.selectedPaper) {
        t.Fatal("an independent cursor replaced the selected rows")
    }

    cursorTop := second * cell
    at := focused.PixOffset(0, cursorTop)
    after := focused.PixOffset(0, cursorTop + cell)

    if !bytes.Equal(unfocused.Pix[:at], focused.Pix[:at]) ||
        !bytes.Equal(unfocused.Pix[after:], focused.Pix[after:]) ||
        bytes.Equal(unfocused.Pix[at:after], focused.Pix[at:after]) ||
        focused.RGBAAt(0, cursorTop) == focused.RGBAAt(1, cursorTop) {
        t.Fatal("the dotted focus pen did not track LIT_CURSOR")
    }

    view.Focused = false
    view.First = second
    view.Offset = center
    view.Height -= cell + center
    cropped := m.ChoiceImage(view, logicalDPI, &painter)
    expected := unfocused.SubImage(image.Rect(0, cell + center, width, unfocused.Bounds().Max.Y))

    if !bytes.Equal(cropped.Pix, expected.(*image.RGBA).Pix) {
        t.Fatal("partial top row or remaining glyphs shifted during scrolling")
    }

    checkListSelection(t, m, h, second, first, third)
}

// TestChoiceBounds rejects stale handles, invalid viewports and owner-drawn
// lists. Empty system lists still paint their paper.
func TestChoiceBounds(t *testing.T) {
    const fieldSize = 32 // Logical pels on each axis in the valid test.

    m, h := selectionList(t, lsNoAdjustPos)
    view := ChoiceRows{Handle: h, Width: fieldSize, Height: fieldSize}

    var painter pmfont.Painter

    m.send(h, lmDeleteAll, unusedParam, unusedParam)

    if m.ChoiceImage(view, logicalDPI, &painter) == nil ||
        m.ChoiceImage(view, maxControlDPI + 1, &painter) != nil {
        t.Fatal("incorrect density or empty list handling")
    }

    for _, invalid := range []ChoiceRows{
        {Handle: nullHandle, Width: fieldSize, Height: fieldSize},
        {Handle: h, Width: maxSurfaceAxis, Height: maxSurfaceAxis},
        {Handle: h, Width: fieldSize, Height: fieldSize, Offset: m.face(h).Metrics().Height()},
        {Handle: h, Width: fieldSize, Height: fieldSize, First: litNone},
    } {
        if m.ChoiceImage(invalid, logicalDPI, &painter) != nil {
            t.Fatalf("invalid list request painted %+v", invalid)
        }
    }

    m.controls[h].Style |= lsOwnerDraw

    if m.ChoiceImage(view, logicalDPI, &painter) != nil {
        t.Fatal("a stock list covered an owner-drawn row")
    }
}
