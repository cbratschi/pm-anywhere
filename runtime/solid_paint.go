package pm

import (
    "image"
    "image/color"
)

// fillRGBA replaces a solid rectangle just like draw.Src with a uniform
// premultiplied color. Clip in device coordinates and leave any padding or
// neighboring pixels in the parent of a subimage untouched.
func fillRGBA(dst *image.RGBA, bounds image.Rectangle, ink color.RGBA) {
    area := bounds.Intersect(dst.Rect)

    if area.Empty() {
        return
    }

    start := dst.PixOffset(area.Min.X, area.Min.Y)
    width := area.Dx() * rgbaPixelBytes
    rows := area.Dy()

    if width == dst.Stride {
        //the entire scanline belongs to this fill
        width *= rows
        rows = 1
    }

    row := dst.Pix[start : start + width]
    row[0], row[1], row[2], row[3] = ink.R, ink.G, ink.B, ink.A

    for n := rgbaPixelBytes; n < len(row); {
        n += copy(row[n:], row[:n])
    }

    for y := 1; y < rows; y++ {
        start += dst.Stride

        copy(dst.Pix[start:start + width], row)
    }
}
