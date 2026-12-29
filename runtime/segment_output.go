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

// gpiDrawSegment explicitly draws one segment, including an unchained one.
func (m *Machine) gpiDrawSegment(p params) int {
    segment := m.space(p[0]).segments.find(p[1])

    if segment == nil {
        return pmFalse
    }

    if segment.enabled(segmentVisible) {
        m.replaySegment(p[0], segment)
    }

    return pmTrue
}

// gpiDrawChain replays the visible picture in drawing priority order.
func (m *Machine) gpiDrawChain(p params) int {
    for _, segment := range m.space(p[0]).segments.picture {
        if segment.enabled(segmentChained) && segment.enabled(segmentVisible) {
            m.replaySegment(p[0], segment)
        }
    }

    return pmTrue
}

// gpiDrawFrom includes both endpoints in chain order. A missing upper
// endpoint extends the traversal to the last segment.
func (m *Machine) gpiDrawFrom(p params) int {
    started := false

    for _, segment := range m.space(p[0]).segments.picture {
        if !segment.enabled(segmentChained) {
            continue
        }

        if segment.id == p[1] {
            started = true
        }

        if !started {
            continue
        }

        if segment.enabled(segmentVisible) {
            m.replaySegment(p[0], segment)
        }

        if segment.id == p[2] {
            break
        }
    }

    if !started {
        return pmFalse
    }

    return pmTrue
}
