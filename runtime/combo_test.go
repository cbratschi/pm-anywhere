package pm

import (
    "hash/crc32"
    "image"
    "math"
    "testing"
)

// TestComboWarpEdges checks the rightmost 37 pels of the complete field
// against the Directory settings GIF at (208,227), the Warp 4 Font dialog
// at (207,37) and Open at (378,84). Normalize each palette to black, PM
// shadow, PM face and white before computing the row-major grayscale CRC.
func TestComboWarpEdges(t *testing.T) {
    const (
        fieldWidth = 90 // Leave a blank text sample to the left of the button.
        stripWidth = 37
        comboID    = 118
        origin     = 0 // Lower-left client corner.
    )

    for _, sample := range []struct {
        style, height int
        checksum      uint32
    }{{
        style:    cbsDropdownList,
        height:   20,
        checksum: 0x2e12223c,
    }, {
        style:    cbsDropdown,
        height:   22,
        checksum: 0x41a875c3,
    }} {
        p := newPresentation()
        h := p.addSystemControl(comboID, wcComboBox, sample.style, "", origin, origin, fieldWidth, sample.height)
        view := ClientView{Width: fieldWidth, Height: sample.height}

        p.comboFrame(&view, p.controls[h].dialogItem, origin, sample.height)

        layer := view.ControlLayer(logicalDPI)

        if layer == nil {
            t.Fatal("missing combo layer")
        }

        gray := make([]byte, 0, stripWidth * sample.height)

        for y := range sample.height {
            for x := fieldWidth - stripWidth; x < fieldWidth; x++ {
                c := layer.RGBAAt(x, y)

                if c.R != c.G || c.R != c.B || c.A != math.MaxUint8 {
                    t.Fatalf("unexpected color at %d,%d: %+v", x, y, c)
                }

                gray = append(gray, c.R)
            }
        }

        if got := crc32.ChecksumIEEE(gray); got != sample.checksum {
            t.Errorf("style %#x gave %#x, expected %#x", sample.style, got, sample.checksum)
        }
    }
}

// TestComboBounds covers the two creation paths, the native edit child,
// the inactive hit rectangle and the device clipping reserved on focus.
func TestComboBounds(t *testing.T) {
    const (
        comboID    = 173
        width      = 123 // Odd width and position exercise fractional host scaling.
        height     = 89  // Guest height includes an initially hidden drop-down.
        left       = 9
        bottom     = 21
        edge       = 2  // Both nested bevel lines remain visible while typing.
        allowance  = 6  // Two recessed pels and one margin on each side of the row.
        arrowStrip = 17 // Width of the button including divider and right border.
        only       = 1
        scaled     = logicalDPI * 3 / 2
    )

    p := newPresentation()
    handle := p.addSystemControl(comboID, wcComboBox, cbsDropdown, "First", left, bottom, width, height)
    raw := p.controls[handle].dialogItem
    items := p.formItems()
    want := p.face(handle).Metrics().Height() + allowance
    y := bottom + height - want

    if len(items) != only || items[0].H != want || items[0].Y != y {
        t.Fatalf("missing %d-pel combo at y=%d, got %+v", want, y, items)
    }

    for _, item := range []dialogItem{raw, items[0]} {
        view := ClientView{Width: p.sizes[p.clientHWND][0], Height: p.sizes[p.clientHWND][1]}

        p.addField(&view, item)

        if len(view.Fields) != only || view.Fields[0].H != want ||
            p.controlHit(item, left, y - 1) || !p.controlHit(item, left, y) {
            t.Fatalf("presentation and input disagree for %+v", item)
        }

        field := view.Fields[0]

        for _, dpi := range []int{logicalDPI, scaled, scaled * 2} {
            var editor EditorLayout

            if !editor.Update(p, field, EditorDraft{Text: field.Text}, dpi) {
                t.Fatal("editable combo missing")
            }

            x := field.X
            top := field.Y
            interior := image.Rect(
                textPixel(x + edge, dpi), textPixel(top + edge, dpi),
                textPixel(x + width - arrowStrip - edge, dpi), textPixel(top + want - edge, dpi),
            ).Sub(image.Pt(textPixel(x, dpi), textPixel(top, dpi)))

            if got := editor.Interior(); got != interior {
                t.Fatalf("editor at %d dpi covers the border, got %v, want %v", dpi, got, interior)
            }
        }
    }

    child := p.controlChild(handle, comboEditID)

    if p.sizes[child] != (pair{width - arrowStrip, want}) ||
        p.origins[child][1] != height - want {
        t.Fatal("visible child and combo disagree")
    }
}
