package pm

import (
    "image"
    "math"
    "slices"
)

// maxRegionParts bounds the number of independent rectangles held by a region.
const maxRegionParts = 8192

// maxRegionComparisons bounds work when intersecting or subtracting complex regions.
const maxRegionComparisons = 4 << 20

// regionParts returns disjoint device rectangles. Simple regions need no
// second allocation. Callers must copy before sorting or changing coordinates.
func (p *Presentation) regionParts(id int) []image.Rectangle {
    if bands := p.bands[id]; len(bands) != 0 {
        return bands
    }

    if r := p.regions[id]; !r.Empty() {
        return []image.Rectangle{r}
    }

    return nil
}

// replaceRegion installs validated disjoint rectangles and returns the region
// complexity. Adjacent parts covering their entire bounding box collapse to one.
func (p *Presentation) replaceRegion(id int, parts []image.Rectangle) int {
    var bounds image.Rectangle
    var area uint64

    for _, part := range parts {
        bounds = bounds.Union(part)
        area += regionRectArea(part)
    }

    p.regions[id] = bounds

    delete(p.bands, id)

    if bounds.Empty() {
        return regionEmpty
    }

    if regionRectArea(bounds) == area {
        return regionRectangle
    }

    p.bands[id] = parts

    return regionComplex
}

// regionType reports the OS/2 complexity code, with zero for an invalid handle.
func (p *Presentation) regionType(id int) int {
    r, ok := p.regions[id]

    if !ok {
        return regionError
    }

    if r.Empty() {
        return regionEmpty
    }

    if len(p.bands[id]) == 0 {
        return regionRectangle
    }

    return regionComplex
}

// splitRect appends the nonoverlapping strips of a rectangle outside cut.
func splitRect(parts []image.Rectangle, r, cut image.Rectangle) []image.Rectangle {
    overlap := r.Intersect(cut)

    if overlap.Empty() {
        return append(parts, r)
    }

    if r.Min.Y < overlap.Min.Y {
        parts = append(parts, image.Rect(r.Min.X, r.Min.Y, r.Max.X, overlap.Min.Y))
    }

    if r.Max.Y > overlap.Max.Y {
        parts = append(parts, image.Rect(r.Min.X, overlap.Max.Y, r.Max.X, r.Max.Y))
    }

    if r.Min.X < overlap.Min.X {
        parts = append(parts, image.Rect(r.Min.X, overlap.Min.Y, overlap.Min.X, overlap.Max.Y))
    }

    if r.Max.X > overlap.Max.X {
        parts = append(parts, image.Rect(overlap.Max.X, overlap.Min.Y, r.Max.X, overlap.Max.Y))
    }

    return parts
}

// subtractRegion removes all cut rectangles. A work limit prevents hostile
// intersections from consuming unbounded time or memory inside a guest call.
func subtractRegion(src, cuts []image.Rectangle) ([]image.Rectangle, bool) {
    budget := maxRegionComparisons

    return subtractRegionWithin(src, cuts, &budget)
}

// subtractRegionWithin shares a comparison limit across related masks.
// It rejects excessive fragmentation without altering the source region.
func subtractRegionWithin(src, cuts []image.Rectangle, budget *int) ([]image.Rectangle, bool) {
    parts := slices.Clone(src)

    var next []image.Rectangle

    for _, cut := range cuts {
        *budget -= len(parts)

        if *budget < 0 {
            return nil, false
        }

        next = next[:0]

        for _, r := range parts {
            next = splitRect(next, r, cut)

            if len(next) > maxRegionParts {
                return nil, false
            }
        }

        parts, next = next, parts
    }

    return parts, true
}

// regionUnion and the other CRGN_* constants are OS/2 region operations.
// Preserve their nonconsecutive ABI values when combining paint damage.
const (
    regionUnion        = 1 // CRGN_OR
    regionCopy         = 2 // CRGN_COPY
    regionXOR          = 4 // CRGN_XOR
    regionIntersection = 6 // CRGN_AND
    regionDifference   = 7 // CRGN_DIFF
)

