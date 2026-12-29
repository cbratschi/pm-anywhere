package pm

import (
    "image"
    "image/color"
    "testing"
)

// PMWIN.H provides these guest inputs independently of the decoder.
const (
    flagsNormal = 0x0000 // DBM_NORMAL.
    flagsInvert = 0x0001 // DBM_INVERT.
)

// systemBitmapDraw issues an ordinary POINTL draw and deletes the guest
// copy. Its output must survive as part of the destination window.
func systemBitmapDraw(t *testing.T, m *Machine, index, x, flags int) {
    t.Helper()

    const bottom = 0 // Align the cell to the bottom edge of the client.

    id := callOrdinal(t, m, "PMWIN.760", hwndDesktop, index)
    client := m.clientHWND

    m.words(rasterPage, x, bottom)

    if id == nullHandle ||
        callOrdinal(t, m, "PMWIN.730", client, id, nullPointer, rasterPage, clrBlack, clrWhite, flags) != pmTrue ||
        callOrdinal(t, m, "PMGPI.371", id) != pmTrue {
        t.Fatalf("could not draw system bitmap %d with flags %#x", index, flags)
    }
}

// TestBitmapSystemInversion compares both tree images with their exact
// monochrome inverse through the guest's WinDrawBitmap flags.
func TestBitmapSystemInversion(t *testing.T) {
    const origin = 0 // POINTL.x at the left edge.

    for _, id := range []int{sbmpTreePlus, sbmpTreeMinus} {
        m := newRasterMachine(t, treeBitmapSize, treeBitmapSize)
        src := m.surface.image

        systemBitmapDraw(t, m, id, origin, flagsNormal)

        normal := image.NewRGBA(src.Rect)

        copy(normal.Pix, src.Pix)
        systemBitmapDraw(t, m, id, origin, flagsInvert)

        for y := range treeBitmapSize {
            for x := range treeBitmapSize {
                if packedRGB(src.At(x, y)) ^ packedRGB(normal.At(x, y)) != rgbMask {
                    t.Fatalf("SBMP %d failed to invert pel (%d,%d)", id, x, y)
                }
            }
        }
    }
}

// TestBitmapComboInversion compares premultiplied colors and coverage.
// A changed source ink must preserve the outline, its transparent corners
// and antialiasing at the final display DPI.
func TestBitmapComboInversion(t *testing.T) {
    const (
        emptyAlpha = 0 // A transparent pel in the shared control layer.
        first      = 0 // Left edge of the normal cell.
        second     = comboCell
        width      = 2 * comboCell
        fractional = logicalDPI * 3 / 2
        retina     = fractional * 2
    )

    m := newRasterMachine(t, width, comboCell)

    systemBitmapDraw(t, m, sbmpComboDown, first, flagsNormal)
    systemBitmapDraw(t, m, sbmpComboDown, second, flagsInvert)

    view := ClientView{Width: width, Height: comboCell, Marks: m.marks[m.clientHWND]}

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        layer := view.ControlLayer(dpi)

        if layer == nil {
            t.Fatalf("lost the retained arrow at %d dpi", dpi)
        }

        shift := textPixel(comboCell, dpi)

        var covered, blank bool

        for y := range layer.Rect.Dy() {
            for x := range shift {
                a := layer.RGBAAt(x, y)
                b := layer.RGBAAt(x + shift, y)

                black := color.RGBA{A: a.A}
                white := color.RGBA{R: a.A, G: a.A, B: a.A, A: a.A}

                if a != black || b != white {
                    t.Fatalf("different arrow masks at %d dpi (%d,%d): %v and %v", dpi, x, y, a, b)
                }

                covered = covered || a.A != emptyAlpha
                blank = blank || a.A == emptyAlpha
            }
        }

        if !covered || !blank {
            t.Fatalf("missing arrow or opaque cell at %d dpi", dpi)
        }
    }
}

// TestBitmapComboClipped checks the visible ink where a partial system
// arrow crosses the left edge of a client.
func TestBitmapComboClipped(t *testing.T) {
    const (
        center = comboCell / 2
        left   = 0 // First visible column of the clipped arrow.
    )

    m := newRasterMachine(t, comboCell, comboCell)

    systemBitmapDraw(t, m, sbmpComboDown, -center, flagsInvert)

    if got := m.markColor(m.clientHWND, left, center); got != pmColor(clrWhite) {
        t.Fatalf("clipped DBM_INVERT arrow used color %#x", got)
    }
}
