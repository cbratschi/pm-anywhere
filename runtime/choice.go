package pm

import (
    "image"

    "golang.org/x/image/vector"
)

// Measurements in logical pels from the Warp Directory settings reference.
// The indicator has a one-pel outer rim and a two-pel recessed inner edge.
const (
    choiceSide     = 13
    choiceLabelGap = 2
    choiceOuter    = 1
    choiceBevel    = 2
    choiceDot      = 6 // Diameter of the selected radio dot.
)

// choiceIndicator retains a WC_BUTTON state until the final display DPI is
// known. The palette comes from the PM system colors.
type choiceIndicator struct {
    radio bool
    state int
    ink   int
    dark  int
    light int
}

// choiceButton queues a checkbox, three-state button or radio indicator.
// All sizes keep the caller's logical hit rectangle and caption baseline.
func (v *ClientView) choiceButton(x, y, side, kind, state int, disabled bool) {
    ink := pmColor(clrBlack)

    if disabled {
        ink = pmColor(clrDarkGray)
    }

    if kind == bsRadioButton || kind == bsAutoRadioButton {
        v.radio(x, y, side, ink, state != unchecked)

        return
    }

    v.indicator(x, y, side, choiceIndicator{state: state, ink: ink})
}

// radio selects the filled or empty circular variant of a choice button.
func (v *ClientView) radio(x, y, side, ink int, selected bool) {
    glyph := choiceIndicator{radio: true, ink: ink}

    if selected {
        glyph.state = checked
    }

    v.indicator(x, y, side, glyph)
}

// indicator keeps the opaque and antialiased paths in the same paint order.
func (v *ClientView) indicator(x, y, side int, glyph choiceIndicator) {
    glyph.dark = pmColor(sysClrButtonDark)
    glyph.light = pmColor(sysClrButtonLight)
    v.paths = append(v.paths, controlPath{
        before: len(v.Marks),
        points: []image.Point{image.Pt(x, y), image.Pt(x + side, y + side)},
        choice: &glyph,
    })
}

// Original-size shade runs preserve the one-pel joints on Warp controls.
// A space leaves the existing face intact. The other entries are shadow,
// highlight and selectable ink. These rows are never resized.
var choiceRims = [2][choiceSide]string{{
    "------------ ",
    "-++++++++++ +",
    "-+++++++++ -+",
    "-++       --+",
    "-++       --+",
    "-++       --+",
    "-++       --+",
    "-++       --+",
    "-++       --+",
    "-++       --+",
    "-+ ---------+",
    "- ----------+",
    " +++++++++++ ",
}, {
    "   -------   ",
    "  --+++++--  ",
    " - +++    -- ",
    "--++       -+",
    "-++        -+",
    "-++        -+",
    "-+         -+",
    "-+        --+",
    "-+        --+",
    "--       --++",
    " --    --- + ",
    "  -------++  ",
    "   +++++++   ",
}}

// choiceInks overlays a tick or dot, including its gray transition pels.
var choiceInks = [2][]string{{
    "         xx",
    "        -x-",
    "        xx",
    "       -x-",
    "       xx",
    "  xxx -x-",
    "   -xxxx",
    "    -xx-",
    "     -x",
    "      -",
}, {
    "",
    "",
    "",
    "    -xx-",
    "   -xxxx-",
    "   xxxxxx",
    "   xxxxxx",
    "   -xxxx-",
    "    -xx-",
}}

// original paints a single unscaled indicator into a clipped client surface.
func (g choiceIndicator) original(dst *image.RGBA, origin image.Point) {
    const (
        checkShape = iota
        radioShape
    )

    shape := checkShape

    if g.radio {
        shape = radioShape
    }

    shades := map[rune]int{'-': g.dark, '+': g.light, 'x': g.ink}

    for _, rows := range [][]string{choiceRims[shape][:], choiceInks[shape]} {
        for y, row := range rows {
            for x, pel := range row {
                if rgb, ok := shades[pel]; ok {
                    dst.SetRGBA(origin.X + x, origin.Y + y, rasterColor(rgb))
                }
            }
        }

        if g.state != checked {
            break
        }
    }
}

