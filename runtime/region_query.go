package pm

import (
    "image"
    "slices"
)

// regionPointOutside and the other PMGPI.H results are LONGs. Each query's
// error code is zero, which pmFailure returns after setting WinGetLastError.
const (
    regionPointOutside = 1 // PRGN_OUTSIDE
    regionPointInside  = 2 // PRGN_INSIDE

    regionRectOutside = 1 // RRGN_OUTSIDE
    regionRectPartial = 2 // RRGN_PARTIAL
    regionRectInside  = 3 // RRGN_INSIDE

    regionNotEqual = 1 // EQRGN_NOTEQUAL
    regionEqual    = 2 // EQRGN_EQUAL
)

// regionOperand resolves a region for calls forbidden inside GpiBeginPath.
// The GPI Function Context table permits GpiQueryRegionBox,
// GpiQueryRegionRects and GpiSetRegion during path construction.
// Those calls use queryRegionOwner directly.
func (p *Presentation) regionOperand(h, id int) (*Presentation, int) {
    if _, code := p.clipSpace(h); code != rcOK {
        return nil, code
    }

    return p.regionOwner(id)
}

// queryRegionOwner resolves a process-owned region on the virtual display.
// A region selected into any presentation space is unavailable to queries
// until deselected, even when the caller uses another HPS.
func (p *Presentation) queryRegionOwner(h, id int) (*Presentation, int) {
    if p.checkedSpace(h) == nil {
        return nil, pmerrInvHPS
    }

    return p.regionOwner(id)
}

// regionOwner resolves a region without allowing a selected clip to be
// inspected or changed through ordinary region functions.
func (p *Presentation) regionOwner(id int) (*Presentation, int) {
    owner := p.updateRegionOwner(id)

    if owner == nil {
        return nil, pmerrInvRegion
    }

    for key, selected := range owner.values {
        if key[1] == psClipRegion && selected == id {
            return nil, pmerrRegionIsClip
        }
    }

    return owner, rcOK
}

// gpiPtInRegion tests a device POINTL against the region's half-open bands.
// The upper and right edges are outside. No world transform applies.
func (m *Machine) gpiPtInRegion(p params) int {
    h, id, at := p[0], p[1], p[2]
    owner, code := m.regionOperand(h, id)

    if code != rcOK {
        return m.pmFailure(code)
    }

    if !m.guestBuffer(at, pointBytes, readAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    point := m.gpiPoint(at)
    pel := image.Pt(point[0], point[1])

    for _, part := range owner.regionParts(id) {
        if pel.In(part) {
            return regionPointInside
        }
    }

    return regionPointOutside
}

// regionRectArea counts device pels in a noninverted rectangle. The difference
// between two signed LONGs can span 32 unsigned bits on each axis.
func regionRectArea(r image.Rectangle) uint64 {
    return uint64(r.Dx()) * uint64(r.Dy())
}

// gpiRectInRegion reports how much of a device RECTL the region covers.
// Its bands are disjoint, so adjacent pieces contribute exactly once.
func (m *Machine) gpiRectInRegion(p params) int {
    h, id, at := p[0], p[1], p[2]
    owner, code := m.regionOperand(h, id)

    if code != rcOK {
        return m.pmFailure(code)
    }

    if !m.guestBuffer(at, rectBytes, readAccess) {
        return m.pmFailure(pmerrInvRect)
    }

    rect := m.gpiRect(at)

    if rect.Min.X > rect.Max.X || rect.Min.Y > rect.Max.Y {
        return m.pmFailure(pmerrInvRect)
    }

    return regionCoverage(owner.regionParts(id), rect)
}

// regionCoverage classifies a half-open device rectangle against disjoint
// region bands. A completely covered rectangle can span several bands.
func regionCoverage(parts []image.Rectangle, rect image.Rectangle) int {
    var covered uint64

    for _, part := range parts {
        covered += regionRectArea(rect.Intersect(part))
    }

    if covered == 0 {
        return regionRectOutside
    }

    if covered == regionRectArea(rect) {
        return regionRectInside
    }

    return regionRectPartial
}

// gpiQueryRegionBox returns the stored device bounds and complexity.
// A null region has coincident edges on both axes.
func (m *Machine) gpiQueryRegionBox(p params) int {
    h, id, at := p[0], p[1], p[2]
    owner, code := m.queryRegionOwner(h, id)

    if code != rcOK {
        return m.pmFailure(code)
    }

    if !m.guestBuffer(at, rectBytes, writeAccess) {
        return m.pmFailure(pmerrInvRect)
    }

    m.putGPIRect(at, owner.regions[id])

    return owner.regionType(id)
}

// regionCorners records changes in coverage along both axes. Summing the
// entries at or below and to the left of a pel recovers its coverage count.
// Internal seams cancel, so equal unions have identical corner counts.
func regionCorners(parts []image.Rectangle, counts map[image.Point]int, sign int) {
    for _, r := range parts {
        counts[r.Min] += sign
        counts[r.Max] += sign
        counts[image.Pt(r.Min.X, r.Max.Y)] -= sign
        counts[image.Pt(r.Max.X, r.Min.Y)] -= sign
    }
}

// gpiEqualRegion compares exact coverage without changing either region.
// Counting corners bounds the work by the number of stored rectangles,
// even for two large regions split in different directions.
func (m *Machine) gpiEqualRegion(p params) int {
    const (
        addFirst       = 1  // Add the first region's coverage.
        subtractSecond = -1 // Remove the second region's coverage.
    )

    h, first, second := p[0], p[1], p[2]
    left, code := m.regionOperand(h, first)

    if code != rcOK {
        return m.pmFailure(code)
    }

    right, code := m.regionOwner(second)

    if code != rcOK {
        return m.pmFailure(code)
    }

    if left.regions[first] != right.regions[second] {
        return regionNotEqual
    }

    a, b := left.regionParts(first), right.regionParts(second)

    if slices.Equal(a, b) {
        return regionEqual
    }

    counts := make(map[image.Point]int)

    regionCorners(a, counts, addFirst)
    regionCorners(b, counts, subtractSecond)

    for _, count := range counts {
        if count != 0 {
            return regionNotEqual
        }
    }

    return regionEqual
}
