package pm

import (
    "bytes"
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestSimpleComboBounds queries both PM children before the owner positions
// a zero-sized combo. The editor and list must partition the final rectangle
// exactly, including at a fractional UI scale and Retina backing density.
func TestSimpleComboBounds(t *testing.T) {
    const (
        comboID   = 185 // Synthetic guest control ID.
        left      = 7
        bottom    = 13
        width     = 127 // Odd dimensions exercise the shared fractional boundary.
        height    = 89
        allowance = 6 // Two edges and a clear pel around the font cell.
        controls  = 1 // Only the parent is a tab stop.
        parts     = 2 // One entry and one permanent list.
        pending   = 0 // Width and height before SWP_SIZE.
    )

    m := newAPIMachine(t)
    m.sizes[m.clientHWND] = pair{defaultClientWidth, defaultClientHeight}

    h := m.winCreateWindow(params{
        m.clientHWND,
        systemClassPrefix | wcComboBox,
        nullPointer,
        wsVisible | wsTabStop | cbsSimple,
        left,
        bottom,
        pending,
        pending,
        m.clientHWND,
        nullHandle,
        comboID,
    })
    entry := m.winWindowFromID(params{h, comboEditID})
    list := m.winWindowFromID(params{h, comboListID})

    if m.systemClasses[entry] != wcEntryField || m.systemClasses[list] != wcListBox ||
        m.send(h, cbmIsListShowing, unusedParam, unusedParam) != pmFalse {
        t.Fatal("invalid unpositioned combination box")
    }

    m.winSetWindowPos(params{h, nullHandle, left, bottom, width, height, swpSize})

    row := m.face(h).Metrics().Height()
    line := row + allowance
    rows := height - line
    items := m.formItems()

    if len(items) != controls || items[0].H != height || items[0].Y != bottom ||
        m.sizes[entry] != (pair{width, line}) || m.origins[entry][1] != rows ||
        m.origins[list][0] != pixelsPerDialogUnit || m.sizes[list] != (pair{width - pixelsPerDialogUnit, rows}) ||
        len(m.dialogStops(items)) != controls {
        t.Fatalf("wrong combo child geometry %v, entry %v, list %v", items, m.windowRect(entry), m.windowRect(list))
    }

    if m.send(h, cbmIsListShowing, unusedParam, unusedParam) != pmTrue ||
        m.send(h, cbmShowList, pmFalse, unusedParam) != pmFalse ||
        m.send(h, cbmShowList, pmTrue, unusedParam) != pmFalse ||
        m.send(h, cbmIsListShowing, unusedParam, unusedParam) != pmTrue {
        t.Fatal("CBM_SHOWLIST changed the permanent list")
    }

    split := bottom + rows
    first := left + pixelsPerDialogUnit

    if m.windowAt(m.clientHWND, image.Pt(first - 1, bottom), true) != h ||
        m.windowAt(m.clientHWND, image.Pt(first, bottom), true) != list {
        t.Fatal("list lost its one-dialog-unit inset")
    }

    for _, sample := range []struct{ y, target int }{
        {bottom, list},
        {split - 1, list},
        {split, entry},
        {bottom + height - 1, entry},
    } {
        x := left + width - 1

        if !m.controlHit(items[0], x, sample.y) ||
            m.windowAt(m.clientHWND, image.Pt(x, sample.y), true) != sample.target {
            t.Fatalf("lost last column of child %d at row %d", sample.target, sample.y)
        }
    }

    view := m.Canvas()

    if view == nil || len(view.Fields) != parts {
        t.Fatal("missing entry or list")
    }

    edit, box := view.Fields[0], view.Fields[1]

    if edit.Handle != h || !edit.Editable || edit.Choices != nil || edit.H != line ||
        box.Handle != list || box.Choices == nil || !box.List || box.RowHeight != row ||
        edit.X != left || edit.W != width ||
        box.X != left + pixelsPerDialogUnit || box.X + box.W != left + width ||
        box.Y != edit.Y + edit.H || box.H != rows || box.Y + box.H != view.Height - bottom {
        t.Fatalf("the host field split differs from PM: %+v", view.Fields)
    }

    verifySimpleComboScale(t, m, view, edit, box)

    m.winSetWindowPos(params{h, nullHandle, left, bottom, width, line, swpSize})

    if len(m.Canvas().Fields) != controls || m.sizes[list][1] != pending ||
        m.send(h, cbmIsListShowing, unusedParam, unusedParam) != pmFalse {
        t.Fatal("a one-line combination box retained an invisible target")
    }
}

// verifySimpleComboScale compares the field with its focused clipping area.
// Its rightmost text columns must remain usable at every device density.
func verifySimpleComboScale(t *testing.T, m *Machine, view *ClientView, edit, box FieldView) {
    t.Helper()

    const (
        bevel  = 2 // Nested PM edges on each side of the editor.
        scaled = logicalDPI * 3 / 2
        retina = scaled * 2
    )

    var painter pmfont.Painter

    for _, dpi := range []int{logicalDPI, scaled, retina} {
        var layout EditorLayout

        if !layout.Update(m.Presentation, edit, EditorDraft{}, dpi) {
            t.Fatal("missing simple editor")
        }

        x, y := edit.X, edit.Y
        inside := image.Rect(
            textPixel(x + bevel, dpi), textPixel(y + bevel, dpi),
            textPixel(x + edit.W - bevel, dpi), textPixel(y + edit.H - bevel, dpi),
        ).Sub(image.Pt(textPixel(x, dpi), textPixel(y, dpi)))

        if layout.Interior() != inside {
            t.Fatalf("editor reserved an arrow at %d dpi, got %v, want %v", dpi, layout.Interior(), inside)
        }

        layer := view.ControlLayer(dpi)
        paper := rasterColor(m.editorColors(edit.Handle).paper)

        if layer == nil {
            t.Fatal("missing PM control layer")
        }

        for column := x + bevel; column < x + edit.W - bevel; column++ {
            if layer.RGBAAt(textPixel(column, dpi), textPixel(y + edit.H / 2, dpi)) != paper {
                t.Fatalf("unexpected button or divider at column %d and %d dpi", column, dpi)
            }
        }

        bar, _, _ := m.ChoiceBar(ChoiceViewport{
            Visible:    box.H / box.RowHeight,
            Total:      len(box.Choices),
            Height:     box.H,
            ListHandle: box.Handle,
        }, dpi, "paint", unusedParam, unusedParam)
        cells := m.ChoiceImage(ChoiceRows{
            Handle: box.Handle,
            Width:  box.W - ChoiceBarWidth,
            Height: box.H,
        }, dpi, &painter)

        if bar == nil || cells == nil {
            t.Fatalf("missing permanent empty rows or disabled scrollbar at %d dpi", dpi)
        }
    }
}

// TestSimpleComboSelection compares the permanent rows with a standalone
// list. Suspend the guest loop to inspect the actual owner notification.
func TestSimpleComboSelection(t *testing.T) {
    const (
        comboID  = 284 // Synthetic control IDs for an owner with two tab stops.
        listID   = 285
        first    = 0
        second   = 1
        origin   = 0 // Lower-left corner of the test client.
        width    = 143
        height   = 96
        selected = "Bücher"
        edited   = "New text"
        only     = 1 // A single selection has no CBN_ENTER.
        scaled   = logicalDPI * 3 / 2
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true

    h := m.addSystemControl(comboID, wcComboBox, cbsSimple, "", origin, origin, width, height)
    list := m.controlChild(h, comboListID)
    entry := m.controlChild(h, comboEditID)
    standalone := m.addSystemControl(listID, wcListBox, lsNoAdjustPos, "", width, origin, width, height)
    labels := []string{"First", selected, "Third"}

    for row, text := range labels {
        m.putText(rasterPage, text, guestPathBytes)

        if m.send(list, lmInsertItem, row, rasterPage) != row {
            t.Fatal("LM_INSERTITEM through CBID_LIST failed")
        }
    }

    if m.send(h, lmQueryItemCount, unusedParam, unusedParam) != len(labels) {
        t.Fatal("parent and child have different list contents")
    }

    if changed, err := m.FocusField(list); !changed || err != nil || m.focus != list {
        t.Fatalf("list focus %d, changed %v, error %v", m.focus, changed, err)
    }

    if err := m.SetField(list, "", second); err != nil {
        t.Fatal(err)
    }

    changed := event{m.clientHWND, wmControl, comboID | cbnLBSelect << wordBits, h}

    if len(m.queue) != only || m.queue[0].event != changed ||
        m.send(h, lmQuerySelection, litFirst, unusedParam) != second ||
        m.titles[h] != selected || m.Canvas().Focus != list {
        t.Fatalf("selection failed, text %q, events %v", m.titles[h], m.queue)
    }

    m.controls[standalone].items = labels
    m.controls[standalone].selection = second

    row := m.face(list).Metrics().Height()
    viewport := ChoiceRows{
        Handle:    list,
        Width:     width - ChoiceBarWidth,
        Height:    row * len(labels),
        Highlight: first, // An uncommitted drop-down preview must be ignored.
        Focused:   true,
    }
    other := viewport
    other.Handle = standalone

    var painter pmfont.Painter

    for _, dpi := range []int{logicalDPI, scaled, scaled * 2} {
        rows := m.ChoiceImage(viewport, dpi, &painter)
        reference := m.ChoiceImage(other, dpi, &painter)

        if rows == nil || reference == nil || !bytes.Equal(rows.Pix, reference.Pix) {
            t.Fatalf("simple combo differs from focused list at %d dpi", dpi)
        }
    }

    if err := m.TabDialog(list, false); err != nil || m.focus != standalone {
        t.Fatalf("tab from the list returned to the editor, %v", err)
    }

    if changed, err := m.FocusField(h); !changed || err != nil || m.focus != entry {
        t.Fatalf("editor focus %d, changed %v, error %v", m.focus, changed, err)
    }

    m.queue = nil

    if err := m.SetField(list, edited, litNone); err != nil || m.titles[h] != selected {
        t.Fatalf("a list event overwrote the text, %v", err)
    }

    if err := m.SetField(h, edited, litNone); err != nil {
        t.Fatal(err)
    }

    typed := event{m.clientHWND, wmControl, comboID | cbnEFChange << wordBits, h}

    if len(m.queue) != only || m.queue[0].event != typed || m.titles[h] != edited ||
        m.send(list, lmQuerySelection, litFirst, unusedParam) != litNone || m.Canvas().Focus != h {
        t.Fatalf("edit failed, text %q, events %v", m.titles[h], m.queue)
    }

    m.destroyWindow(h)

    if err := m.SetField(list, selected, second); err != nil ||
        m.fieldControl(list) != nil || m.ChoiceImage(viewport, logicalDPI, &painter) != nil {
        t.Fatalf("a destroyed list remained active, %v", err)
    }
}
