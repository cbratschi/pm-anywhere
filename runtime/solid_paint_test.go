package pm

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "testing"
)

// TestSolidPaint compares complete scanlines and padded subimages against
// draw.Src. The parent includes guard pixels on every side of the clip.
func TestSolidPaint(t *testing.T) {
    //negative coordinates and odd widths exercise nonzero offsets and short row tails
    parent := image.Rect(-13, -5, 16, 12)
    clip := image.Rect(-7, -2, 10, 8)
    rects := []image.Rectangle{
        parent,
        image.Rect(-4, -1, 4, 3),
        image.Rect(9, 7, 14, 12),
        image.Rect(11, 8, 16, 12),
        {},
    }
    inks := []color.RGBA{
        {},
        {R: 7, G: 19, B: 93, A: 127},
        {R: 231, G: 52, B: 9, A: byteMask},
    }

    for _, bounds := range []image.Rectangle{parent, clip} {
        for _, area := range rects {
            for _, ink := range inks {
                got := image.NewRGBA(parent)
                want := image.NewRGBA(parent)

                for i := range got.Pix {
                    got.Pix[i] = byte(i)
                }

                copy(want.Pix, got.Pix)
                fillRGBA(got.SubImage(bounds).(*image.RGBA), area, ink)
                draw.Draw(want.SubImage(bounds).(*image.RGBA), area, image.NewUniform(ink), image.Point{}, draw.Src)

                if !bytes.Equal(got.Pix, want.Pix) {
                    t.Fatalf("solid color %v at %v clipped to %v differs from draw.Src", ink, area, bounds)
                }
            }
        }
    }
}

// TestClientPaintDamage checks the dotted focus and clipped button edges at
// fractional scale. Damage must not restart either the dashes or the bevel.
func TestClientPaintDamage(t *testing.T) {
    const (
        dpi     = logicalDPI + logicalDPI / 2 // 150 percent UI scaling.
        repeats = 10                        // Average steady-state allocation across repeated repairs.
    )

    view := paintBenchmarkClient()
    bounds := view.deviceClient(dpi)
    full := image.NewRGBA(bounds)
    repaired := image.NewRGBA(bounds)

    //split the first row inside the second button's dotted focus
    split := image.Pt(171, 29)
    clip := image.Rectangle{Min: split, Max: bounds.Max}
    part := repaired.SubImage(clip).(*image.RGBA)

    view.PaintAtDPI(full, dpi)

    allocations := testing.AllocsPerRun(repeats, func() {
        view.PaintAtDPI(part, dpi)
    })

    if allocations != 0 {
        t.Fatalf("a retained control repaint allocated %.1f objects", allocations)
    }

    clearRegion := image.NewUniform(color.RGBA{})

    draw.Draw(full, image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, split.Y), clearRegion, image.Point{}, draw.Src)
    draw.Draw(full, image.Rect(bounds.Min.X, split.Y, split.X, bounds.Max.Y), clearRegion, image.Point{}, draw.Src)

    if !bytes.Equal(full.Pix, repaired.Pix) {
        t.Fatal("partial repaint moved a focus stroke, clipped a bevel or wrote outside the damage")
    }
}
