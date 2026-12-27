package pm

import (
    "image"
    "strings"

    "pmanywhere/internal/pmfont"
)

// sliderLayout holds logical pixel geometry for one PM slider. Along-axis
// distances increase to the right or upward. Rectangles use PM coordinates.
type sliderLayout struct {
    vertical bool
    reversed bool
    low      int // Center of the first physical arm position.
    high     int // Center of the last physical arm position.
    limit    int // Last increment on the primary scale.
    shaft    image.Rectangle
    arm      image.Rectangle
    decrease image.Rectangle
    increase image.Rectangle
}

// layoutSlider uses the primary SLDCDATA scale and the sizes requested
// through SLM_SETSLIDERINFO for both display and hit testing.
func (p *Presentation) layoutSlider(item dialogItem) sliderLayout {
    h := item.Handle
    scale := p.values[pair{h, sliderScale1}]
    second := p.values[pair{h, sliderScale2}]

    if scale & wordMask == 0 || item.Style & slsPrimaryScale2 != 0 && second & wordMask != 0 {
        scale = second
    }

    s := sliderLayout{
        vertical: item.Style & slsVertical != 0,
        reversed: item.Style & slsHomeTop != 0,
        limit:    max(1, (scale & wordMask) - 1),
    }
    length, breadth := item.W, item.H

    if s.vertical {
        length, breadth = breadth, length
    }

    dimensions := p.values[pair{h, sliderArmSize}]
    armLength := min(length, max(10, dimensions & wordMask))
    armBreadth := min(breadth, max(14, dimensions >> 16))
    shaftWidth := min(breadth, max(4, p.values[pair{h, sliderShaft}] & wordMask))
    center := breadth / 2

    switch item.Style & 6 {
        case 2:
            center = armBreadth / 2

        case 4:
            center = breadth - armBreadth / 2
    }

    start, end := 0, length

    if item.Style & (slsButtonsBottom | slsButtonsTop) != 0 && length >= armLength + 32 {
        size := min(16, breadth)
        position := length - 2 * size

        if item.Style & slsButtonsBottom != 0 {
            position = 0
            start = 2 * size
        } else {
            end = position
        }

        s.decrease = s.rect(position, center - size / 2, size, size)
        s.increase = s.rect(position + size, center - size / 2, size, size)
    }

    travel := max(1, end - start - armLength)
    spacing := scale >> 16

    if spacing > 0 && spacing <= travel / s.limit {
        travel = s.limit * spacing
    }

    s.low = start + (end - start - travel) / 2
    s.high = s.low + travel
    s.shaft = s.rect(s.low - armLength / 2, center - shaftWidth / 2, travel + armLength, shaftWidth)

    if offset, ok := p.values[pair{h, sliderOffset}]; ok {
        origin := image.Pt(offset & wordMask, offset >> wordBits)
        shift := origin.Sub(s.shaft.Min)
        along, across := shift.X, shift.Y

        if s.vertical {
            along, across = across, along
        }

        s.shaft = s.shaft.Add(shift)
        s.low += along
        s.high += along
        center += across
    }

    position := s.position(p.values[pair{h, sliderArmPos}] & wordMask)
    s.arm = s.rect(position - armLength / 2, center - armBreadth / 2, armLength, armBreadth)

    return s
}

// rect converts distances along and across the slider to PM coordinates.
func (s sliderLayout) rect(start, side, length, breadth int) image.Rectangle {
    if s.vertical {
        return image.Rect(side, start, side + breadth, start + length)
    }

    return image.Rect(start, side, start + length, side + breadth)
}

// position returns the arm center for a logical increment, including
// SLS_HOMERIGHT and SLS_HOMETOP scales.
func (s sliderLayout) position(value int) int {
    index := min(s.limit, max(0, value))

    if s.reversed {
        index = s.limit - index
    }

    return s.low + (index * (s.high - s.low) + s.limit / 2) / s.limit
}

// valueAt maps an OS/2 client point to a scale increment. A single click
// on a step button moves one increment toward that physical end.
func (s sliderLayout) valueAt(point image.Point, current int, tracking bool) int {
    along := point.X

    if s.vertical {
        along = point.Y
    }

    span := s.high - s.low
    value := (min(span, max(0, along - s.low)) * s.limit + span / 2) / span

    if s.reversed {
        value = s.limit - value
    }

    if !tracking {
        step := 1

        if s.reversed {
            step = -1
        }

        switch {
            case point.In(s.decrease):
                value = current - step

            case point.In(s.increase):
                value = current + step
        }
    }

    return min(s.limit, max(0, value))
}

