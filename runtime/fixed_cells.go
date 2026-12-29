package pm

import (
    "image"
    "slices"
)

// textLeft identifies TA_LEFT in the PMGPI.H horizontal alignment field.
const textLeft = 0x0002

// fixedCells records a single opaque overwrite of complete fixed-width
// glyph cells. The prefix and suffix stay visible if no new text follows.
// A compatible immediate write can restore the original row as one run.
type fixedCells struct {
    original TextRun
    area     image.Rectangle // Complete opaque rectangle in PM device pels.
    cut      image.Rectangle // Erased cells of the original row.
    index    int             // Position in drawing order before erasure.
    parts    [2]TextRun      // Optional left and right fragments.
    count    int
}

// fixedRow rejects any font or layout where a character can draw into a
// neighboring cell. A fixed face can still be italic, sheared or clipped.
func (r TextRun) fixedRow() bool {
    left, right := r.Font.Overhang()

    return r.Align == textLeft && r.clipWidth == 0 && r.Font.Mono &&
        !r.Font.Vertical && !r.Font.Italic && !r.Font.Underscore &&
        left == 0 && right == 0 && r.Font.Metrics().Fixed
}

// cutCells derives UTF-8 boundaries from the actual PM advances. It never
// cuts through a glyph and does not assume one byte per displayed cell.
func (r TextRun) cutCells(cut image.Rectangle) (left, right string, ok bool) {
    metrics := r.Font.Metrics()
    x := r.X
    first, last := len(r.Text), len(r.Text)

    for i, letter := range r.Text {
        if x == cut.Min.X {
            first = i
        }

        if x == cut.Max.X {
            last = i

            break
        }

        x += metrics.Width(string(letter))
    }

    if first >= last || x != cut.Max.X {
        return "", "", false
    }

    return r.Text[:first], r.Text[last:], true
}

// eraseFixedRow replaces a single opaque span with its surviving fragments.
// Ignore partial-height edits and overlapping labels, which must keep their
// individual paint order. Full and proportional erasures use the normal path.
func (p *Presentation) eraseFixedRow(h int, area image.Rectangle) bool {
    if p.fixedEdit != nil && p.fixedEdit.original.Window == h && p.fixedEdit.area == area {
        return true
    }

    p.fixedEdit = nil

    for index, run := range p.Labels {
        if run.Window != h || run.Y != area.Min.Y || !run.fixedRow() ||
            run.Font.Metrics().Height() != area.Dy() {
            continue
        }

        cell := run.glyphCell()
        cut := area.Intersect(cell)

        if cut.Empty() || !cell.In(p.clientRect(h)) {
            continue
        }

        occupied := area.Union(cell)

        for i, other := range p.Labels {
            if i != index && other.Window == h && (other.Font.Vertical || other.glyphCell().Overlaps(occupied)) {
                return false
            }
        }

        left, right, ok := run.cutCells(cut)

        if !ok || left != "" && right != "" && len(p.Labels) >= maxWindowLabels {
            return false
        }

        edit := &fixedCells{original: run, area: area, cut: cut, index: index}

        if left != "" {
            edit.parts[edit.count] = run
            edit.parts[edit.count].Text = left

            edit.count++
        }

        if right != "" {
            edit.parts[edit.count] = run
            edit.parts[edit.count].Text = right
            edit.parts[edit.count].X = cut.Max.X

            edit.count++
        }

        p.Labels = slices.Replace(p.Labels, index, index + 1, edit.parts[:edit.count]...)
        p.fixedEdit = edit

        return true
    }

    return false
}

// restoreFixedRow joins an immediate write to the exact fragments left
// by the preceding opaque fill. The replacement remains in its own run
// when it changes the original font, color, clip or surviving positions.
func (p *Presentation) restoreFixedRow(edit *fixedCells, space int, run TextRun) bool {
    old := edit.original
    end := edit.index + edit.count

    if old.Window != run.Window || old.Font != run.Font || old.Align != run.Align ||
        old.RGB() != run.RGB() || run.X != edit.cut.Min.X || run.Y != old.Y ||
        !run.fixedRow() || end > len(p.Labels) ||
        !slices.Equal(p.Labels[edit.index:end], edit.parts[:edit.count]) {
        return false
    }

    cell := run.glyphCell()

    if !cell.In(edit.area) {
        return false
    }

    mix := p.values[pair{space, psMix}]

    if mix != defaultMix && mix != mixOverpaint {
        return false
    }

    left, right, ok := old.cutCells(edit.cut)

    if !ok || right != "" && cell.Max.X != edit.cut.Max.X {
        return false
    }

    old.Text = left + run.Text + right
    p.Labels = slices.Replace(p.Labels, edit.index, end, old)

    return true
}
