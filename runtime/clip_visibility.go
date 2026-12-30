package pm

import (
    "image"
    "slices"
)

// pointInvisible and the other PMGPI.H visibility indicators are LONGs.
// PVIS_ERROR and RVIS_ERROR both use the zero return from pmFailure.
const (
    pointInvisible = 1 // PVIS_INVISIBLE
    pointVisible   = 2 // PVIS_VISIBLE

    rectInvisible = 1 // RVIS_INVISIBLE
    rectPartial   = 2 // RVIS_PARTIAL
    rectVisible   = 3 // RVIS_VISIBLE
)

// worldClipPoint converts a guest POINTL to a device point or displacement.
// A displacement follows the linear transform without the origin translation.
// Invalid inputs return a PM error without changing the current position.
func (m *Machine) worldClipPoint(h, at int, displacement bool) (image.Point, int) {
    s, code := m.clipSpace(h)

    if code != rcOK {
        return image.Point{}, code
    }

    if !m.guestBuffer(at, pointBytes, readAccess) {
        return image.Point{}, pmerrParameterRange
    }

    transform := s.worldToDevice()
    overflow := pmerrInvCoordinate

    if displacement {
        const noTranslation = 0 // A vector has no origin offset.

        transform.dx, transform.dy = noTranslation, noTranslation
        overflow = pmerrCoordinateOverflow
    }

    point, ok := transform.apply(m.gpiPoint(at))

    if !ok {
        return image.Point{}, overflow
    }

    return image.Pt(point[0], point[1]), rcOK
}

// gpiPtVisible tests a world point against the current device, graphics
// field, selected application clip and visible portion of the window.
func (m *Machine) gpiPtVisible(p params) int {
    h := p[0]
    pel, code := m.worldClipPoint(h, p[1], false)

    if code != rcOK {
        return m.pmFailure(code)
    }

    parts, clipped := m.drawingClip(h)

    if !pel.In(m.clipDeviceBounds(h)) {
        return pointInvisible
    }

    if !clipped {
        return pointVisible
    }

    for _, part := range parts {
        if pel.In(part) {
            return pointVisible
        }
    }

    return pointInvisible
}

// gpiRectVisible tests an inclusive world rectangle against the effective
// device clip. Both sets of device bands are disjoint, so each covered pel
// contributes once even when a shear splits the rectangle across rows.
func (m *Machine) gpiRectVisible(p params) int {
    h := p[0]
    parts, code := m.worldClipRectangle(h, p[1])

    if code != rcOK {
        return m.pmFailure(code)
    }

    limits, clipped := m.drawingClip(h)
    device := m.clipDeviceBounds(h)

    if len(parts) * len(limits) > maxRegionComparisons {
        return m.pmFailure(pmerrResourceDepletion)
    }

    var total, visible uint64

    for _, part := range parts {
        total += regionRectArea(part)
        target := part.Intersect(device)

        if !clipped {
            visible += regionRectArea(target)

            continue
        }

        for _, limit := range limits {
            visible += regionRectArea(target.Intersect(limit))
        }
    }

    if visible == 0 {
        return rectInvisible
    }

    if visible == total {
        return rectVisible
    }

    return rectPartial
}

// gpiOffsetClipRegion moves the selected device bands by a world vector.
// An unrestricted clip remains unrestricted. A coordinate overflow leaves
// every band in its original position.
func (m *Machine) gpiOffsetClipRegion(p params) int {
    h := p[0]
    offset, code := m.worldClipPoint(h, p[1], true)

    if code != rcOK {
        return m.pmFailure(code)
    }

    id := m.values[pair{h, psClipRegion}]

    if id == nullHandle {
        _, complexity := m.effectiveClip(h)

        return complexity
    }

    if m.regionType(id) == regionError {
        return m.pmFailure(pmerrInvRegion)
    }

    parts := slices.Clone(m.regionParts(id))

    for i := range parts {
        moved := parts[i].Add(offset)

        if !validDeviceRect(moved) {
            return m.pmFailure(pmerrCoordinateOverflow)
        }

        parts[i] = moved
    }

    return m.installClipBands(h, id, parts)
}
