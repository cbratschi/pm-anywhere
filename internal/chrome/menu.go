package chrome

import (
    "image"
    "image/color"
    "image/draw"
)

// MenuCell is the side of the conditional cascade button in PM logical
// pixels. A regular cascade uses the same arrow on a transparent cell.
const MenuCell = 18

// MenuArrow draws the PM cascade glyph at the requested pixel density.
// The File Open illustrations in the OS/2 PMView help show a dark stem,
// a shadow and a highlighted tip. The default action has a recessed frame
// that keeps its gray face even when the label is selected.
func MenuArrow(size int, conditional bool) *image.NRGBA {
    const (
        dark        = 2 // Grayscale levels in the OS/2 screen capture.
        shadow      = 130
        face        = 206
        highlight   = 254
        rim         = 1 // Width of each bevel in PM pixels.
        arrowHeight = 12
        arrowWidth  = arrowHeight / 2
        tip         = arrowWidth - 1
        stem        = (MenuCell - arrowWidth) / 2 + rim
        top         = (MenuCell - arrowHeight) / 2
    )

    im := image.NewNRGBA(image.Rect(0, 0, size, size))
    px := func(n int) int {
        return (n * size + MenuCell / 2) / MenuCell
    }
    fill := func(left, top, right, bottom int, gray uint8) {
        area := image.Rect(px(left), px(top), px(right), px(bottom))

        draw.Draw(im, area, image.NewUniform(color.Gray{Y: gray}), image.Point{}, draw.Src)
    }

    if conditional {
        inner := MenuCell - rim
        inset := rim * 2

        fill(0, 0, MenuCell, MenuCell, highlight)
        fill(0, 0, inner, inner, shadow)
        fill(rim, rim, inner - rim, inner - rim, highlight)
        fill(inset, inset, inner - rim, inner - rim, face)
    }

    for row := range arrowHeight {
        y := top + row
        end := stem + min(row, arrowHeight - row - 1, tip)

        if end > stem {
            fill(stem, y, stem + rim, y + rim, dark)
            fill(stem + rim, y, end, y + rim, shadow)
        }

        fill(end, y, end + rim, y + rim, highlight)
    }

    return im
}