// clientRect converts a slider component to a clipped top-left rectangle.
func (s sliderLayout) clientRect(r image.Rectangle, item dialogItem, x, y int) image.Rectangle {
    box := image.Rect(r.Min.X, item.H - r.Max.Y, r.Max.X, item.H - r.Min.Y)

    return box.Intersect(image.Rect(0, 0, item.W, item.H)).Add(image.Pt(x, y))
}

// drawSlider paints the shaft, native arm, step buttons and scale labels.
// An owner may supply the shaft colors through WM_DRAWITEM.
func (p *Presentation) drawSlider(v *ClientView, item dialogItem, x, y int) {
    h := item.Handle
    s := p.layoutSlider(item)
    shaft := s.clientRect(s.shaft, item, x, y)

    if item.Style & slsOwnerDraw != 0 && len(p.marks[h]) != 0 {
        v.Marks = offsetMarks(v.Marks, p.marks[h], x, y)
    } else {
        v.fillControl(shaft.Min.X, shaft.Min.Y, shaft.Dx(), shaft.Dy(), 0x808080)
    }

    v.controlEdge(shaft.Min.X, shaft.Min.Y, shaft.Dx(), shaft.Dy(), 0x555555, 0xffffff)

    if !s.decrease.Empty() {
        v.sliderStep(s.clientRect(s.decrease, item, x, y), s.vertical, false, p.controlFace())
        v.sliderStep(s.clientRect(s.increase, item, x, y), s.vertical, true, p.controlFace())
    }

    arm := s.clientRect(s.arm, item, x, y)

    if !arm.Empty() {
        v.fillControl(arm.Min.X, arm.Min.Y, arm.Dx(), arm.Dy(), p.controlFace())
        v.controlEdge(arm.Min.X, arm.Min.Y, arm.Dx(), arm.Dy(), 0xffffff, 0x555555)
    }

    if s.vertical {
        return
    }

    font := p.face(h)
    metrics := font.Metrics()
    top := y + item.H - metrics.Height()

    for _, tick := range []int{0, s.limit / 2, s.limit} {
        label := p.sliderLabels[pair{h, tick}]

        if label == "" {
            continue
        }

        at := x + s.position(tick)
        width := metrics.Width(label)
        start := max(x, min(x + item.W - width, at - width / 2))

        v.fillControl(at, top - 2, 1, 3, 0)

        v.Runs = append(v.Runs, TextRun{
            Window:    h,
            X:         start,
            Y:         top,
            Text:      label,
            Color:     -1,
            Font:      font,
            clipWidth: max(1, x + item.W - start),
        })
    }
}

// sliderStep paints the arrow pointing along the requested physical axis.
func (v *ClientView) sliderStep(box image.Rectangle, vertical, forward bool, face int) {
    v.fillControl(box.Min.X, box.Min.Y, box.Dx(), box.Dy(), face)
    v.controlEdge(box.Min.X, box.Min.Y, box.Dx(), box.Dy(), 0xffffff, 0x555555)

    x, y := box.Min.X + box.Dx() / 2, box.Min.Y + box.Dy() / 2

    for i := 0; i < min(4, box.Dx() / 2, box.Dy() / 2); i++ {
        offset := i - 2

        if forward {
            offset = -offset
        }

        if vertical {
            v.fillControl(x - i, y - offset, 2 * i + 1, 1, 0)
        } else {
            v.fillControl(x + offset, y - i, 1, 2 * i + 1, 0)
        }
    }
}

// prepareSliders lets a program paint an owner-drawn shaft while its PM
// callback stack is live. Subsequent host paints reuse its retained marks.
func (m *Machine) prepareSliders() {
    for _, item := range m.dialogItems {
        h := item.Handle

        if item.Class != wcSlider || item.Style & slsOwnerDraw == 0 ||
            len(m.marks[h]) != 0 || item.W <= 0 || item.H <= 0 {
            continue
        }

        owner := m.owners[h]

        if owner == 0 {
            owner = m.parents[h]
        }

        s := m.layoutSlider(item)
        r := s.shaft.Intersect(image.Rect(0, 0, item.W, item.H))
        ptr := frameSWP + frameScratchSize + notificationStride * m.depth

        m.words(ptr, h, h, item.Style, 0, 0, 0)
        m.words(ptr + 24, r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, 2, 0)
        m.send(owner, wmDrawItem, item.ID, ptr)
    }
}

