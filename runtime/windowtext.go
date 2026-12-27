package pm

import (
    "image"
    "unicode/utf8"
)

// eraseTextCells paints the opaque WinDrawText background and removes
// fully covered labels. It returns false for an empty clipping area.
// A full client clip keeps the offscreen rows available for scrolling.
func (p *Presentation) eraseTextCells(h int, area image.Rectangle, ink int) bool {
    if clip, ok := p.regions[p.values[pair{h, psClipRegion}]]; ok {
        size := p.sizes[h]

        if !image.Rect(0, 0, size[0], size[1]).In(clip) {
            area = area.Intersect(clip)
        }
    }

    if area.Empty() {
        return false
    }

    if len(p.dialogItems) == 0 {
        p.dropCoveredMarks(h, area)
        p.dropCoveredText(h, area)
    }

    p.mark(h, area.Min.X, area.Min.Y, area.Max.X, area.Max.Y, ink, false)

    return true
}

// dropCoveredText removes labels overwritten by an opaque fill in this window.
// A partial intersection leaves the original run intact.
func (p *Presentation) dropCoveredText(h int, area image.Rectangle) {
    kept := p.Labels[:0]

    for _, run := range p.Labels {
        if run.Window == h && !run.Font.Vertical &&
            run.Y >= area.Min.Y && run.Y < area.Max.Y {
            x := run.Left()
            top := run.Y + run.Font.Metrics().Height()

            if top <= area.Max.Y && x >= area.Min.X && x + run.Width() <= area.Max.X {
                continue
            }
        }

        kept = append(kept, run)
    }

    clear(p.Labels[len(kept):])

    p.Labels = kept
}

// windowText shares measured extents with GpiQueryTextBox. DT_MNEMONIC
// consumes a single tilde and leaves an escaped pair as a literal tilde.
func (m *Machine) windowText(p params) int {
    h, n, ptr, rect, style := p[0], p[1], p[2], p[3], p[6]

    if int32(n) < 0 {
        n = utf8.RuneCountInString(m.text(ptr))
    }

    if n < 1 || n > 4096 || rect == 0 {
        return 0
    }

    data := m.read(ptr, n)
    mnemonic := -1

    if style & dtMnemonic != 0 {
        buf := make([]byte, 0, len(data))

        for i := 0; i < len(data); i++ {
            if data[i] == '~' && i + 1 < len(data) {
                i++

                if data[i] != '~' {
                    mnemonic = len(buf)
                }
            }

            buf = append(buf, data[i])
        }

        data = buf
    }

    face := m.face(h)

    if style & dtTextAttrs != 0 {
        face = m.gpiFace(h)
    }

    metrics := face.Metrics()
    width, height := metrics.Measure(data), metrics.Height()
    at := func(off int) int {
        return int(int32(m.word(rect + off)))
    }

    x, top := at(0), at(12)

    if style & dtQueryExtent != 0 {
        m.words(rect + 4, top - height, x + width)

        return n
    }

    if style & dtEraseRect != 0 {
        area := image.Rect(x, at(4), at(8), top)

        if !m.eraseTextCells(h, area, int(int32(p[5]))) {
            return n
        }
    }

    if len(m.Labels) >= maxWindowLabels {
        return n
    }

    if style & dtCenter != 0 {
        x += (at(8) - x - width) / 2
    } else if style & dtRight != 0 {
        x = at(8) - width
    }

    y := top - height

    if style & dtVCenter != 0 {
        y = at(4) + (top - at(4) - height) / 2
    } else if style & dtBottom != 0 {
        y = at(4)
    }

    run := TextRun{
        Window: h,
        X:      x,
        Y:      y,
        Text:   decode(data),
        Align:  2,
        Color:  int(int32(p[4])),
        Font:   face,
    }

    if style & dtTextAttrs != 0 {
        m.applyTextColor(&run)
    }

    m.Labels = append(m.Labels, run)

    if style & dtUnderscore != 0 || face.Underscore {
        m.underline(run, 0, width)
    } else if mnemonic >= 0 {
        m.underline(run, metrics.Measure(data[:mnemonic]), metrics.Measure(data[:mnemonic + 1]))
    }

    return n
}
