package pm

import (
    "image"
    "image/draw"
    "strings"

    "pmanywhere/internal/pmfont"
)

// PMWIN.H selection presentation parameters and their system defaults.
const (
    ppHiliteForegroundColor      = 5   // PP_HILITEFOREGROUNDCOLOR
    ppHiliteForegroundColorIndex = 6   // PP_HILITEFOREGROUNDCOLORINDEX
    ppHiliteBackgroundColor      = 7   // PP_HILITEBACKGROUNDCOLOR
    ppHiliteBackgroundColorIndex = 8   // PP_HILITEBACKGROUNDCOLORINDEX
    sysClrWindowText             = -17 // SYSCLR_WINDOWTEXT
    sysClrHiliteBackground       = -32 // SYSCLR_HILITEBACKGROUND
    sysClrHiliteForeground       = -33 // SYSCLR_HILITEFOREGROUND
    sysClrFieldBackground        = -42 // SYSCLR_FIELDBACKGROUND
)

// editorColors resolves the four PM brushes for normal and selected cells.
type editorColors struct {
    ink, paper                 int
    selectedInk, selectedPaper int
}

// editorColors returns the same PM color values during focus and idle paints.
func (p *Presentation) editorColors(h int) editorColors {
    brush := func(direct, indexed, fallback int) int {
        if rgb, found := p.presentationColor(h, direct, indexed); found {
            return rgb
        }

        return p.systemColor(fallback)
    }

    //PP_BACKGROUNDCOLOR on a dialog describes the surrounding client surface
    paper, set := p.localColor(h, ppBackgroundColor, ppBackgroundColorIndex)

    if !set {
        paper = p.systemColor(sysClrFieldBackground)
    }

    return editorColors{
        ink:           brush(ppForegroundColor, ppForegroundColorIndex, sysClrWindowText),
        paper:         paper,
        selectedInk:   brush(ppHiliteForegroundColor, ppHiliteForegroundColorIndex, sysClrHiliteForeground),
        selectedPaper: brush(ppHiliteBackgroundColor, ppHiliteBackgroundColorIndex, sysClrHiliteBackground),
    }
}

// Brushes supplies the packed RGB foreground for the caret and background
// for any uncovered area of the host's non-focusable overlay.
func (p *EditorLayout) Brushes() (int, int) {
    return p.colors.ink, p.colors.paper
}

// visibleRun clips before decoding so megabyte lines allocate only their
// visible cells. Retain a neighbor for optical positioning at the edge.
func (p *EditorLayout) visibleRun(row int) (TextRun, int) {
    start, stop := p.rows.starts[row], p.end(row)
    first := max(start, p.nearest(row, p.px(p.margin.X)) - 1)
    last := min(stop, p.nearest(row, p.px(p.size.X - p.margin.X)) + 1)

    if first >= last {
        return TextRun{}, 0
    }

    glyphs := decode([]byte(p.rows.text[first:last]))
    run := TextRun{
        Window:   p.handle,
        Text:     strings.ReplaceAll(glyphs, "\t", mleTab),
        Color:    clrBlack,
        resolved: p.colors.ink + 1,
        Font:     p.face,
    }

    return run, p.edge(row, first) + p.px(run.Left())
}

// selection returns only the selected portion of a visual row, including
// one visible cell for a selected hard line break.
func (p *EditorLayout) selection(row, lo, hi int) image.Rectangle {
    a, b := max(lo, p.rows.starts[row]), min(hi, p.end(row))

    if a > b || lo == hi {
        return image.Rectangle{}
    }

    right := p.edge(row, b)

    if hi > b && row + 1 < len(p.rows.starts) && p.end(row) < p.rows.starts[row + 1] {
        right += p.px(p.rows.metrics.Average)
    }

    return image.Rect(p.edge(row, a), p.lineY(row), right, p.lineY(row + 1))
}

// Draw paints the visible glyphs once with the normal PM strip painter.
// Selection recolors that same coverage mask without breaking neighbor
// positioning. The layer begins at Interior().Min. The remainder of a
// large blank editor uses the same opaque paper color on both hosts.
func (p *EditorLayout) Draw(painter *pmfont.Painter) *image.RGBA {
    interior := p.Interior()
    last := min(len(p.rows.starts), p.top + p.visibleRows())
    left, right := p.face.Overhang()
    width := p.rows.widest + p.rows.metrics.Average + left + right
    bounds := interior

    if p.multi || p.style & entryAlignment == 0 {
        bounds.Max.X = min(bounds.Max.X, p.rowOrigin(p.top) + p.px(width))
    }

    bounds.Max.Y = min(bounds.Max.Y, p.lineY(last))

    if bounds.Empty() || bounds.Dx() > maxControlPixels / bounds.Dy() {
        return nil
    }

    view := image.NewRGBA(bounds)
    paper := image.NewUniform(rasterColor(p.colors.paper))
    selected := image.NewUniform(rasterColor(p.colors.selectedPaper))
    inverse := image.NewUniform(rasterColor(p.colors.selectedInk))
    lo, hi := p.guestPosition(min(p.Anchor, p.Cursor)), p.guestPosition(max(p.Anchor, p.Cursor))
    budget := maxControlPixels

    draw.Draw(view, bounds, paper, image.Point{}, draw.Src)

    for row := p.top; row < last; row++ {
        run, x := p.visibleRun(row)
        mark := p.selection(row, lo, hi).Intersect(bounds)
        strip, ok := run.Strip(p.dpi, &budget)

        var glyphs *image.RGBA

        origin := image.Pt(x, p.lineY(row))

        if ok {
            glyphs = strip.Draw(painter)
            target := glyphs.Bounds().Add(origin).Intersect(bounds)

            draw.Draw(view, target, glyphs, target.Min.Sub(origin), draw.Over)
        }

        if !mark.Empty() {
            draw.Draw(view, mark, selected, image.Point{}, draw.Src)

            if glyphs != nil {
                draw.DrawMask(view, mark, inverse, image.Point{}, glyphs, mark.Min.Sub(origin), draw.Over)
            }
        }
    }

    view.Rect = view.Rect.Sub(bounds.Min)

    return view
}
