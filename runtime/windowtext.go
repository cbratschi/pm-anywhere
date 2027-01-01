package pm

import (
    "image"
    "unicode/utf8"

    "pmanywhere/internal/pmfont"
)

// eraseTextCells paints the opaque WinDrawText background and removes
// fully covered labels. It returns false for an empty clipping area.
// A full client clip keeps the offscreen rows available for scrolling.
func (p *Presentation) eraseTextCells(h int, area image.Rectangle, ink int) bool {
    window := p.drawingWindow(h)

    if clip, ok := p.regions[p.values[pair{h, psClipRegion}]]; ok {
        size := p.sizes[window]

        if !image.Rect(0, 0, size[0], size[1]).In(clip) {
            area = area.Intersect(clip)
        }
    }

    if area.Empty() {
        return false
    }

    if len(p.dialogItems) == 0 {
        p.dropCoveredMarks(window, area)
        p.dropCoveredText(window, area)
    }

    p.mark(h, area.Min.X, area.Min.Y, area.Max.X, area.Max.Y, ink, false)

    return true
}

// dropCoveredText removes a glyph run only when the opaque fill covers
// every visible pel in its cell. A clipped suffix cannot leave stale
// text behind when a frame narrows. Exact fixed-width edits retain the
// neighboring glyphs. A partial edge fill clips the same strip in place
// without changing the advance of the surviving glyphs.
func (p *Presentation) dropCoveredText(h int, area image.Rectangle) {
    if p.eraseFixedRow(h, area) {
        return
    }

    bounds := p.clientRect(h)
    kept := p.Labels[:0]

    for _, run := range p.Labels {
        if run.Window == h && !run.Font.Vertical && run.Y < area.Max.Y {
            left := run.Left()
            top := run.Y + run.Font.Metrics().Height()

            if top > area.Min.Y && left < area.Max.X {
                cell := image.Rect(left, run.Y, left + run.Width(), top)
                visible := cell.Intersect(bounds)

                if cell.In(area) || !visible.Empty() && visible.In(area) {
                    continue
                }

                if area.Min.Y <= run.Y && area.Max.Y >= top && run.eraseTextEdge(cell, area) {
                    continue
                }
            }
        }

        kept = append(kept, run)
    }

    clear(p.Labels[len(kept):])

    p.Labels = kept
}

// eraseTextEdge clips a full-height overwrite at one end of a retained
// label. Return true if no pixels remain. The clip is relative to the
// original cell, so neither alignment nor fractional scaling can move.
func (r *TextRun) eraseTextEdge(cell, area image.Rectangle) bool {
    clip := r.clip

    if clip.Empty() {
        clip = cell.Sub(cell.Min)
    }

    band := area.Sub(cell.Min)

    if band.Max.X <= clip.Min.X || band.Min.X >= clip.Max.X {
        return false
    }

    if band.Min.X <= clip.Min.X {
        clip.Min.X = band.Max.X
    } else if band.Max.X >= clip.Max.X {
        clip.Max.X = band.Min.X
    } else {
        return false
    }

    r.clip = clip

    return clip.Empty()
}

// windowLine returns the visible bytes and the number consumed by one
// DT_WORDBREAK call. PM treats CRLF as one break, excludes trailing blanks
// from the measured width and always makes progress on an oversized word.
func windowLine(raw []byte, metrics *pmfont.Metrics, width int, mnemonic bool) (visible, consumed int) {
    advance := 0

    for consumed < len(raw) {
        for consumed < len(raw) && raw[consumed] == ' ' {
            consumed++
        }

        advance += metrics.Measure(raw[visible:consumed])

        if consumed == len(raw) {
            break
        }

        if raw[consumed] == '\n' || raw[consumed] == '\r' {
            consumed++

            if raw[consumed - 1] == '\r' && consumed < len(raw) && raw[consumed] == '\n' {
                consumed++
            }

            break
        }

        end := consumed

        for end < len(raw) && raw[end] != ' ' && raw[end] != '\r' && raw[end] != '\n' {
            if mnemonic && raw[end] == '~' && end + 1 < len(raw) &&
                raw[end + 1] != '\r' && raw[end + 1] != '\n' {
                end++
            }

            advance += metrics.Measure(raw[end : end + 1])

            end++
        }

        if visible != 0 && advance > width {
            break
        }

        visible, consumed = end, end
    }

    return visible, consumed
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

    face := m.face(h)

    if style & dtTextAttrs != 0 {
        face = m.gpiFace(h)
    }

    metrics := face.Metrics()
    data := m.read(ptr, n)
    mnemonic := -1

    if style & dtWordBreak != 0 {
        available := int(int32(m.word(rect + pointBytes))) - int(int32(m.word(rect)))
        visible, consumed := windowLine(data, metrics, available, style & dtMnemonic != 0)
        data = data[:visible]
        n = consumed
    }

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

    if len(m.Labels) >= maxWindowLabels && m.fixedEdit == nil {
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
        Align:  textLeft,
        Color:  int(int32(p[4])),
        Font:   face,
    }

    if style & dtTextAttrs != 0 {
        m.applyTextColor(&run)
    }

    complete := x >= at(0) && x + width <= at(8) && y >= at(4) && y + height <= top

    m.retainText(run, complete)

    if style & dtUnderscore != 0 || face.Underscore {
        m.underline(run, 0, width)
    } else if mnemonic >= 0 {
        m.underline(run, metrics.Measure(data[:mnemonic]), metrics.Measure(data[:mnemonic + 1]))
    }

    return n
}
