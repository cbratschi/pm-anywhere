package pm

import (
    "image"
    "testing"
)

// checkChildLayers compares a live child with the equivalent vertical PM
// scrollbar at 100, 150 and 300 percent, including a transposed lower bar.
func checkChildLayers(t *testing.T, v *ClientView, target scrollTarget) {
    t.Helper()

    const (
        fractional = logicalDPI * 3 / 2 // 150 percent on a single-density host.
        retina     = fractional * 2     // Same scale on a double-density display.
        oneBar     = 1                  // The fixture exercises each orientation separately.
    )

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        layers := v.ScrollImages(dpi)

        if len(layers) != oneBar || layers[0].ControlBox != target.bounds || !layers[0].Image.Opaque() {
            t.Fatalf("invalid child scrollbar at %d dpi: %+v", dpi, layers)
        }

        child := layers[0].Image
        standard := ClientView{Width: target.bar.width, Height: target.bar.height}
        width := (standard.Width * dpi + logicalDPI / 2) / logicalDPI
        height := (standard.Height * dpi + logicalDPI / 2) / logicalDPI
        expected := image.NewRGBA(image.Rect(0, 0, width, height))

        standard.drawFrameBar(target.bar, v.scrollChildren[0].face)
        standard.paintControls(expected, dpi)

        for y := range height {
            for x := range width {
                u, w := x, y

                if target.message == wmHScroll {
                    u, w = y, x
                }

                if child.RGBAAt(u, w) != expected.RGBAAt(x, y) {
                    t.Fatalf("child differs from frame at %d,%d (%d dpi)", u, w, dpi)
                }
            }
        }
    }
}

// TestControlOverScrollbar covers part of a horizontal child with a
// disabled button. Off-center cuts exercise physical edge rounding at 150%.
// Both arrows and the thumb must retain their original location and size.
func TestControlOverScrollbar(t *testing.T) {
    const (
        barID       = 130 // Two ordinary controls share one PM client.
        maskID      = 131
        length      = 160 // PM pels along the active track.
        width       = 16
        left        = 5 // Odd origins avoid a shared whole point at fractional scales.
        bottom      = 7
        cut         = 43 // Leave both arrow buttons exposed.
        span        = 53
        first       = 0   // Lowest slider position.
        last        = 100 // Upper end of the range.
        middle      = (first + last) / 2
        oneBar      = 1                  // Drawing remains one physical surface.
        transparent = 0                  // Alpha of a pixel owned by the covering button.
        fragments   = 2                  // Two disjoint horizontal hit areas.
        fractional  = logicalDPI * 3 / 2 // 150 percent.
        retina      = fractional * 2     // 150 percent with double-density backing pixels.
    )

    m := newAPIMachine(t)
    client := m.clientHWND
    m.sizes[client] = pair{length + 2 * left, width + 2 * bottom}
    handle := m.winCreateWindow(params{
        client, systemClassPrefix | wcScrollbar, nullPointer, wsVisible,
        left, bottom, length, width, client, hwndTop, barID,
    })

    m.send(handle, sbmSetScrollbar, middle, first | last << wordBits)

    original := m.Canvas()

    if len(original.ScrollControls) != oneBar {
        t.Fatal("missing horizontal scrollbar")
    }

    cover := m.winCreateWindow(params{
        client, systemClassPrefix | wcButton, nullPointer, wsVisible | bsPushButton,
        left + cut, bottom, span, width, client, hwndTop, maskID,
    })
    m.Disabled[cover] = true
    view := m.Canvas()
    boxes := view.ScrollControls

    if len(boxes) != fragments ||
        boxes[0].X != left || boxes[0].W != cut ||
        boxes[1].X != left + cut + span || boxes[1].W != length - cut - span {
        t.Fatal("incorrect exposed scrollbar hit areas", boxes)
    }

    if taken, err := m.pressScroll(left + cut + span / 2, bottom + width / 2, true); taken || err != nil {
        t.Fatal("a covered thumb accepted a press", err)
    }

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        whole, visible := original.ScrollImages(dpi), view.ScrollImages(dpi)

        if len(whole) != oneBar || len(visible) != oneBar ||
            whole[0].ControlBox != visible[0].ControlBox || whole[0].Image.Bounds() != visible[0].Image.Bounds() {
            t.Fatal("clipping changed the size or origin of the scrollbar")
        }

        start := textPixel(left + cut, dpi) - textPixel(left, dpi)
        end := textPixel(left + cut + span, dpi) - textPixel(left, dpi)
        actual := visible[0].Image

        for y := range actual.Bounds().Dy() {
            for x := range actual.Bounds().Dx() {
                got := actual.RGBAAt(x, y)

                if x >= start && x < end {
                    if got.A != transparent {
                        t.Fatalf("covered scrollbar still visible at %d,%d (%d dpi)", x, y, dpi)
                    }
                } else if want := whole[0].Image.RGBAAt(x, y); got != want {
                    t.Fatalf("clipping moved scrollbar pixels at %d,%d (%d dpi)", x, y, dpi)
                }
            }
        }
    }
}
