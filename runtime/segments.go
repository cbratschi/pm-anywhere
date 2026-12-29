package pm

import "slices"

// Drawing modes, editing modes and initial attribute numbers from PMGPI.H.
// The two low drawing-mode bits independently enable output and retention.
const (
    drawImmediate = 1                          // DM_DRAW
    retainOnly    = 2                          // DM_RETAIN
    drawAndRetain = drawImmediate | retainOnly // DM_DRAWANDRETAIN

    segmentInsert     = 1  // SEGEM_INSERT
    segmentReplace    = 2  // SEGEM_REPLACE
    segmentDetectable = 1  // ATTR_DETECTABLE
    segmentVisible    = 2  // ATTR_VISIBLE
    segmentChained    = 6  // ATTR_CHAINED
    attributeOff      = 0  // ATTR_OFF
    attributeOn       = 1  // ATTR_ON
    attributeError    = -1 // ATTR_ERROR
    segmentDefaults   = 1 << segmentVisible | 1 << segmentChained

    unnamedSegment = 0 // Not eligible for correlation.
    untagged       = 0 // Output without a pick identifier.

    // Bound all retained headers, orders and contour vertices across a
    // presentation, including invisible segments. Limit their immutable text
    // payload separately.
    maxPictureOrders = 16384
    maxPictureText   = maxFile
)

// segmentChain holds the picture in drawing priority order for one PS.
// Changing the initial flags only affects segments created later.
type segmentChain struct {
    mode, edit, initial, tag int
    picture                  []*graphicSegment
    open                     *graphicSegment
}

// graphicSegment owns one sequence of immutable drawing orders.
type graphicSegment struct {
    id, flags int
    orders    []graphicOrder
    textBytes int
}

// pictureBudget limits storage across all the presentation's private spaces.
type pictureBudget struct {
    orders, textBytes int
}

// find returns the segment with the given user identifier.
func (c *segmentChain) find(id int) *graphicSegment {
    for _, segment := range c.picture {
        if segment.id == id {
            return segment
        }
    }

    return nil
}

// enabled reports whether the given ATTR_* bit is set.
func (s *graphicSegment) enabled(attribute int) bool {
    return s.flags & (1 << attribute) != 0
}

// segmentFlag returns a supported attribute mask or zero for an unknown selector.
func segmentFlag(attribute int) int {
    switch attribute {
        case segmentDetectable, segmentVisible, segmentChained:
            return 1 << attribute
    }

    return 0
}

// updateSegmentFlag sets one attribute without changing the other defaults.
func updateSegmentFlag(flags *int, attribute, value int) int {
    mask := segmentFlag(attribute)

    if mask == 0 || value != attributeOff && value != attributeOn {
        return pmFalse
    }

    *flags = *flags &^ mask | value << attribute

    return pmTrue
}

// readSegmentFlag returns ATTR_ON, ATTR_OFF or ATTR_ERROR.
func readSegmentFlag(flags, attribute int) int {
    mask := segmentFlag(attribute)

    if mask == 0 {
        return attributeError
    }

    return (flags & mask) >> attribute
}

// gpiSetDrawingMode selects immediate output, retention or both outside a bracket.
func (m *Machine) gpiSetDrawingMode(p params) int {
    s := m.space(p[0])

    if s.segments.open != nil || s.path.open || p[1] < drawImmediate || p[1] > drawAndRetain {
        return pmFalse
    }

    s.segments.mode = p[1]

    return pmTrue
}

// gpiQueryDrawingMode reports the requested mode independently of the open segment.
func (m *Machine) gpiQueryDrawingMode(p params) int {
    return m.space(p[0]).segments.mode
}

// gpiSetEditMode selects insertion after or replacement of the current element.
func (m *Machine) gpiSetEditMode(p params) int {
    if p[1] != segmentInsert && p[1] != segmentReplace {
        return pmFalse
    }

    m.space(p[0]).segments.edit = p[1]

    return pmTrue
}

// gpiQueryEditMode returns the editing mode for one presentation space.
func (m *Machine) gpiQueryEditMode(p params) int {
    return m.space(p[0]).segments.edit
}

// gpiSetInitialSegmentAttrs sets the default for newly created segments.
func (m *Machine) gpiSetInitialSegmentAttrs(p params) int {
    return updateSegmentFlag(&m.space(p[0]).segments.initial, p[1], p[2])
}

// gpiQueryInitialSegmentAttrs returns the selected segment creation default.
func (m *Machine) gpiQueryInitialSegmentAttrs(p params) int {
    return readSegmentFlag(m.space(p[0]).segments.initial, p[1])
}

// gpiSetSegmentAttrs changes one existing segment's drawing or picking flags.
func (m *Machine) gpiSetSegmentAttrs(p params) int {
    s := m.space(p[0]).segments.find(p[1])

    if s == nil {
        return pmFalse
    }

    return updateSegmentFlag(&s.flags, p[2], p[3])
}