// combineParts evaluates OS/2 COPY, OR, XOR, AND and DIFF on independent inputs.
// Source and destination handles may refer to the same region.
func combineParts(a, b []image.Rectangle, op int) ([]image.Rectangle, bool) {
    switch op {
        case regionCopy:
            return slices.Clone(a), true

        case regionIntersection:
            if len(a) * len(b) > maxRegionComparisons {
                return nil, false
            }

            var parts []image.Rectangle

            for _, r := range a {
                for _, cut := range b {
                    if clip := r.Intersect(cut); !clip.Empty() {
                        parts = append(parts, clip)

                        if len(parts) > maxRegionParts {
                            return nil, false
                        }
                    }
                }
            }

            return parts, true

        case regionUnion, regionXOR, regionDifference:
            parts, ok := subtractRegion(a, b)

            if !ok || op == regionDifference {
                return parts, ok
            }

            other := b

            if op == regionXOR {
                other, ok = subtractRegion(b, a)
            }

            if !ok || len(parts) + len(other) > maxRegionParts {
                return nil, false
            }

            return append(parts, other...), true
    }

    return nil, false
}

// maxRegionInput limits the cost of normalizing an untrusted RECTL array.
// Each rectangle may need to be split against all previously added strips.
const maxRegionInput = 1024

// readRegion unions guest RECTLs for PMGPI and DIVE after checking the
// whole array. A count of zero denotes an empty region and ignores at.
func (m *Machine) readRegion(count, at int) ([]image.Rectangle, bool) {
    if count == 0 {
        return nil, true
    }

    if count < 0 || count > maxRegionInput || !m.guestBuffer(at, count * rectBytes, readAccess) {
        return nil, false
    }

    data := m.read(at, count * rectBytes)
    parts := make([]image.Rectangle, 0, count)

    for i := range count {
        a := pointPair(data[i * rectBytes:])
        b := pointPair(data[i * rectBytes + pointBytes:])

        if a[0] > b[0] || a[1] > b[1] {
            return nil, false
        }

        if a[0] == b[0] || a[1] == b[1] {
            continue
        }

        r := image.Rect(a[0], a[1], b[0], b[1])
        added, ok := subtractRegion([]image.Rectangle{r}, parts)

        if !ok || len(parts) + len(added) > maxRegionParts {
            return nil, false
        }

        parts = append(parts, added...)
    }

    return parts, true
}

// inputRegion translates validation failures to PMGPI error codes before
// either creation or replacement can modify the handle table.
func (m *Machine) inputRegion(count, at int) ([]image.Rectangle, int) {
    if count < 0 || count > maxRegionInput {
        return nil, pmerrInvLengthOrCount
    }

    parts, ok := m.readRegion(count, at)

    if !ok {
        return nil, pmerrInvRect
    }

    return parts, rcOK
}

// maxRegions bounds handles separately from the per-region rectangle limit.
// The complexity codes match OS/2 RGN_ERROR, RGN_NULL, RGN_RECT and RGN_COMPLEX.
const (
    maxRegions      = 1024
    regionError     = 0
    regionEmpty     = 1
    regionRectangle = 2
    regionComplex   = 3
)

// gpiCreateRegion constructs a region from the union of guest rectangles.
func (m *Machine) gpiCreateRegion(p params) int {
    if _, code := m.clipSpace(p[0]); code != rcOK {
        return m.pmFailure(code)
    }

    if len(m.regions) >= maxRegions {
        return m.pmFailure(pmerrResourceDepletion)
    }

    parts, code := m.inputRegion(p[1], p[2])

    if code != rcOK {
        return m.pmFailure(code)
    }

    id := m.next()

    m.replaceRegion(id, parts)

    return id
}

// gpiSetClipRegion writes the previous clip handle and selects the new one.
// Reject a busy region or unreadable HPS before replacing the active clip.
func (m *Machine) gpiSetClipRegion(p params) int {
    h, id, previous := p[0], p[1], p[2]

    if _, code := m.clipSpace(h); code != rcOK {
        return m.pmFailure(code)
    }

    key := pair{h, psClipRegion}

    if id != nullHandle && id != m.values[key] {
        owner, code := m.regionOwner(id)

        if code != rcOK {
            return m.pmFailure(code)
        }

        if owner != m.Presentation {
            return m.pmFailure(pmerrInvRegion)
        }
    }

    if previous != nullPointer {
        if !m.guestBuffer(previous, dwordBytes, writeAccess) {
            return m.pmFailure(pmerrParameterRange)
        }

        m.words(previous, m.values[key])
    }

    m.values[key] = id

    if id == nullHandle {
        return regionRectangle
    }

    return m.regionType(id)
}