// TrackControl routes pointer motion to the initially pressed dialog
// control. Slider notifications can execute guest code and return its error.
func (m *Machine) TrackControl(x, y int) (bool, error) {
    if m.sliderDrag != 0 {
        if item, ok := m.activeDialogItem(m.sliderDrag); ok {
            return m.moveSlider(item, x, y, true)
        }
    }

    return m.TrackButton(x, y), nil
}

// moveSlider notifies the guest of intermediate positions (SLN_SLIDERTRACK)
// and the final position (SLN_CHANGE), even if the pointer left the track.
func (m *Machine) moveSlider(item dialogItem, x, y int, tracking bool) (bool, error) {
    if item.Style & slsReadOnly != 0 || m.Disabled[item.Handle] {
        return false, nil
    }

    h := item.Handle
    s := m.layoutSlider(item)
    point := image.Pt(x - item.X, m.sizes[m.clientHWND][1] - 1 - y - item.Y)
    key := pair{h, sliderArmPos}
    value := s.valueAt(point, m.values[key], tracking)
    code := 1

    if tracking {
        if value == m.values[key] {
            return false, nil
        }

        code = 2
    }

    m.values[key] = value
    owner := m.owners[h]

    if owner == 0 {
        owner = m.parents[h]
    }

    m.post(event{owner, wmControl, item.ID | code << 16, value})

    return true, m.Run()
}

// fitStaticFont chooses the closest uncondensed size that fits a label when
// the requested font differs from the face used for control layout. Explicit
// GPI boxes and user-editable text retain the exact dimensions the guest set.
func fitStaticFont(f pmfont.Face, text string, width, height int) pmfont.Face {
    if f.BoxWidth != 0 || text == "" || width <= 0 || height <= 0 {
        return f
    }

    minimum := max(9, (f.Size() * 3 + 3) / 4)

    for em := f.Size(); em >= minimum; em-- {
        next := f
        next.Em = em
        metrics := next.Metrics()

        if metrics.Width(text) <= width && metrics.Height() <= height + 2 {
            return next
        }
    }

    return f
}

// wrapLines returns up to one extra line to distinguish a complete label
// from an overflowing one. Explicit paragraph breaks consume a row.
func wrapLines(text string, metrics *pmfont.Metrics, width, rows int) []string {
    var lines []string

    for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
        words := strings.Fields(paragraph)

        for {
            line := ""

            for len(words) > 0 {
                next := strings.TrimSpace(line + " " + words[0])

                if line != "" && metrics.Width(next) > width {
                    break
                }

                line = next
                words = words[1:]
            }

            lines = append(lines, line)

            if len(lines) > rows {
                return lines
            }

            if len(words) == 0 {
                break
            }
        }
    }

    return lines
}

// wrapStatic lays out SS_TEXT with DT_WORDBREAK inside the guest rectangle.
// Fallback fonts may need a smaller size to fit the complete final line.
// The MLE shares line wrapping but keeps its editable text at the selected size.
func (v *ClientView) wrapStatic(c dialogItem, text string, font pmfont.Face, x, y int) {
    metrics := font.Metrics()
    rows := max(0, c.H / max(1, metrics.Height()))
    lines := wrapLines(text, metrics, c.W, rows)

    if c.Class == wcStatic && font.BoxWidth == 0 && len(lines) > rows {
        minimum := max(9, (font.Size() * 3 + 3) / 4)

        for em := font.Size() - 1; em >= minimum; em-- {
            candidate := font
            candidate.Em = em
            next := candidate.Metrics()
            capacity := c.H / max(1, next.Height())
            wrapped := wrapLines(text, next, c.W, capacity)

            if len(wrapped) <= capacity {
                font, metrics, rows, lines = candidate, next, capacity, wrapped

                break
            }
        }
    }

    for _, line := range lines[:min(rows, len(lines))] {
        if line != "" {
            v.Runs = append(v.Runs, TextRun{
                Window:    c.Handle,
                X:         x,
                Y:         y,
                Text:      line,
                Color:     -1,
                Font:      font,
                clipWidth: c.W,
            })
        }

        y += metrics.Height()
    }
}
