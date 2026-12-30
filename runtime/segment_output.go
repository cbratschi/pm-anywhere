package pm

// Primitive kinds select the replay and correlation routines. Boxes use
// the base DRO_* values from PMGPI.H.
const (
    orderLine = iota
    orderBox
    orderText
    orderContour
    orderBitmap
)

// linePel is the cosmetic line width in device pixels.
const linePel = 1

// graphicOrder snapshots points and attributes at issue time. No guest
// pointer survives a call. Replay evaluates the current viewing transform.
type graphicOrder struct {
    kind, tag  int
    start, end pair
    style      *orderStyle
    box        int
    text       *TextRun     // Offset from the baseline, including vertical alignment.
    contour    []pair       // A closed area or stroke, sampled in world coordinates.
    bitmap     *bitmapOrder // A decoded GpiDrawBits source and transfer options.
    underscore bool
}

// orderStyle is shared by adjacent orders that use the same graphics state.
type orderStyle struct {
    model                 affine
    line, area            attributeBundle
    lineType, fallbackInk int
    direct                bool // The imported order carries literal RGB values.
}

// charge counts a primitive, its variable-length geometry and any
// immutable bitmap payload stored with the order.
func (o graphicOrder) charge() int {
    if o.bitmap != nil {
        return 1 + o.bitmap.storageCharge()
    }

    return 1 + len(o.contour)
}

// textSize counts the stored payload for the presentation's retention limit.
func (o graphicOrder) textSize() int {
    if o.text == nil {
        return 0
    }

    return len(o.text.Text)
}

// retainOrder returns whether to draw immediately and whether retention
// succeeded. Outside a segment, even DM_RETAIN is immediate mode.
func (p *Presentation) retainOrder(h int, order graphicOrder) (bool, bool) {
    space := p.spaces[h]

    if space == nil || space.segments.open == nil {
        return true, true
    }

    chain := &space.segments
    segment := chain.open
    visible := chain.mode & drawImmediate != 0 &&
        segment.enabled(segmentVisible) && segment.enabled(segmentChained)

    if chain.mode & retainOnly == 0 {
        return visible, true
    }

    index := len(segment.orders)
    textBytes := order.textSize()
    count := order.charge()

    if chain.edit == segmentReplace {
        if index == 0 {
            return false, false
        }

        index--

        textBytes -= segment.orders[index].textSize()
        count -= segment.orders[index].charge()
    }

    if count > maxPictureOrders - p.pictureBudget.orders || textBytes > maxPictureText - p.pictureBudget.textBytes {
        return false, false
    }

    style := orderStyle{
        model:       space.model,
        line:        space.attrs[linePrimitive - 1],
        area:        space.attrs[areaPrimitive - 1],
        lineType:    p.values[pair{h, psLineType}],
        fallbackInk: p.inks[h],
    }

    order.tag = chain.tag

    if index > 0 && *segment.orders[index - 1].style == style {
        order.style = segment.orders[index - 1].style
    } else {
        order.style = &style
    }

    if index == len(segment.orders) {
        segment.orders = append(segment.orders, order)
    } else {
        segment.orders[index] = order
    }

    segment.textBytes += textBytes
    p.pictureBudget.orders += count
    p.pictureBudget.textBytes += textBytes

    return visible, true
}

