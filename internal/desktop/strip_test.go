package desktop

import (
    "image"
    "image/color"
    "testing"

    "pmanywhere/internal/pmfont"
    pm "pmanywhere/runtime"
)

// TestDevicePlacement checks a clipped overlay whose absolute device
// origin lies halfway through a Tk point in both dimensions.
func TestDevicePlacement(t *testing.T) {
    const (
        retina = 2 // Physical pixels per Tk canvas point.
        stroke = 3 // One 150% PM stroke on the Retina backing store.
    )

    origin := image.Pt(15, 21)
    size := image.Pt(51, stroke)
    source := image.NewRGBA(image.Rectangle{Min: origin, Max: origin.Add(size)})
    first := color.RGBA{R: 255, A: 255}
    last := color.RGBA{G: 255, A: 255}

    source.SetRGBA(origin.X, origin.Y, first)
    source.SetRGBA(source.Rect.Max.X - 1, source.Rect.Max.Y - 1, last)

    position, anchor := placeDevice(origin, size, retina)
    layer := position.padded(source)
    start := origin.Sub(anchor.Mul(retina))
    end := start.Add(size).Sub(image.Pt(1, 1))

    if anchor != image.Pt(7, 10) || start != image.Pt(1, 1) ||
        layer.Rect.Size() != position.points.Mul(retina) ||
        layer.RGBAAt(start.X, start.Y) != first || layer.RGBAAt(end.X, end.Y) != last ||
        layer.RGBAAt(0, 0) != (color.RGBA{}) {
        t.Fatalf("overlay at %v, bounds %v, position %+v", anchor, layer.Rect, position)
    }
}

// TestPlaceStrip verifies physical glyph origins at both sides of the
// window edge. Half a point of padding must never stretch a glyph.
func TestPlaceStrip(t *testing.T) {
    const (
        retina = 2 // Device pixels in a Tk point.
        first  = 3 // Odd origins expose rounding at fractional zoom.
        second = 5
    )

    // The coordinates below come from a three-by-five pel displacement
    // in PM space at 100%, 125%, 150% and 200%. Half pixels round outward.
    cases := []struct {
        dpi      int
        expected image.Point
    }{
        {96, image.Pt(6, 10)},
        {120, image.Pt(8, 13)},
        {144, image.Pt(9, 15)},
        {192, image.Pt(12, 20)},
    }

    var painter pmfont.Painter

    for _, c := range cases {
        budget := pm.TextPixelBudget
        run, ok := pm.CaptionRun("A tall label").Strip(c.dpi * retina, &budget)

        if !ok {
            t.Fatal("could not reserve caption pixels")
        }

        reference := run.Draw(&painter)

        for _, point := range []image.Point{image.Pt(first, second), image.Pt(-first, -second)} {
            key, anchor := placeStrip(run, point.X, point.Y, c.dpi)
            origin := anchor.Mul(retina).Add(key.offset)
            want := c.expected

            if point.X < 0 {
                want = want.Mul(-1)
            }

            if origin != want || key.backing != key.points.Mul(retina) {
                t.Fatalf("at %d dpi, origin %v, want %v, placement %+v", c.dpi, origin, want, key)
            }

            raster := key.raster(&painter)

            if !reference.Rect.Add(key.offset).In(raster.Rect) {
                t.Fatalf("clipped strip at %d dpi with offset %v", c.dpi, key.offset)
            }

            for y := range raster.Rect.Dy() {
                for x := range raster.Rect.Dx() {
                    expected := reference.RGBAAt(x - key.offset.X, y - key.offset.Y)

                    if raster.RGBAAt(x, y) != expected {
                        t.Fatalf("glyph ink or padding changed at %d dpi, (%d, %d)", c.dpi, x, y)
                    }
                }
            }
        }
    }
}
