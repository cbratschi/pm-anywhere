package pm

import "image"

// winMakePoints checks the in-place WPOINT to POINTL conversion. In the
// flat PM ABI WPOINT is an alias for POINTL (IBM PM5, WPOINT). Each pair
// is already two signed LONGs, so every coordinate survives unchanged.
func (m *Machine) winMakePoints(p params) int {
    count := p[2]

    if count < onePoint || count > virtualAddressLimit / pointBytes {
        return pmFalse
    }

    return guestBool(m.guestBuffer(p[1], count * pointBytes, dataPermissions))
}

// winMakeRect validates the whole in/out WRECT. The flat PM definition
// aliases RECTL (IBM PM5, WRECT), including the order of reversed edges.
func (m *Machine) winMakeRect(p params) int {
    return guestBool(m.guestBuffer(p[1], rectBytes, dataPermissions))
}

// winSetRect assigns all four RECTL fields in OS/2 order. Reversed edges
// describe an empty rectangle and must not be exchanged by image.Rect.
func (m *Machine) winSetRect(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    m.words(p[1], p[2], p[3], p[4], p[5])

    return pmTrue
}

// winCopyRect copies the original coordinates, even for an empty rectangle.
func (m *Machine) winCopyRect(p params) int {
    if p[1] == nullPointer || p[2] == nullPointer {
        return pmFalse
    }

    m.putGPIRect(p[1], m.gpiRect(p[2]))

    return pmTrue
}

// winIsRectEmpty tests for a zero or negative extent on either axis.
func (m *Machine) winIsRectEmpty(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    return guestBool(m.gpiRect(p[1]).Empty())
}

// winEqualRect treats all empty rectangles as equal regardless of position.
func (m *Machine) winEqualRect(p params) int {
    if p[1] == nullPointer || p[2] == nullPointer {
        return pmFalse
    }

    return guestBool(m.gpiRect(p[1]).Eq(m.gpiRect(p[2])))
}

// winOffsetRect translates both corners by the signed guest LONG deltas.
func (m *Machine) winOffsetRect(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    delta := image.Pt(int(int32(p[2])), int(int32(p[3])))

    m.putGPIRect(p[1], m.gpiRect(p[1]).Add(delta))

    return pmTrue
}

// winInflateRect moves opposite edges apart. Negative amounts shrink the
// rectangle and can leave its original coordinates in reverse order.
func (m *Machine) winInflateRect(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    r := m.gpiRect(p[1])
    delta := image.Pt(int(int32(p[2])), int(int32(p[3])))

    r.Min = r.Min.Sub(delta)
    r.Max = r.Max.Add(delta)

    m.putGPIRect(p[1], r)

    return pmTrue
}

// combineRects reads both sources before writing the result. The PM return
// value reports whether the destination covers a nonempty area.
func (m *Machine) combineRects(
    p params,
    combine func(image.Rectangle, image.Rectangle) image.Rectangle,
) int {
    if p[1] == nullPointer || p[2] == nullPointer || p[3] == nullPointer {
        return pmFalse
    }

    result := combine(m.gpiRect(p[2]), m.gpiRect(p[3]))

    m.putGPIRect(p[1], result)

    return guestBool(!result.Empty())
}

// winIntersectRect writes an empty RECTL when the inputs merely touch.
func (m *Machine) winIntersectRect(p params) int {
    return m.combineRects(p, image.Rectangle.Intersect)
}

// winUnionRect finds the smallest bounding rectangle of the nonempty inputs.
func (m *Machine) winUnionRect(p params) int {
    return m.combineRects(p, image.Rectangle.Union)
}

// winSubtractRect requires distinct structures. PM keeps the original
// rectangle when the difference cannot be represented by a single RECTL.
func (m *Machine) winSubtractRect(p params) int {
    if p[1] == p[2] || p[1] == p[3] || p[2] == p[3] {
        return pmFalse
    }

    return m.combineRects(p, subtractRect)
}

// subtractRect removes a full-width or full-height strip, or the entire
// source. An interior cut leaves the original bounding rectangle unchanged.
func subtractRect(src, cut image.Rectangle) image.Rectangle {
    const singlePart = 1 // Only one rectangle fits in the destination RECTL.

    parts := splitRect(nil, src, cut)

    if len(parts) == 0 {
        return image.Rectangle{}
    }

    if len(parts) == singlePart {
        return parts[0]
    }

    return src
}
