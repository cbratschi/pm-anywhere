package pm

import (
    "cmp"
    "image"
    "slices"
)

// regionStartOffset and the following byte offsets describe the four
// ULONG fields in PMGPI.H's flat RGNRECT structure.
const (
    regionStartOffset     = iota * dwordBytes // ircStart, one-based rectangle number.
    regionCapacityOffset                      // crc, capacity or bounded query result.
    regionReturnedOffset                      // crcReturned, number of rectangles.
    regionDirectionOffset                     // ulDirection, leading-edge order.
    regionControlBytes
)

// firstRegionRect is the initial one-based cursor. The RECTDIR_* selectors
// order rows by their leading edge, then rectangles by their leading side.
const (
    firstRegionRect   = 1
    minRegionCapacity = 1 // RGNRECT.crc must allow at least one output rectangle.

    regionLeftTop     = 1 // RECTDIR_LFRT_TOPBOT
    regionRightTop    = 2 // RECTDIR_RTLF_TOPBOT
    regionLeftBottom  = 3 // RECTDIR_LFRT_BOTTOP
    regionRightBottom = 4 // RECTDIR_RTLF_BOTTOP
)

// regionOrder compares two rectangles in an OS/2 RGNRECT enumeration direction.
func regionOrder(a, b image.Rectangle, direction int) int {
    if direction == regionLeftTop || direction == regionRightTop {
        if a.Max.Y != b.Max.Y {
            return cmp.Compare(b.Max.Y, a.Max.Y)
        }
    } else if a.Min.Y != b.Min.Y {
        return cmp.Compare(a.Min.Y, b.Min.Y)
    }

    if direction == regionRightTop || direction == regionRightBottom {
        return cmp.Compare(b.Max.X, a.Max.X)
    }

    return cmp.Compare(a.Min.X, b.Min.X)
}

// boundedRegionRects returns the intersections and RRGN_* classification
// of a device bound. Return a single rectangle for complete coverage so
// that the count-only result also suffices for the subsequent array query.
func boundedRegionRects(parts []image.Rectangle, bound image.Rectangle) ([]image.Rectangle, int) {
    coverage := regionCoverage(parts, bound)

    switch coverage {
        case regionRectOutside:
            return nil, coverage

        case regionRectInside:
            return []image.Rectangle{bound}, coverage
    }

    clipped := make([]image.Rectangle, 0, len(parts))

    for _, part := range parts {
        if cut := part.Intersect(bound); !cut.Empty() {
            clipped = append(clipped, cut)
        }
    }

    return clipped, coverage
}

// gpiQueryRegionRects enumerates clipped device rectangles from a one-based
// start. A null array returns the full count and resets the cursor. For a
// bounded count, crc reports the rectangle's relationship to the region.
func (m *Machine) gpiQueryRegionRects(p params) int {
    h, id, bound, control, out := p[0], p[1], p[2], p[3], p[4]
    owner, code := m.queryRegionOwner(h, id)

    if code != rcOK {
        return m.pmFailure(code)
    }

    if !m.guestBuffer(control, regionControlBytes, readAccess | writeAccess) {
        return m.pmFailure(pmerrInvRegionControl)
    }

    parts := owner.regionParts(id)
    capacity := m.word(control + regionCapacityOffset)
    countResult := capacity

    if bound != nullPointer {
        if !m.guestBuffer(bound, rectBytes, readAccess) {
            return m.pmFailure(pmerrInvRect)
        }

        rect := m.gpiRect(bound)

        if rect.Min.X > rect.Max.X || rect.Min.Y > rect.Max.Y {
            return m.pmFailure(pmerrInvRect)
        }

        parts, countResult = boundedRegionRects(parts, rect)
    } else if out != nullPointer {
        //sort only a private copy of the stored device bands
        parts = slices.Clone(parts)
    }

    if out == nullPointer {
        m.words(control, firstRegionRect, countResult, len(parts))

        return pmTrue
    }

    direction := m.word(control + regionDirectionOffset)

    if capacity < minRegionCapacity || direction < regionLeftTop || direction > regionRightBottom {
        return m.pmFailure(pmerrInvRegionControl)
    }

    //the Toolkit's REGN05 example also restarts enumeration with zero
    start := max(firstRegionRect, m.word(control + regionStartOffset))
    skip := min(start - firstRegionRect, len(parts))
    count := min(capacity, len(parts) - skip)

    if count > 0 && !m.guestBuffer(out, count * rectBytes, writeAccess) {
        return m.pmFailure(pmerrInvRect)
    }

    slices.SortFunc(parts, func(a, b image.Rectangle) int {
        return regionOrder(a, b, direction)
    })

    for i, rect := range parts[skip : skip + count] {
        m.putGPIRect(out + i * rectBytes, rect)
    }

    m.words(control, start + count, capacity, count)

    return pmTrue
}
