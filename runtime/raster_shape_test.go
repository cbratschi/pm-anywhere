package pm

import (
    "image"
    "testing"
)

// TestRasterShapeReadback inverts the destination over a GpiFullArc and a
// dotted stroke. Neither the corners of the disk nor the gaps in the line
// belong to their rectangular foreground bounds.
func TestRasterShapeReadback(t *testing.T) {
    const (
        side    = apiSurfaceExtent
        center  = side / 2
        radius  = side / 4
        scale   = radius << wordBits // FIXED radius applied to unit arc axes.
        line    = radius / 2         // Position the dotted line below the disk.
        stroke  = 1                  // One logical pel per dot and per gap.
        invert  = 0x55               // ROP_DSTINVERT
        corners = 2                  // The destination without a bitmap source.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := m.clientHWND
    ps := m.winGetPS(params{h})

    m.rectMark(h, 0, 0, side, side, bitmapTestBlue)
    m.colorMark(h, 0, line, side, line + stroke, bitmapTestRed, true)

    m.positions[ps] = pair{center, center}

    if callOrdinal(t, m, "PMGPI.393", ps, drawOutlineFill, scale) != pmTrue ||
        !m.marks[h][len(m.marks[h]) - 1].Disk {
        t.Fatal("GpiFullArc did not retain the test disk")
    }

    ink := m.markColor(h, center, center)

    if m.markColor(h, center - radius, center - radius) != bitmapTestBlue ||
        m.markColor(h, stroke, line) != bitmapTestBlue {
        t.Error("a destination query reported ink outside the retained shape")
    }

    m.words(bitmapTestPoints, 0, 0, side, side)

    if callOrdinal(t, m, "PMGPI.355", ps, nullHandle, corners, bitmapTestPoints, invert, bboOr) != pmTrue {
        t.Fatal("could not invert the destination")
    }

    if m.markColor(h, center, center) != ink ^ rgbMask ||
        m.markColor(h, center - radius, center - radius) != bitmapTestBlue ^ rgbMask {
        t.Error("a retained disk was read back as a rectangle")
    }

    if m.markColor(h, 0, line) != bitmapTestRed ^ rgbMask ||
        m.markColor(h, stroke, line) != bitmapTestBlue ^ rgbMask {
        t.Error("a dotted stroke was read back as a solid line")
    }
}

// TestRasterClipReadback reads just two pels of a vertical dotted stroke
// and a reversible border. Both use the original top-left stroke phase.
func TestRasterClipReadback(t *testing.T) {
    const (
        side     = apiSurfaceExtent
        x        = side / 2
        pel      = 1 // The first pel of the stroke is excluded from readback.
        rows     = 2 // One gap and one dot.
        interior = 0 // The inverse covers the indicated area without a border width.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := m.clientHWND
    ps := m.winGetPS(params{h})
    area := image.Rect(x, side - pel - rows, x + pel, side - pel)
    inverse := image.Rect(x, area.Min.Y, x + pel, area.Min.Y + pel)

    m.rectMark(h, 0, 0, side, side, bitmapTestBlue)
    m.colorMark(h, x, 0, x + pel, side, bitmapTestRed, true)

    if !m.invertBorder(ps, inverse, interior, interior, true) {
        t.Fatal("could not invert one dot")
    }

    pixels := m.windowPixels(h, area)

    if pixels.Bounds() != bitmapRows(area, side) ||
        packedRGB(pixels.RGBAAt(x, pel)) != bitmapTestBlue ||
        packedRGB(pixels.RGBAAt(x, pel + 1)) != bitmapTestRed ^ rgbMask {
        t.Fatalf("clipped gap %#x, inverted dot %#x", packedRGB(pixels.RGBAAt(x, pel)), packedRGB(pixels.RGBAAt(x, pel + 1)))
    }
}
