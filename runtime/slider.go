package pm

import (
    "image"
    "strings"
    "unicode/utf8"

    "pmanywhere/internal/pmfont"
)

// wpmCtlData requests control data in WNDPARAMS. Two flat addresses and
// three lengths precede pCtlData.
// SLDCDATA contains a ULONG size and two USHORT increment/spacing pairs.
const (
    wpmCtlData              = 0x0002 // WPM_CTLDATA
    wndCbCtlData            = 5 * dwordBytes
    wndCtlData              = wndCbCtlData + dwordBytes
    sliderDataSize          = 3 * dwordBytes
    smaSetAllTicks          = 0xffff // SMA_SETALLTICKS applies to the primary scale.
    sldErrInvalidParameters = -1     // SLDERR_INVALID_PARAMETERS
)

// readSliderData installs the two packed scales from a validated SLDCDATA.
func (m *Machine) readSliderData(h, data int) {
    m.values[pair{h, sliderScale1}] = m.word(data + dwordBytes)
    m.values[pair{h, sliderScale2}] = m.word(data + 2 * dwordBytes)
}

// setSliderParams replaces an existing scale when the application learns
// the range after creating the control. Reject incomplete buffers atomically.
func (m *Machine) setSliderParams(h, ptr int) int {
    if ptr == nullPointer || m.word(ptr) & wpmCtlData == 0 ||
        m.word(ptr + wndCbCtlData) < sliderDataSize {
        return pmFalse
    }

    data := m.word(ptr + wndCtlData)

    if data == nullPointer || m.word(data) < sliderDataSize {
        return pmFalse
    }

    m.clearSliderScale(h)
    m.readSliderData(h, data)
    delete(m.values, pair{h, sliderArmPos})

    return pmTrue
}

// clearSliderScale discards labels and tick overrides on a replaced scale.
func (p *Presentation) clearSliderScale(h int) {
    for key := range p.sliderLabels {
        if key[0] == h {
            delete(p.sliderLabels, key)
        }
    }

    for key := range p.sliderTicks {
        if key[0] == h {
            delete(p.sliderTicks, key)
        }
    }
}

// sliderTickSize returns the requested tick length, initially zero (hidden).
func (p *Presentation) sliderTickSize(h, tick int) int {
    if length, found := p.sliderTicks[pair{h, tick}]; found {
        return length
    }

    return p.sliderTicks[pair{h, smaSetAllTicks}]
}

// sliderText returns the CP850 byte count for a length query or copies up to
// the caller's USHORT capacity, including room for the terminating NUL.
func (m *Machine) sliderText(h, param, buffer int) int {
    const lengthOnly = 0 // A zero capacity requests the label size without copying.

    text := m.sliderLabels[pair{h, param & wordMask}]
    capacity := param >> wordBits & wordMask

    if capacity == lengthOnly {
        return utf8.RuneCountInString(text)
    }

    if buffer == nullPointer {
        return sldErrInvalidParameters
    }

    return m.putText(buffer, text, capacity)
}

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
    const (
        minArmLength  = 10 // Minimum logical dimensions of the standard slider grip.
        minArmBreadth = 14
        minShaftWidth = 4  // Room for both recessed edges.
        stepButton    = 12 // Standard PM slider step buttons in logical pels.
        buttonGap     = 2  // Flat margin between the button pair and the shaft.
        shaftEnd      = 2  // Recessed end outside the arm at each extreme.
    )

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
    armLength := min(length, max(minArmLength, dimensions & wordMask))
    armBreadth := min(breadth, max(minArmBreadth, dimensions >> wordBits))
    shaftWidth := min(breadth, max(minShaftWidth, p.values[pair{h, sliderShaft}] & wordMask))
    center := breadth / 2

    switch item.Style & slsAlignment {
        case slsBottom:
            center = armBreadth / 2

        case slsTop:
            center = breadth - armBreadth / 2
    }

    start, end := 0, length
    buttonSize := min(stepButton, breadth)
    buttons := item.Style & (slsButtonsBottom | slsButtonsTop) != 0 &&
        length >= armLength + 2 * (buttonSize + shaftEnd) + buttonGap
    margin := 0

    if buttons {
        margin = shaftEnd

        if item.Style & slsButtonsBottom != 0 {
            start = 2 * buttonSize + buttonGap
        } else {
            end -= 2 * buttonSize + buttonGap
        }
    }

    const automaticSpacing = 0 // Use the available travel to space tick marks in pels.

    travel := max(1, end - start - armLength - 2 * margin)
    spacing := scale >> wordBits

    if spacing == automaticSpacing && item.Style & slsSnapToIncrement != 0 {
        //fit a whole number of pels between each pair of adjoining ticks
        spacing = travel / s.limit
    }

    if spacing > automaticSpacing && spacing <= travel / s.limit {
        travel = s.limit * spacing
    }

    s.low = start + (end - start - travel) / 2
    s.high = s.low + travel
    shaftStart := s.low - armLength / 2 - margin
    shaftLength := travel + armLength + 2 * margin
    s.shaft = s.rect(shaftStart, center - shaftWidth / 2, shaftLength, shaftWidth)

    if buttons {
        position := shaftStart + shaftLength + buttonGap

        if item.Style & slsButtonsBottom != 0 {
            position = shaftStart - buttonGap - 2 * buttonSize
        }

        s.decrease = s.rect(position, center - buttonSize / 2, buttonSize, buttonSize)
        s.increase = s.rect(position + buttonSize, center - buttonSize / 2, buttonSize, buttonSize)
    }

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

        v.controlEdge(shaft.Min.X, shaft.Min.Y, shaft.Dx(), shaft.Dy(), scrollShadow, scrollHighlight)
    } else {
        v.sliderShaft(shaft, p.controlFace())
    }

    if !s.decrease.Empty() {
        decrease := s.clientRect(s.decrease, item, x, y)
        increase := s.clientRect(s.increase, item, x, y)

        v.sliderStep(decrease, s.vertical, false, p.controlFace(), p.Disabled[h])
        v.sliderStep(increase, s.vertical, true, p.controlFace(), p.Disabled[h])
    }

    arm := s.clientRect(s.arm, item, x, y)

    if !arm.Empty() {
        v.sliderGrip(arm, s.vertical, p.controlFace())
    }

    p.drawSliderScale(v, item, s, x, y)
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