// draw keeps native-scale shade boundaries exact and rasterizes contours
// directly into the destination for every other size or display density.
func (g choiceIndicator) draw(dst *image.RGBA, clip image.Rectangle, a, b image.Point, dpi int) {
    if dpi == logicalDPI && b.X - a.X == choiceSide {
        g.original(dst, a)

        if g.state != mixed {
            return
        }
    }

    scale := float32(dpi) / logicalDPI
    side := float32(b.X - a.X) * scale
    unit := side / choiceSide
    x := float32(a.X) * scale - float32(clip.Min.X)
    y := float32(a.Y) * scale - float32(clip.Min.Y)

    if g.radio {
        g.round(dst, clip, x, y, unit)

        return
    }

    //all vertices are in the original indicator's logical coordinates
    fill := func(rgb int, vertices ...image.Point) {
        pen := vector.NewRasterizer(clip.Dx(), clip.Dy())

        for i, vertex := range vertices {
            u := x + float32(vertex.X) * unit
            v := y + float32(vertex.Y) * unit

            if i == 0 {
                pen.MoveTo(u, v)
            } else {
                pen.LineTo(u, v)
            }
        }

        pen.ClosePath()
        pen.Draw(dst, clip, image.NewUniform(rasterColor(rgb)), image.Point{})
    }

    const (
        edge  = choiceOuter
        end   = choiceSide - edge
        inner = edge + choiceBevel
        far   = choiceSide - inner
    )

    if dpi != logicalDPI || b.X - a.X != choiceSide {
        fill(g.dark, image.Pt(0, 0), image.Pt(end, 0), image.Pt(end, edge),
            image.Pt(edge, edge), image.Pt(edge, end), image.Pt(0, end))
        fill(g.light, image.Pt(choiceSide, edge), image.Pt(choiceSide, choiceSide),
            image.Pt(edge, choiceSide), image.Pt(edge, end), image.Pt(end, end), image.Pt(end, edge))
        fill(g.light, image.Pt(edge, edge), image.Pt(end, edge), image.Pt(far, inner),
            image.Pt(inner, inner), image.Pt(inner, far), image.Pt(edge, end))
        fill(g.dark, image.Pt(end, edge), image.Pt(end, end), image.Pt(edge, end),
            image.Pt(inner, far), image.Pt(far, far), image.Pt(far, inner))
    }

    switch g.state {
        case checked:
            //Warp tick vertices, from the short left stroke to the top of the long stroke
            fill(g.ink, image.Pt(2, 5), image.Pt(4, 5), image.Pt(6, 7),
                image.Pt(9, 0), image.Pt(11, 0), image.Pt(6, 10))

        case mixed:
            fill(g.dark, image.Pt(inner, inner), image.Pt(far, inner), image.Pt(far, far), image.Pt(inner, far))
    }
}

// round traces the opposite highlights on the inside and outside of a
// recessed radio button. Each half is a continuous circular arc.
func (g choiceIndicator) round(dst *image.RGBA, clip image.Rectangle, x, y, unit float32) {
    const (
        center = choiceSide / 2.0
        outer  = choiceSide / 2.0
        inner  = outer - choiceOuter
        hole   = inner - choiceOuter
    )

    pen := vector.NewRasterizer(clip.Dx(), clip.Dy())
    drawArc := func(edge, radius float32, part, rgb int) {
        pen.Reset(clip.Dx(), clip.Dy())
        traceCircle(pen, x + center * unit, y + center * unit, edge * unit, radius * unit, part)
        pen.ClosePath()
        pen.Draw(dst, clip, image.NewUniform(rasterColor(rgb)), image.Point{})
    }

    drawArc(outer, inner, leadingArc, g.dark)
    drawArc(outer, inner, trailingArc, g.light)
    drawArc(inner, hole, leadingArc, g.light)
    drawArc(inner, hole, trailingArc, g.dark)

    if g.state == checked {
        drawArc(choiceDot / 2.0, 0, filledDisk, g.ink)
    }
}
