package pm

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "testing"
)

// TestInversionLayers compares interactive overlays with a direct pixel
// complement. The top edge cuts through an icon, a line and a glyph.
// At 150% two rounded corners share a device pixel but invert it only once.
func TestInversionLayers(t *testing.T) {
    const (
        width      = 79 // Client extent in pels.
        height     = 27
        first      = 5 // Left and top edges start on odd pels.
        stroke     = 1
        second     = first + stroke
        extent     = 15 // Height of the clipped vertical edge.
        side       = 14 // Retained icon extent.
        labelLeft  = 22
        background = 0x184b84
        line       = 0xe08010
    )

    icon := image.NewRGBA(image.Rect(0, 0, side, side))
    blue := color.RGBA{B: 255, A: 255}
    yellow := color.RGBA{R: 255, G: 255, A: 255}

    draw.Draw(icon, icon.Rect, image.NewUniform(blue), image.Point{}, draw.Src)
    draw.Draw(icon, image.Rect(side / 2, 0, side, side), image.NewUniform(yellow), image.Point{}, draw.Src)

    label := CaptionRun("Inverting")
    label.X = labelLeft
    view := ClientView{
        Width:  width,
        Height: height,
        Marks: []Mark{
            {W: width, H: height, RGB: background},
            {X: side, W: stroke, H: height, RGB: line},
        },
        Icons: []IconRun{{artwork: icon, Source: icon.Rect, W: side, H: side}},
        Runs:  []TextRun{label},
    }

    // Independent endpoint measurements at 100%, 150% and 150% Retina.
    samples := []struct {
        dpi, start, next, end, weight, right, bottom int
    }{
        {96, 5, 6, 21, 1, 79, 27},
        {144, 8, 9, 32, 2, 119, 41},
        {288, 15, 18, 63, 3, 237, 81},
    }

    for _, sample := range samples {
        bounds := image.Rect(0, 0, sample.right, sample.bottom)
        base := image.NewRGBA(bounds)
        actual := image.NewRGBA(bounds)
        snapshot := image.NewRGBA(bounds)
        view.Outline = nil

        view.PaintAtDPI(base, sample.dpi)
        copy(actual.Pix, base.Pix)

        view.Outline = []Mark{
            {X: first, Y: first, W: width - first, H: stroke, RGB: rgbMask},
            {X: first, Y: second, W: stroke, H: extent, RGB: rgbMask},
        }

        for layer := range view.InversionLayers(sample.dpi) {
            draw.Draw(actual, layer.Rect, layer, layer.Rect.Min, draw.Over)
        }

        view.PaintAtDPI(snapshot, sample.dpi)

        if !bytes.Equal(snapshot.Pix, actual.Pix) {
            t.Fatalf("interactive layers differ from the snapshot at %d DPI", sample.dpi)
        }

        top := image.Rect(sample.start, sample.start, sample.right, sample.start + sample.weight)
        left := image.Rect(sample.start, sample.next, sample.start + sample.weight, sample.end)

        if at := base.RGBAAt(sample.start, sample.start); at != blue {
            t.Fatalf("missing icon at %d DPI, got %v", sample.dpi, at)
        }

        crossedGlyph := false

        for y := range sample.bottom {
            for x := range sample.right {
                at := image.Pt(x, y)
                expected := base.RGBAAt(x, y)

                if at.In(top) || at.In(left) {
                    if x > labelLeft * sample.dpi / logicalDPI && expected != rasterColor(background) {
                        crossedGlyph = true
                    }

                    expected.R, expected.G, expected.B = ^expected.R, ^expected.G, ^expected.B
                }

                if got := actual.RGBAAt(x, y); got != expected {
                    t.Fatalf("at %d DPI %v, got %v, want %v", sample.dpi, at, got, expected)
                }
            }
        }

        if !crossedGlyph {
            t.Fatalf("test outline missed the glyphs at %d DPI", sample.dpi)
        }
    }
}

// TestInversionArea checks the number of pixels passed to either host.
// A large drag must never allocate its transparent interior just to show
// a one-pel outline. Fractional scaling must leave no overlapping layers.
func TestInversionArea(t *testing.T) {
    const (
        width  = 950 // Typical logical client at desktop density.
        height = 512
        stroke = 1 // One logical PM pel on all sides.
        scaled = logicalDPI * 3 / 2
        retina = 2 * scaled
        sides  = 4 // At most one image per edge for this unclipped border.
    )

    bounds := image.Rect(0, 0, width, height)
    border := borderParts(bounds, stroke, stroke)
    view := ClientView{Width: width, Height: height, Outline: inverseMarks(nil, border, bounds, 0, 0)}

    for _, dpi := range []int{logicalDPI, scaled, retina} {
        var bands []image.Rectangle

        area := 0

        for layer := range view.InversionLayers(dpi) {
            for _, band := range bands {
                if layer.Rect.Overlaps(band) {
                    t.Fatalf("overlapping tracking bands %v and %v", band, layer.Rect)
                }
            }

            bands = append(bands, layer.Rect)
            area += layer.Rect.Dx() * layer.Rect.Dy()
        }

        device := view.deviceClient(dpi)
        maximum := 2 * (device.Dx() + device.Dy()) * textPixel(stroke, dpi)

        if len(bands) != sides || area > maximum {
            t.Fatalf("%d dpi sent %d pixels in %v, perimeter limit %d", dpi, area, bands, maximum)
        }
    }
}

// TestInversionLimits rejects malformed densities or surfaces before allocating a layer.
func TestInversionLimits(t *testing.T) {
    const shortfall = 1 // A single DPI step past either supported boundary.

    view := ClientView{
        Width:   maxSurfaceAxis,
        Height:  maxSurfaceAxis,
        Outline: []Mark{{W: maxSurfaceAxis, H: maxSurfaceAxis, RGB: rgbMask}},
    }

    for layer := range view.InversionLayers(logicalDPI) {
        t.Fatal("oversized layer", layer.Rect)
    }

    view.Width, view.Height = choiceSide, choiceSide

    for _, dpi := range []int{logicalDPI - shortfall, maxControlDPI + shortfall} {
        for layer := range view.InversionLayers(dpi) {
            t.Fatal("unsupported density", dpi, layer.Rect)
        }
    }
}