// sliderAt returns the enabled slider under a top-left client press.
func (p *Presentation) sliderAt(client int, items []dialogItem, x, y int) int {
    row := p.sizes[client][1] - 1 - y

    for _, item := range items {
        if item.Class == wcSlider && item.Style & (wsVisible | slsReadOnly) == wsVisible &&
            !p.Disabled[item.Handle] && x >= item.X && x < item.X + item.W &&
            row >= item.Y && row < item.Y + item.H {
            return item.Handle
        }
    }

    return nullHandle
}

// toolSlider refreshes the captured slider's position after a palette resize.
func (m *Machine) toolSlider(handle int) (dialogItem, bool) {
    if m.activeTool(handle) {
        items := m.frameItems(handle)

        m.locateItems(handle, items)

        for _, item := range items {
            if item.Handle == m.sliderDrag && item.Class == wcSlider {
                return item, true
            }
        }
    }

    return dialogItem{}, false
}

// TrackControl routes pointer motion to the initially pressed dialog
// control. Slider notifications can execute guest code and return its error.
func (m *Machine) TrackControl(x, y int) (bool, error) {
    if m.modal != nil && (m.windows.tracking != nil || m.dragTarget != nullHandle) {
        return true, m.DragTo(x, y, false)
    }

    if m.sliderDrag != nullHandle {
        if item, ok := m.toolSlider(m.buttonTool); ok {
            return m.moveSlider(m.buttonTool, item, x, y, true)
        }

        if item, ok := m.activeDialogItem(m.sliderDrag); ok {
            return m.moveSlider(m.clientHWND, item, x, y, true)
        }
    }

    previous := m.pressed
    changed := m.TrackButton(x, y)

    return changed, m.redrawButton(previous)
}

// moveSlider notifies the guest of intermediate positions (SLN_SLIDERTRACK)
// and the final position (SLN_CHANGE), even if the pointer left the track.
// It reports whether it posted a notification and returns any guest error.
func (m *Machine) moveSlider(client int, item dialogItem, x, y int, tracking bool) (bool, error) {
    const (
        slnChange      = 1 // SLN_CHANGE commits the final arm position.
        slnSliderTrack = 2 // SLN_SLIDERTRACK follows pointer motion.
    )

    if item.Style & slsReadOnly != 0 || m.Disabled[item.Handle] {
        return false, nil
    }

    h := item.Handle
    s := m.layoutSlider(item)
    point := image.Pt(x - item.X, m.sizes[client][1] - 1 - y - item.Y)
    key := pair{h, sliderArmPos}
    value := s.valueAt(point, m.values[key], tracking)
    code := slnChange

    if tracking {
        if value == m.values[key] {
            return false, nil
        }

        code = slnSliderTrack
    }

    m.values[key] = value
    owner := m.owners[h]

    if owner == 0 {
        owner = m.parents[h]
    }

    m.post(event{owner, wmControl, item.ID | code << wordBits, value})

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

// wrapStatic aligns each line of SS_TEXT with DT_WORDBREAK inside the
// guest rectangle and positions the whole text block vertically.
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

    lines = lines[:min(rows, len(lines))]

    if c.Class == wcStatic {
        free := c.H - len(lines) * metrics.Height()

        if c.Style & dtVCenter != 0 {
            y += free / 2
        } else if c.Style & dtBottom != 0 {
            y += free
        }
    }

    for _, line := range lines {
        if line != "" {
            inset := 0

            if c.Class == wcStatic {
                free := max(0, c.W - metrics.Width(line))

                if c.Style & dtCenter != 0 {
                    inset = free / 2
                } else if c.Style & dtRight != 0 {
                    inset = free
                }
            }

            v.Runs = append(v.Runs, TextRun{
                Window:    c.Handle,
                X:         x + inset,
                Y:         y,
                Text:      line,
                Color:     clrBlack,
                Font:      font,
                clipWidth: c.W - inset,
            })
        }

        y += metrics.Height()
    }
}
