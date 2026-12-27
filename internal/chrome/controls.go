// Package chrome renders PM frame controls for the desktop and browser hosts.
package chrome

import (
    "image"
    "image/color"
    "image/draw"
)

// ToolMenu identifies the recessed triangle on a PM palette's system button.
const ToolMenu = "system"

// toolMenu draws the two edges of the PM drop arrow and its baseline. Each
// row is a logical pixel mask, with highlights and shadows swapped on press.
func toolMenu(theme string, size int, down bool) *image.NRGBA {
    const (
        highlight = 255 // White bevel on Warp and eComStation.
        shadow    = 128 // CLR_DARKGRAY
        warpFace  = 204
        ecsFace   = 215
    )

    rows := [...]string{
        "wwwwwwwwwww.",
        "w.........ss",
        ".w.......ss.",
        "..w.....ss..",
        "...w...ss...",
        "....w.ss....",
        ".....ws.....",
        "............",
        "............",
        "wwwwwwwwwwws",
        "wsssssssssss",
    }
    im := image.NewNRGBA(image.Rect(0, 0, size, size))
    face := uint8(warpFace)
    hi, lo := uint8(highlight), uint8(shadow)

    if theme == "ecs" {
        face = ecsFace
    }

    if down {
        hi, lo = lo, hi
    }

    draw.Draw(im, im.Bounds(), image.NewUniform(color.Gray{Y: face}), image.Point{}, draw.Src)

    const cell = 18 // Logical side length of the standard Warp title control.

    edge := func(n int) int {
        return (n * size + cell / 2) / cell
    }
    left, top := (cell - len(rows[0])) / 2, (cell - len(rows)) / 2

    for y, row := range rows {
        for x, pixel := range row {
            if pixel == '.' {
                continue
            }

            shade := hi

            if pixel == 's' {
                shade = lo
            }

            rect := image.Rect(edge(left + x), edge(top + y), edge(left + x + 1), edge(top + y + 1))

            draw.Draw(im, rect, image.NewUniform(color.Gray{Y: shade}), image.Point{}, draw.Src)
        }
    }

    return im
}

// Control draws the normal or pressed face at the host's physical pixel size.
// Warp 3 has two boxed controls. Warp 4 and CandyBarZ use three bevels.
// The caller omits the close button in Warp 3 mode.
func Control(theme, kind string, size int, down bool) *image.NRGBA {
    if kind == ToolMenu {
        return toolMenu(theme, size, down)
    }

    if theme == "ecs" {
        return ecsControl(kind, size, down)
    }

    im := image.NewNRGBA(image.Rect(0, 0, size, size))
    // Snap each edge to a pixel boundary so bevels remain crisp at fractional DPI.
    edge := func(p int) int { return (p * size + 9) / 18 }
    fill := func(x, y, w, h int, shade uint8) {
        rect := image.Rect(edge(x), edge(y), edge(x + w), edge(y + h))

        draw.Draw(im, rect, image.NewUniform(color.Gray{Y: shade}), image.Point{}, draw.Src)
    }

    outline := func(x, y, n int, hi, lo uint8) {
        fill(x, y, 1, n, hi)
        fill(x, y, n, 1, hi)
        fill(x + n - 1, y, 1, n, lo)
        fill(x, y + n - 1, n, 1, lo)
    }

    const face = 204

    fill(0, 0, 18, 18, face)

    hi, lo, d := uint8(255), uint8(85), 0

    if theme == "warp3" {
        lo = 112
    }

    if down {
        hi, lo, d = lo, hi, 1
    }

    if theme == "warp3" {
        outline(0, 0, 18, hi, lo)

        box := func(x, y, n int) {
            fill(x, y, n, n, face)
            outline(x, y, n, 21, 21)
            outline(x + 1, y + 1, n - 2, 255, 128)
        }

        switch kind {
            case "min":
                box(7 + d, 7 + d, 4)

            case "max":
                box(5 + d, 5 + d, 8)

            case "restore":
                box(7 + d, 3 + d, 8)
                box(3 + d, 7 + d, 8)
        }

        return im
    }

    if kind == "restore" {
        outline(6 + d, 2 + d, 10, hi, lo)
        fill(2 + d, 6 + d, 10, 10, face)
        outline(2 + d, 6 + d, 10, hi, lo)

        return im
    }

    n := 13

    if kind == "min" {
        n = 7
    }

    x := (18 - n) / 2 + d

    outline(x, x, n, hi, lo)
    outline(x + 2, x + 2, n - 4, lo, hi)

    if kind == "close" {
        for i := 1; i < n - 1; i++ {
            y := x + n - 1 - i

            fill(x + i, y - 1, 1, 1, hi)
            fill(x + i, y, 1, 1, face)
            fill(x + i, y + 1, 1, 1, lo)
        }
    }

    return im
}
