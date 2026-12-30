package pm

import (
    "image"
    "slices"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestOverpaintClippedRow redraws a complete row for a single damaged cell.
// Other columns cannot transfer any ink through the temporary paint clip.
func TestOverpaintClippedRow(t *testing.T) {
    const (
        column  = apiSurfaceExtent
        columns = 3
        inset   = 4 // Logical PM pels above the bottom edge.
        passes  = maxWindowLabels + 1
    )

    m := newRasterMachine(t, columns * column, apiSurfaceExtent)
    h := m.clientHWND
    left := TextRun{Window: h, Text: "First", X: column / 2, Y: inset, Align: textCenter}
    middle, right := left, left
    middle.X += column
    right.X += 2 * column
    middle.Text = "Next"

    m.retainText(left, true)
    m.retainText(right, true)

    damage := image.Rect(left.glyphCell().Max.X, 0, right.glyphCell().Min.X, apiSurfaceExtent)

    if m.beginPaintClip(h, h, []image.Rectangle{damage}) == nullHandle {
        t.Fatal("could not begin a clipped paint")
    }

    for range passes {
        m.retainText(left, true)
        m.retainText(middle, true)
        m.retainText(right, true)
    }

    if !slices.Equal(m.Labels, []TextRun{left, right, middle}) {
        t.Fatal("a clipped redraw changed an undamaged column", len(m.Labels))
    }

    m.endPaintClip(h)

    damage.Max.X = middle.X

    if m.beginPaintClip(h, h, []image.Rectangle{damage}) == nullHandle {
        t.Fatal("could not begin a partial glyph paint")
    }

    partial := middle
    partial.Color = clrWhite

    m.retainText(partial, true)

    if !slices.Equal(m.Labels, []TextRun{left, right, middle, partial}) {
        t.Fatal("a partial glyph paint erased a full run")
    }
}

// TestOverpaintText erases one of two equal captions by painting its exact
// glyphs in the actual background color. A shadow or another uniform color
// needs to remain visible.
func TestOverpaintText(t *testing.T) {
    const (
        paper      = 0x217536 // An arbitrary non-system background RGB.
        other      = 0x482504
        caption    = "108 KB"
        offset     = 4 // Inset in logical PM pels.
        width      = 3 * apiSurfaceExtent
        height     = apiSurfaceExtent
        twoLabels  = 2
        withShadow = 3
    )

    m := newRasterMachine(t, width, height)
    h := m.clientHWND
    first := TextRun{Window: h, X: offset, Y: offset, Text: caption, Color: clrWhite, Align: textLeft}
    second := first
    second.X += first.Width() + offset

    m.rectMark(h, 0, 0, width, height, paper)
    m.retainText(first, true)
    m.retainText(second, true)

    erase := first
    erase.Color = paper

    m.retainText(erase, true)

    if !slices.Equal(m.Labels, []TextRun{second}) {
        t.Fatal("a background overprint failed to erase exactly one caption", m.Labels)
    }

    m.retainText(first, true)

    visible := first
    visible.Color = other

    m.retainText(visible, true)

    if len(m.Labels) != twoLabels || m.Labels[1] != visible {
        t.Fatal("an ordinary foreground color change was lost", m.Labels)
    }

    shadow := erase

    shadow.X++

    m.retainText(shadow, true)

    if len(m.Labels) != withShadow {
        t.Fatal("an offset shadow replaced the underlying text")
    }

    m.retainText(erase, true)

    if len(m.Labels) != withShadow || m.Labels[len(m.Labels) - 1] != erase {
        t.Fatal("a background-colored draw was hidden despite overlapping text")
    }
}

// TestOverpaintFixedCells verifies UTF-8 boundaries and the exact advance
// of a GPI cell. A release with no replacement must keep the split row.
func TestOverpaintFixedCells(t *testing.T) {
    const (
        width       = 4 * apiSurfaceExtent
        height      = apiSurfaceExtent
        initial     = "AäBC"
        prefix      = "Aä" // Two cells, three UTF-8 bytes.
        replacement = "É"
        suffix      = "C"
        fragments   = 3 // Prefix, suffix and the adjacent lower row.
        inset       = 5
        em          = 12 // System VIO selected by the fixed-cell fixture.
    )

    m := newRasterMachine(t, width, height)
    h := m.clientHWND
    face := pmfont.Face{Name: "System VIO", Em: em, Mono: true}
    metrics := face.Metrics()
    first := TextRun{
        Window: h,
        X:      inset,
        Y:      inset + metrics.Height(),
        Align:  textLeft,
        Text:   initial,
        Font:   face,
        Color:  clrBlack,
    }
    next := first
    next.Text = "Other"
    next.Y -= metrics.Height()
    changed := first
    changed.Text = replacement
    changed.X += metrics.Width(prefix)
    cell := changed.glyphCell()

    m.retainText(first, true)
    m.retainText(next, true)
    m.rectMark(h, cell.Min.X, cell.Min.Y, cell.Max.X, cell.Max.Y, rgbMask)

    if len(m.Labels) != fragments || m.Labels[0].Text != prefix || m.Labels[1].Text != suffix ||
        m.Labels[1].X != cell.Max.X || m.Labels[2] != next {
        t.Fatal("cell erasure shifted the surrounding text", m.Labels)
    }

    m.retainText(changed, true)

    want := first
    want.Text = prefix + replacement + suffix

    if !slices.Equal(m.Labels, []TextRun{want, next}) {
        t.Fatal("a cell update changed adjacent rows or their drawing order", m.Labels)
    }

    m.rectMark(h, cell.Min.X, cell.Min.Y, cell.Max.X, cell.Max.Y, rgbMask)

    if m.winReleasePS(params{m.winGetPS(params{h})}) != pmTrue {
        t.Fatal("could not release the window PS")
    }

    if m.fixedEdit != nil || len(m.Labels) != fragments {
        t.Fatal("a released PS lost the surviving cells or kept a pending overwrite")
    }

    const shear = 256 // Horizontal displacement per 1024 vertical font units.

    for _, variant := range []string{"italic", "sheared", "clip", "partial", "overlap", "shifted"} {
        candidate := first
        area := cell
        m.Labels = nil

        switch variant {
            case "italic":
                candidate.Font.Italic = true

            case "sheared":
                candidate.Font.Shear = shear

            case "clip":
                candidate.clipWidth = first.Width() - 1

            case "partial":
                area.Min.X++

            case "overlap":
                other := first

                other.X++

                m.retainText(other, true)

            case "shifted":
                area.Min.Y++
        }

        m.retainText(candidate, true)

        saved := slices.Clone(m.Labels)

        m.dropCoveredText(h, area)

        if !slices.Equal(saved, m.Labels) || m.fixedEdit != nil {
            t.Fatalf("%s text split into an invalid glyph boundary", variant)
        }
    }
}

// TestOverpaintCopies keeps displayed SRCCOPY destinations bounded while
// preserving other windows, partial coverage and reversible inversion.
func TestOverpaintCopies(t *testing.T) {
    const (
        firstID   = 0x9941 // Arbitrary high RT_POINTER IDs.
        lastID    = 0x9942
        side      = 16
        margin    = 3
        firstPair = 2
        cycles    = maxIconRuns + 1
    )

    m := newRasterMachine(t, apiSurfaceExtent, apiSurfaceExtent)
    first := IconRun{
        Window:   m.clientHWND,
        Resource: firstID,
        X:        margin,
        Y:        margin,
        W:        side,
        H:        side,
    }
    other := first
    other.Window = m.next()
    changed := first
    changed.Resource = lastID
    area := first.destination()

    m.copyIconRun(first)
    m.copyIconRun(other)

    for range cycles {
        m.copyIconRun(changed)
    }

    m.dropCoveredIcons(first.Window, area.Intersect(area.Add(image.Pt(margin, 0))))

    if len(m.icons) != firstPair || m.icons[0] != changed || m.icons[1] != other {
        t.Fatal("a frame update displaced a sibling or accumulated stale copies")
    }

    m.putGPIRect(rasterPage, area)
    m.invertRect(first.Window, rasterPage)

    if len(m.icons) != firstPair || !m.icons[0].Inverted || m.icons[1] != other {
        t.Fatal("destination inversion erased a pointer copy")
    }

    m.invertRect(first.Window, rasterPage)

    if m.icons[0] != changed {
        t.Fatal("repeated inversion did not restore the original copy")
    }

    m.rectMark(first.Window, area.Min.X, area.Min.Y, area.Max.X, area.Max.Y, rgbMask)

    if !slices.Equal(m.icons, []IconRun{other}) {
        t.Fatal("an opaque fill did not remove just the covered icon")
    }
}