// replaySegment draws stored geometry with the current device and clip.
// Restore the caller's bundles and pen even when only a subchain is redrawn.
func (m *Machine) replaySegment(h int, segment *graphicSegment) {
    space := m.space(h)
    model := space.model
    line, area := space.attrs[linePrimitive - 1], space.attrs[areaPrimitive - 1]
    lineKey := pair{h, psLineType}
    lineType, hasType := m.values[lineKey]
    ink, hasInk := m.inks[h]
    colors, palette := space.colors, space.palette

    for _, order := range segment.orders {
        style := order.style
        space.colors, space.palette = colors, palette

        if style.direct {
            space.colors, space.palette = logicalColors{format: directRGB}, nullHandle
        }

        space.model = style.model
        space.attrs[linePrimitive - 1] = style.line
        space.attrs[areaPrimitive - 1] = style.area
        m.values[lineKey], m.inks[h] = style.lineType, style.fallbackInk

        switch order.kind {
            case orderLine:
                m.outputLine(h, order.start, order.end)

            case orderBox:
                m.outputBox(h, order.start, order.end, order.box)

            case orderText:
                m.outputText(*order.text, order.start, order.underscore)

            case orderContour:
                m.outputContours(h, [][]pair{order.contour}, order.box != drawOutline, order.box != drawFill, 0)

            case orderBitmap:
                var op bitmapTransfer

                if m.bitmapTarget(h, order, &op) {
                    m.drawTransfer(h, &op)
                }
        }
    }

    space.model = model
    space.colors, space.palette = colors, palette
    space.attrs[linePrimitive - 1], space.attrs[areaPrimitive - 1] = line, area

    if hasType {
        m.values[lineKey] = lineType
    } else {
        delete(m.values, lineKey)
    }

    if hasInk {
        m.inks[h] = ink
    } else {
        delete(m.inks, h)
    }
}

// replaySpace validates the PS before a retained draw can change its
// device or measurements. An open segment alone permits another draw.
func (m *Machine) replaySpace(h int) *graphicsSpace {
    space := m.checkedSpace(h)

    switch {
        case space == nil:
            m.pmFailure(pmerrInvHPS)

        case space.options & microSpace != 0:
            m.pmFailure(pmerrInvMicroPS)

        case space.path.open:
            m.pmFailure(pmerrInPath)

        default:
            return space
    }

    return nil
}

// startReplay handles DCTL_ERASE and resets bounds once after validation.
// Keep the last measurement if the implicit device erase cannot complete.
func (m *Machine) startReplay(h int) bool {
    if m.spaces[h].controls[eraseControl] == drawControlOn && m.gpiErase(params{h}) != pmTrue {
        return false
    }

    return m.gpiResetBoundaryData(params{h}) == pmTrue
}

// gpiDrawSegment draws one named segment, including an unchained one.
// Reject a missing or invalid name before starting a new measurement.
func (m *Machine) gpiDrawSegment(p params) int {
    h, id := p[0], int(int32(p[1]))
    space := m.replaySpace(h)

    if space == nil {
        return pmFalse
    }

    if id <= unnamedSegment {
        return m.pmFailure(pmerrInvSegmentName)
    }

    segment := space.segments.find(id)

    if segment == nil {
        return m.pmFailure(pmerrSegmentNotFound)
    }

    if !m.startReplay(h) {
        return pmFalse
    }

    if segment.enabled(segmentVisible) {
        m.replaySegment(h, segment)
    }

    return pmTrue
}

// replayChain accumulates a single boundary over the visible chained
// segments in priority order. An unnamed end means the entire chain.
func (m *Machine) replayChain(h int, picture []*graphicSegment, end int) int {
    if !m.startReplay(h) {
        return pmFalse
    }

    for _, segment := range picture {
        if !segment.enabled(segmentChained) {
            continue
        }

        if segment.enabled(segmentVisible) {
            m.replaySegment(h, segment)
        }

        if end != unnamedSegment && segment.id == end {
            break
        }
    }

    return pmTrue
}

// gpiDrawChain replays the complete picture, including an empty chain.
func (m *Machine) gpiDrawChain(p params) int {
    space := m.replaySpace(p[0])

    if space == nil {
        return pmFalse
    }

    return m.replayChain(p[0], space.segments.picture, unnamedSegment)
}

// gpiDrawFrom draws an inclusive range. The first segment must be chained.
// A missing, unchained or earlier end extends the range to the last segment.
func (m *Machine) gpiDrawFrom(p params) int {
    h, first, last := p[0], int(int32(p[1])), int(int32(p[2]))
    space := m.replaySpace(h)

    if space == nil {
        return pmFalse
    }

    if first <= unnamedSegment || last <= unnamedSegment {
        return m.pmFailure(pmerrInvSegmentName)
    }

    for i, segment := range space.segments.picture {
        if segment.id != first {
            continue
        }

        if !segment.enabled(segmentChained) {
            return m.pmFailure(pmerrSegmentNotChained)
        }

        return m.replayChain(h, space.segments.picture[i:], last)
    }

    return m.pmFailure(pmerrSegmentNotFound)
}