// gpiQueryClipRegion returns the selected clip handle for a valid HPS.
func (m *Machine) gpiQueryClipRegion(p params) int {
    if m.checkedSpace(p[0]) == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    return m.values[pair{p[0], psClipRegion}]
}

// gpiQueryClipBox reports the tight inclusive world rectangle around
// visible pels. GpiQueryRegionBox instead returns half-open device bounds.
// Transform every band before accumulating the world extrema so that
// rotation or shear never introduces corners from invisible areas.
func (m *Machine) gpiQueryClipBox(p params) int {
    s := m.checkedSpace(p[0])

    if s == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if !m.guestBuffer(p[1], rectBytes, writeAccess) {
        return m.pmFailure(pmerrInvRect)
    }

    inverse, ok := s.worldToDevice().inverse()

    if !ok {
        return m.pmFailure(pmerrCoordinateOverflow)
    }

    box, complexity := m.measureClip(p[0], &inverse)

    if complexity == regionError {
        return m.pmFailure(pmerrCoordinateOverflow)
    }

    m.putGPIRect(p[1], box)

    return complexity
}

// gpiSetRegion replaces a region after validating the entire guest rectangle array.
func (m *Machine) gpiSetRegion(p params) int {
    owner, code := m.queryRegionOwner(p[0], p[1])

    if code != rcOK {
        return m.pmFailure(code)
    }

    parts, code := m.inputRegion(p[2], p[3])

    if code != rcOK {
        return m.pmFailure(code)
    }

    owner.replaceRegion(p[1], parts)

    return pmTrue
}

// gpiOffsetRegion translates a region only if every resulting rectangle fits
// the device. The offset is a device vector and skips world transformation.
func (m *Machine) gpiOffsetRegion(p params) int {
    id := p[1]
    owner, code := m.regionOperand(p[0], id)

    if code != rcOK {
        return m.pmFailure(code)
    }

    if !m.guestBuffer(p[2], pointBytes, readAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    vector := m.gpiPoint(p[2])
    offset := image.Pt(vector[0], vector[1])
    parts := slices.Clone(owner.regionParts(id))

    for i := range parts {
        r := parts[i].Add(offset)

        if !validDeviceRect(r) {
            return m.pmFailure(pmerrInvCoordinate)
        }

        parts[i] = r
    }

    owner.replaceRegion(id, parts)

    return pmTrue
}

// gpiCombineRegion checks all participating handles before replacing the
// destination. CRGN_COPY ignores the second handle, even if it is invalid.
func (m *Machine) gpiCombineRegion(p params) int {
    id, first, second, mode := p[1], p[2], p[3], p[4]
    dest, code := m.regionOperand(p[0], id)

    if code != rcOK {
        return m.pmFailure(code)
    }

    left, code := m.regionOwner(first)

    if code != rcOK {
        return m.pmFailure(code)
    }

    var other []image.Rectangle

    if mode != regionCopy {
        if mode != regionIntersection && mode != regionUnion &&
            mode != regionDifference && mode != regionXOR {
            return m.pmFailure(pmerrInvRegionMix)
        }

        right, code := m.regionOwner(second)

        if code != rcOK {
            return m.pmFailure(code)
        }

        other = right.regionParts(second)
    }

    parts, ok := combineParts(left.regionParts(first), other, mode)

    if !ok {
        return m.pmFailure(pmerrResourceDepletion)
    }

    return dest.replaceRegion(id, parts)
}

// gpiDestroyRegion releases both the region bounds and any disjoint bands
// once the region is no longer selected for clipping.
func (m *Machine) gpiDestroyRegion(p params) int {
    id := p[1]
    owner, code := m.regionOperand(p[0], id)

    if code != rcOK {
        return m.pmFailure(code)
    }

    delete(owner.regions, id)
    delete(owner.bands, id)

    return pmTrue
}

// gpiPaintRegion fills each part of an unselected region in device space.
func (m *Machine) gpiPaintRegion(p params) int {
    owner, code := m.regionOperand(p[0], p[1])

    if code != rcOK {
        return m.pmFailure(code)
    }

    for _, r := range owner.regionParts(p[1]) {
        m.paintArea(p[0], r)
    }

    return pmTrue
}

// validDeviceRect rejects an offset that would wrap a signed OS/2 LONG.
func validDeviceRect(r image.Rectangle) bool {
    return r.Min.X >= math.MinInt32 && r.Min.Y >= math.MinInt32 &&
        r.Max.X <= math.MaxInt32 && r.Max.Y <= math.MaxInt32
}
