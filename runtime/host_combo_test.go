package pm

import (
    "bytes"
    "image"
    "math"
    "testing"
)

// TestHostComboAtDPI compares the closed field with a PM dialog control
// and checks that its selection area stays in logical pels at every scale.
func TestHostComboAtDPI(t *testing.T) {
    const (
        comboID  = 118                // Dialog control used by TestComboWarpEdges.
        origin   = 0                  // The field fills the reference client.
        width    = 123                // Odd width exercises fractional edge rounding.
        height   = 20                 // Warp Directory settings drop-down height.
        rim      = 2                  // Inner and outer bevels, in logical pels.
        textTop  = 3                  // Static field begins one pel below the bevel.
        trailing = 19                 // Arrow strip and right text inset.
        scaled   = logicalDPI * 3 / 2 // 150% zoom.
        retina   = logicalDPI * 2     // Two device pixels per PM pel.
    )

    want := image.Rect(rim, textTop, width - trailing, height - rim)

    for _, theme := range []string{"warp3", "warp4", "ecs"} {
        p := newPresentation()
        p.warp3 = theme == "warp3"
        p.ecs = theme == "ecs"
        handle := p.addSystemControl(comboID, wcComboBox, cbsDropdownList, "", origin, origin, width, height)
        view := ClientView{Width: width, Height: height}

        p.drawItem(&view, p.controls[handle].dialogItem)

        for _, dpi := range []int{logicalDPI, scaled, retina} {
            guest := view.ControlLayer(dpi)
            host, text := HostComboAtDPI(theme, width, height, dpi)

            if host == nil || guest == nil || host.Rect != guest.Rect || !bytes.Equal(host.Pix, guest.Pix) {
                t.Fatalf("%s at %d dpi differs from WC_COMBOBOX", theme, dpi)
            }

            if text != want {
                t.Fatalf("%s at %d dpi has text area %v, want %v", theme, dpi, text, want)
            }
        }
    }
}

// TestHostComboBounds rejects a missing text area, a clipped arrow and
// invalid surfaces before computing coordinates with untrusted dimensions.
func TestHostComboBounds(t *testing.T) {
    const (
        noText        = comboArrowStrip + 2 * comboRim
        minimumWidth  = noText + 1 // A single logical pel of text paper.
        minimumHeight = 2 * comboRim + systemArrowHeight
    )

    layer, text := HostComboAtDPI("warp4", minimumWidth, minimumHeight, logicalDPI)

    if layer == nil || text.Empty() {
        t.Fatal("smallest complete field rejected")
    }

    for _, field := range []struct{ width, height, dpi int }{
        {noText, minimumHeight, logicalDPI},
        {minimumWidth, minimumHeight - 1, logicalDPI},
        {minimumWidth, minimumHeight, logicalDPI - 1},
        {minimumWidth, minimumHeight, maxControlDPI + 1},
        {math.MinInt, minimumHeight, logicalDPI},
        {minimumWidth, math.MaxInt, logicalDPI},
        {maxSurfaceAxis, minimumHeight, maxControlDPI},
    } {
        layer, text := HostComboAtDPI("warp4", field.width, field.height, field.dpi)

        if layer != nil || text != (image.Rectangle{}) {
            t.Fatalf("accepted incomplete or oversized field %+v", field)
        }
    }
}
