package pm

import (
    "bytes"
    "image"
    "testing"
)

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
