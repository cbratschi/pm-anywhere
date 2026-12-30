package pm

import (
    "image"
    "image/color"
    "math"
    "testing"
)

// TestDeviceRadioShades checks samples on the inner and outer antialiased
// rims. The reference raster rounds the float32 radii products before the
// center translation, as on WebAssembly and machines without fused arithmetic.
func TestDeviceRadioShades(t *testing.T) {
    const (
        narrow = logicalDPI * 5 / 4 // 125 percent with a fractional top edge.
        retina = logicalDPI * 3     // 150 percent on a double-density display.
    )

    //fixture rows specify the logical top, a device pixel and its exact gray level
    samples := []struct {
        dpi, top int
        at       image.Point
        shade    uint8
    }{
        {narrow, 3, image.Pt(12, 7), 180},
        {retina, 0, image.Pt(31, 7), 209},
        {retina, 0, image.Pt(29, 9), 179},
    }

    p := newPresentation()

    for _, sample := range samples {
        v := ClientView{Width: choiceSide, Height: sample.top + choiceSide}

        v.fillControl(0, 0, v.Width, v.Height, p.controlFace())
        v.choiceButton(0, sample.top, choiceSide, bsRadioButton, unchecked, false)

        layer := v.ControlLayer(sample.dpi)
        got := layer.RGBAAt(sample.at.X, sample.at.Y)
        want := color.RGBA{R: sample.shade, G: sample.shade, B: sample.shade, A: math.MaxUint8}

        if got != want {
            t.Errorf("%d DPI at %v: got %v, want %v", sample.dpi, sample.at, got, want)
        }
    }
}