// gpiQuerySegmentAttrs returns one existing segment's selected attribute.
func (m *Machine) gpiQuerySegmentAttrs(p params) int {
    s := m.space(p[0]).segments.find(p[1])

    if s == nil {
        return attributeError
    }

    return readSegmentFlag(s.flags, p[2])
}

// gpiQuerySegmentNames returns the retained identifiers in ascending order.
// An empty or inverted range probes only its first identifier.
func (m *Machine) gpiQuerySegmentNames(p params) int {
    s := m.checkedSpace(p[0])
    first, last, limit, out := int(int32(p[1])), int(int32(p[2])), int(int32(p[3])), p[4]

    switch {
        case s == nil:
            m.pmFailure(pmerrInvHPS)

            return gpiAltError

        case s.options & microSpace != 0:
            m.pmFailure(pmerrInvMicroPS)

            return gpiAltError

        case first <= unnamedSegment || last <= unnamedSegment:
            m.pmFailure(pmerrInvSegmentName)

            return gpiAltError

        case limit < 0:
            m.pmFailure(pmerrInvLengthOrCount)

            return gpiAltError
    }

    ids := make([]int, 0, len(s.segments.picture))

    for _, segment := range s.segments.picture {
        if segment.id >= first && segment.id <= max(first, last) {
            ids = append(ids, segment.id)
        }
    }

    count := min(len(ids), limit)

    if count == 0 {
        return count
    }

    slices.Sort(ids)

    data := make([]byte, count * dwordBytes)

    for i, id := range ids[:count] {
        le.PutUint32(data[i * dwordBytes:], uint32(id))
    }

    if !m.guestBuffer(out, len(data), writeAccess) ||
        memWrite(m.handle, uint64(out), &data[0], uintptr(len(data))) != ucSuccess {
        m.pmFailure(pmerrParameterRange)

        return gpiAltError
    }

    return count
}

// gpiOpenSegment opens an existing segment at its end or appends a new one.
// Segment identifiers are signed nonnegative LONGs, independent of guest handles.
func (m *Machine) gpiOpenSegment(p params) int {
    space := m.space(p[0])
    c := &space.segments
    id := p[1]

    if c.open != nil || space.path.open || int32(id) < unnamedSegment {
        return pmFalse
    }

    segment := c.find(id)

    if segment == nil {
        segment = &graphicSegment{id: id, flags: c.initial}

        if c.mode & retainOnly != 0 {
            if m.pictureBudget.orders >= maxPictureOrders {
                return pmFalse
            }

            c.picture = append(c.picture, segment)

            m.pictureBudget.orders++
        }
    }

    c.open = segment
    c.tag = untagged

    return pmTrue
}

// gpiCloseSegment ends the current segment without drawing its orders again.
func (m *Machine) gpiCloseSegment(p params) int {
    s := m.space(p[0])

    if s.segments.open == nil || s.path.open {
        return pmFalse
    }

    s.segments.open = nil

    return pmTrue
}

// gpiSetTag identifies subsequent output for retained correlation.
func (m *Machine) gpiSetTag(p params) int {
    m.space(p[0]).segments.tag = p[1]

    return pmTrue
}

// gpiQueryTag writes the current tag as one guest LONG.
func (m *Machine) gpiQueryTag(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    m.words(p[1], m.space(p[0]).segments.tag)

    return pmTrue
}

// forgetSegment releases the charge for the header and all retained primitives.
func (p *Presentation) forgetSegment(segment *graphicSegment) {
    p.pictureBudget.orders--

    for _, order := range segment.orders {
        p.pictureBudget.orders -= order.charge()
    }

    p.pictureBudget.textBytes -= segment.textBytes
}

// discardSpace releases selected regions and retained pictures with the PS or its window.
func (p *Presentation) discardSpace(h int) {
    if space := p.spaces[h]; space != nil {
        p.discardSpaceClips(h, space, noSavedClips)

        for _, segment := range space.segments.picture {
            p.forgetSegment(segment)
        }
    }

    delete(p.spaces, h)
}

// gpiDeleteSegment removes one named segment and reports an unknown identifier.
func (m *Machine) gpiDeleteSegment(p params) int {
    if m.space(p[0]).segments.find(p[1]) == nil {
        return pmFalse
    }

    p[2] = p[1]

    return m.gpiDeleteSegments(p)
}

// gpiDeleteSegments deletes an inclusive identifier range. Sparse ranges
// cost only a pass over the existing picture and do not erase the device.
func (m *Machine) gpiDeleteSegments(p params) int {
    c := &m.space(p[0]).segments
    first, last := p[1], p[2]

    if int32(first) < unnamedSegment || int32(last) < int32(first) ||
        c.open != nil && first <= c.open.id && c.open.id <= last {
        return pmFalse
    }

    kept := c.picture[:0]

    for _, segment := range c.picture {
        if segment.id >= first && segment.id <= last {
            m.forgetSegment(segment)
        } else {
            kept = append(kept, segment)
        }
    }

    clear(c.picture[len(kept):])

    c.picture = kept

    return pmTrue
}
