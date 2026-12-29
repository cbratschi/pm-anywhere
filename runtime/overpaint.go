package pm

import (
    "image"
    "slices"

    "pmanywhere/internal/pmfont"
)

// dropCoveredContent removes complete foreground objects overwritten by
// opaque PM drawing. The area is in bottom-left device coordinates.
func (p *Presentation) dropCoveredContent(h int, area image.Rectangle) {
    p.inversions.overwrite(h, area)

    if len(p.Labels) != 0 {
        p.dropCoveredText(h, area)
    }

    if len(p.icons) != 0 {
        p.dropCoveredIcons(h, area)
    }
}

// destination returns the device rectangle of a retained pointer copy.
func (icon IconRun) destination() image.Rectangle {
    return image.Rect(icon.X, icon.Y, icon.X + icon.W, icon.Y + icon.H)
}

// copyIconRun replaces the full SRCCOPY destination. Keep independent
// copies in order as long as no newer image overlaps the target.
func (p *Presentation) copyIconRun(icon IconRun) {
    area := icon.destination()

    p.inversions.overwrite(icon.Window, area)

    for i := len(p.icons) - 1; i >= 0; i-- {
        old := p.icons[i]

        if old.Window != icon.Window || !old.destination().Overlaps(area) {
            continue
        }

        if old.destination() == area {
            p.icons[i] = icon

            p.paintSerial++

            return
        }

        break
    }

    p.dropCoveredIcons(icon.Window, area)

    if len(p.icons) < maxIconRuns {
        p.icons = append(p.icons, icon)

        p.paintSerial++
    }
}

// dropCoveredIcons retires complete destination copies, preserving a
// different HWND, a partially covered image and previous host snapshots.
func (p *Presentation) dropCoveredIcons(h int, area image.Rectangle) {
    kept := p.icons[:0]

    for _, icon := range p.icons {
        if icon.Window == h && icon.destination().In(area) {
            continue
        }

        kept = append(kept, icon)
    }

    clear(p.icons[len(kept):])

    p.icons = kept
}

// glyphCell gives the bounding cell of horizontal PM text in window pels.
func (r TextRun) glyphCell() image.Rectangle {
    left := r.Left()

    return image.Rect(left, r.Y, left + r.Width(), r.Y + r.Font.Metrics().Height())
}

// textCoverage reports whether a draw can touch the active PS clip and
// whether that clip covers the entire glyph cell. A partial update cannot
// replace a previous full draw. Rotated runs require a different baseline.
func (p *Presentation) textCoverage(space int, run TextRun) (visible, complete bool) {
    parts, clipped := p.drawingClip(space)

    if !clipped {
        return true, true
    }

    if run.Font.Vertical {
        return len(parts) != 0, false
    }

    cell := run.glyphCell()

    for _, part := range parts {
        if cell.Overlaps(part) {
            if cell.In(part) {
                return true, true
            }

            visible = true
        }
    }

    return visible, false
}

// replaceGlyphs removes a previous draw of precisely the same glyphs under
// foreground overpaint. Return true when the new draw needs no further
// retention. Destructive mixes and partial clips never use this shortcut.
func (p *Presentation) replaceGlyphs(space int, run TextRun) bool {
    mix := p.values[pair{space, psMix}]

    if mix != defaultMix && mix != mixOverpaint {
        return false
    }

    for i := len(p.Labels) - 1; i >= 0; i-- {
        old := p.Labels[i]

        if old.Window != run.Window || old.X != run.X || old.Y != run.Y ||
            old.Align != run.Align || old.clipWidth != run.clipWidth ||
            old.Text != run.Text || old.Font != run.Font {
            continue
        }

        if i == len(p.Labels) - 1 && old.RGB() == run.RGB() {
            p.Labels[i] = run

            return true
        }

        p.Labels = slices.Delete(p.Labels, i, i + 1)

        return old.RGB() != run.RGB() && p.glyphsErased(run)
    }

    return false
}

// glyphsErased detects a common direct-PS operation. An application removes
// a label by drawing the same glyphs in the underlying surface color. Other
// text, artwork and nonuniform backgrounds can make the second draw visible.
func (p *Presentation) glyphsErased(run TextRun) bool {
    h := run.Window

    if run.Font.Vertical || len(p.marks[h]) == 0 {
        return false
    }

    cell := run.glyphCell()

    if cell.Empty() || !cell.In(p.clientRect(h)) {
        return false
    }

    for _, label := range p.Labels {
        if label.Window == h && (label.Font.Vertical || label.glyphCell().Overlaps(cell)) {
            return false
        }
    }

    for _, icon := range p.icons {
        if icon.Window == h && icon.destination().Overlaps(cell) {
            return false
        }
    }

    height := p.sizes[h][1]
    area := image.Rect(cell.Min.X, height - cell.Max.Y, cell.Max.X, height - cell.Min.Y)

    if p.solidBackdrop(h, area, run.RGB()) {
        return true
    }

    //a bevel may intersect the font cell without touching any ink
    budget := TextPixelBudget
    strip, ok := run.Strip(logicalDPI, &budget)

    if !ok || strip.Size != area.Size() {
        return false
    }

    var painter pmfont.Painter

    pixels := strip.Draw(&painter)
    ink := image.Rectangle{}

    for y := range pixels.Bounds().Dy() {
        for x := range pixels.Bounds().Dx() {
            if pixels.RGBAAt(x, y).A != 0 {
                ink = ink.Union(image.Rect(x, y, x + 1, y + 1))
            }
        }
    }

    return !ink.Empty() && p.solidBackdrop(h, ink.Add(area.Min), run.RGB())
}

// solidBackdrop requires a real opaque fill in the requested RGB value
// below the entire top-left rectangle. An unknown background never matches.
func (p *Presentation) solidBackdrop(h int, area image.Rectangle, rgb int) bool {
    marks := p.marks[h]

    for i := len(marks) - 1; i >= 0; i-- {
        mark := marks[i]
        bounds := image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H)

        if !bounds.Overlaps(area) {
            continue
        }

        if mark.pixels != nil || mark.RGB != rgb {
            return false
        }

        if !mark.Dotted && !mark.Disk && mark.arrow == noArrow && area.In(bounds) {
            return true
        }
    }

    return false
}
