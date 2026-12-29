package pm

import (
    "image"
    "image/draw"
    "slices"
)

// pictureOverlay retains reversible device rectangles above a bitmap child.
// The source stays immutable so that erasing a selection restores every pixel.
type pictureOverlay struct {
    source *Drawing
    result *Drawing
    parts  []image.Rectangle // Top-left pixel coordinates in the displayed bitmap.
}

// invertPicture applies FM_INVERT on the image window. Painting the same
// rectangle a second time cancels it even if the pointer has reversed course.
func (p *Presentation) invertPicture(h int, part image.Rectangle) bool {
    const fmInvert = 12 // FM_INVERT complements the destination.

    if p.drawingWindow(h) != p.bandTarget || p.Drawing == nil || p.values[pair{h, psMix}] != fmInvert {
        return false
    }

    src := p.Drawing
    bounds := src.Image.Bounds()

    if bounds.Dx() != src.W || bounds.Dy() != src.H {
        return false
    }

    r := image.Rect(part.Min.X, src.H - part.Max.Y, part.Max.X, src.H - part.Min.Y)
    r = r.Add(bounds.Min).Intersect(bounds)

    if r.Empty() {
        return true
    }

    o := &p.overlay

    if o.source != src {
        *o = pictureOverlay{source: src}
    }

    if i := slices.Index(o.parts, r); i >= 0 {
        o.parts = slices.Delete(o.parts, i, i + 1)
    } else if len(o.parts) < 256 {
        o.parts = append(o.parts, r)
    }

    o.result = nil

    p.paintSerial++

    return true
}

// DisplayDrawing returns the image and all reversible marks made by the
// application. Cache the composed bitmap until a mark or the source changes.
func (p *Presentation) DisplayDrawing() *Drawing {
    o := &p.overlay

    if o.source != p.Drawing {
        *o = pictureOverlay{}
    }

    if len(o.parts) == 0 {
        return p.Drawing
    }

    if o.result != nil {
        return o.result
    }

    result := *p.Drawing
    bounds := result.Image.Bounds()
    dst := image.NewRGBA(bounds)

    draw.Draw(dst, bounds, result.Image, bounds.Min, draw.Src)

    for _, part := range o.parts {
        for y := part.Min.Y; y < part.Max.Y; y++ {
            offset := dst.PixOffset(part.Min.X, y)
            row := dst.Pix[offset : offset + 4 * part.Dx()]

            for x := 0; x < len(row); x += 4 {
                row[x] ^= 255
                row[x + 1] ^= 255
                row[x + 2] ^= 255
            }
        }
    }

    result.Image = dst
    o.result = &result

    return o.result
}
