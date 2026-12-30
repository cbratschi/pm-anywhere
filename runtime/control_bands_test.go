package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestControlBands exercises the device backing store of a 150% window
// on a 2x display. Place a selected radio, a check and a dotted stroke
// across the split and compare every pel with one continuous rendering.
func TestControlBands(t *testing.T) {
    const (
        width     = 800 // An ordinary PM document in guest pels.
        height    = 640
        dpi       = logicalDPI * 3
        radioLeft = 12
        checkLeft = 45
        penLeft   = 80
        penWidth  = 1 // Single-pel vertical dotted rule.
    )

    view := ClientView{Width: width, Height: height, controls: true}
    seam := maxControlPixels / (width * dpi / logicalDPI) * logicalDPI / dpi
    top := seam - choiceSide / 2

    view.fillControl(0, 0, width, height, pmColor(sysClrButtonMiddle))
    view.choiceButton(radioLeft, top, choiceSide, bsRadioButton, checked, false)
    view.choiceButton(checkLeft, top, choiceSide, bsCheckbox, checked, false)

    view.Marks = append(view.Marks, Mark{X: penLeft, Y: 0, W: penWidth, H: height, Dotted: true})

    if view.ControlLayer(dpi) != nil {
        t.Fatal("large control layer bypassed the per-image limit")
    }

    whole := image.NewRGBA(image.Rect(0, 0, width * dpi / logicalDPI, height * dpi / logicalDPI))

    view.paintControls(whole, dpi)

    row, physical := 0, 0

    for band := range view.ControlBands(dpi) {
        bounds := band.Image.Bounds()

        if band.Top != row || bounds.Min.Y != physical || bounds.Dx() != whole.Rect.Dx() ||
            bounds.Dx() * bounds.Dy() > maxControlPixels {
            t.Fatal("discontinuous or oversized band", band.Top, bounds)
        }

        expected := whole.Pix[bounds.Min.Y * whole.Stride : bounds.Max.Y * whole.Stride]

        if !bytes.Equal(expected, band.Image.Pix) {
            t.Fatal("band changed control geometry or edge coverage", bounds)
        }

        row += band.Height
        physical = bounds.Max.Y
    }

    if row != height || physical != whole.Rect.Max.Y {
        t.Fatal("missing bottom of client", row, physical)
    }
}

// TestControlBandLimits rejects malformed and oversized client geometry
// before allocating the first backing image, including on 32-bit Wasm.
func TestControlBandLimits(t *testing.T) {
    for _, size := range []image.Point{
        {},
        image.Pt(maxSurfaceAxis + 1, choiceSide),
        image.Pt(maxSurfaceAxis, maxSurfaceAxis),
        image.Pt(choiceSide, -choiceSide),
    } {
        view := ClientView{Width: size.X, Height: size.Y, controls: true}

        for range view.ControlBands(logicalDPI) {
            t.Fatal("accepted invalid logical client", size)
        }
    }
}
