package pm

import (
    "image"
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
    var area int64

    for _, part := range parts {
        bounds = bounds.Union(part)
        area += int64(part.Dx()) * int64(part.Dy())
    }

    p.regions[id] = bounds

    delete(p.bands, id)

    if bounds.Empty() {
        return regionEmpty
    }

    if int64(bounds.Dx()) * int64(bounds.Dy()) == area {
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
    parts := slices.Clone(src)
    budget := maxRegionComparisons

    var next []image.Rectangle

    for _, cut := range cuts {
        budget -= len(parts)

        if budget < 0 {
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

// readRegion unions an array of guest RECTLs, eliminating overlapping pixels.
func (m *Machine) readRegion(count, at int) ([]image.Rectangle, bool) {
    if count < 0 || count > 1024 || count > 0 && at == 0 {
        return nil, false
    }

    data := m.read(at, count * 16)
    parts := make([]image.Rectangle, 0, count)

    for i := range count {
        a := pointPair(data[i * 16:])
        b := pointPair(data[i * 16 + 8:])

        if a[0] >= b[0] || a[1] >= b[1] {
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

// regionOrder compares two rectangles in an OS/2 RGNRECT enumeration direction.
func regionOrder(a, b image.Rectangle, direction int) int {
    if direction <= 2 && a.Max.Y != b.Max.Y {
        return b.Max.Y - a.Max.Y
    }

    if direction > 2 && a.Min.Y != b.Min.Y {
        return a.Min.Y - b.Min.Y
    }

    if direction == 2 || direction == 4 {
        return b.Max.X - a.Max.X
    }

    return a.Min.X - b.Min.X
}

// queryRegionRects enumerates clipped rectangles from a one-based start.
// A null array requests the number of rectangles without copying them.
func (m *Machine) queryRegionRects(p params) int {
    if p[3] == 0 || m.regionType(p[1]) == 0 {
        return 0
    }

    parts := slices.Clone(m.regionParts(p[1]))

    if p[2] != 0 {
        limit := m.gpiRect(p[2])
        clipped := parts[:0]

        for _, r := range parts {
            if part := r.Intersect(limit); !part.Empty() {
                clipped = append(clipped, part)
            }
        }

        parts = clipped
    }

    start := max(0, m.word(p[3]) - 1)
    count, direction := m.word(p[3] + 4), m.word(p[3] + 12)

    if direction > 4 {
        return 0
    }

    slices.SortFunc(parts, func(a, b image.Rectangle) int {
        return regionOrder(a, b, direction)
    })

    parts = parts[min(start, len(parts)):]

    if p[4] != 0 {
        parts = parts[:min(count, len(parts))]

        for i, r := range parts {
            m.putGPIRect(p[4] + i * 16, r)
        }
    }

    m.words(p[3] + 8, len(parts))

    return 1
}

// regionAPI handles guest region lifetime, clipping, combination and painting.
func (m *Machine) regionAPI(api string, p params) int {
    h, id := p[0], p[1]

    switch api {
        case "GpiCreateRegion":
            if len(m.regions) >= 1024 {
                return 0
            }

            parts, ok := m.readRegion(p[1], p[2])

            if !ok {
                return 0
            }

            id = m.next()

            m.replaceRegion(id, parts)

            return id

        case "GpiSetClipRegion":
            if id != 0 && m.regionType(id) == 0 {
                return 0
            }

            key := pair{h, psClipRegion}

            if p[2] != 0 {
                m.words(p[2], m.values[key])
            }

            m.values[key] = id

            if id == 0 {
                return 2
            }

            return m.regionType(id)

        case "GpiQueryClipRegion":
            return m.values[pair{h, psClipRegion}]

        case "GpiQueryClipBox":
            if p[1] == 0 {
                return 0
            }

            size := m.sizes[h]

            if dst := m.bitmaps[m.values[pair{h, psBitmap}]]; dst != nil {
                size = pair{dst.Bounds().Dx(), dst.Bounds().Dy()}
            }

            bounds := image.Rect(0, 0, size[0], size[1])
            clip := m.values[pair{h, psClipRegion}]

            if clip != 0 {
                bounds = bounds.Intersect(m.regions[clip])
            }

            m.putGPIRect(p[1], bounds)

            if bounds.Empty() {
                return 1
            }

            return max(2, m.regionType(clip))
    }

    if m.regionType(id) == 0 {
        return 0
    }

    switch api {
        case "GpiSetRegion":
            parts, ok := m.readRegion(p[2], p[3])

            if !ok {
                return 0
            }

            m.replaceRegion(id, parts)

        case "GpiOffsetRegion":
            if p[2] == 0 {
                return 0
            }

            vector := m.gpiPoint(p[2])
            offset := image.Pt(vector[0], vector[1])
            parts := slices.Clone(m.regionParts(id))

            for i := range parts {
                r := parts[i].Add(offset)

                if !validDeviceRect(r) {
                    return 0
                }

                parts[i] = r
            }

            m.replaceRegion(id, parts)

        case "GpiCombineRegion":
            if m.regionType(p[2]) == 0 || p[4] != 2 && m.regionType(p[3]) == 0 {
                return 0
            }

            parts, ok := combineParts(m.regionParts(p[2]), m.regionParts(p[3]), p[4])

            if !ok {
                return 0
            }

            return m.replaceRegion(id, parts)

        case "GpiQueryRegionRects":
            return m.queryRegionRects(p)

        case "GpiDestroyRegion":
            delete(m.regions, id)
            delete(m.bands, id)

        case "GpiPaintRegion":
            for _, r := range m.regionParts(id) {
                m.paintArea(h, r)
            }

        default:
            return 0
    }

    return 1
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

// gpiCreateRegion constructs a region from disjoint guest rectangles.
func (m *Machine) gpiCreateRegion(p params) int {
    if len(m.regions) >= maxRegions {
        return nullHandle
    }

    parts, ok := m.readRegion(p[1], p[2])

    if !ok {
        return nullHandle
    }

    id := m.next()

    m.replaceRegion(id, parts)

    return id
}

// gpiSetClipRegion writes the old clip and selects a new region, returning its
// complexity.
func (m *Machine) gpiSetClipRegion(p params) int {
    h, id := p[0], p[1]

    if id != nullHandle && m.regionType(id) == regionError {
        return regionError
    }

    key := pair{h, psClipRegion}

    if p[2] != nullPointer {
        m.words(p[2], m.values[key])
    }

    m.values[key] = id

    if id == nullHandle {
        return regionRectangle
    }

    return m.regionType(id)
}

// gpiQueryClipRegion returns the selected clip handle.
func (m *Machine) gpiQueryClipRegion(p params) int {
    return m.values[pair{p[0], psClipRegion}]
}

// gpiQueryClipBox intersects the destination and active clip bounds.
func (m *Machine) gpiQueryClipBox(p params) int {
    h := p[0]

    if p[1] == nullPointer {
        return regionError
    }

    size := m.sizes[h]

    if dst := m.bitmaps[m.values[pair{h, psBitmap}]]; dst != nil {
        size = pair{dst.Bounds().Dx(), dst.Bounds().Dy()}
    }

    bounds := image.Rect(0, 0, size[0], size[1])
    complexity := regionRectangle

    if parts, clipped := m.drawingClip(h); clipped {
        bounds = bounds.Intersect(regionBounds(parts))

        if len(parts) > 1 {
            complexity = regionComplex
        }
    }

    m.putGPIRect(p[1], bounds)

    if bounds.Empty() {
        return regionEmpty
    }

    return complexity
}

// gpiSetRegion replaces a region after validating the entire guest rectangle array.
func (m *Machine) gpiSetRegion(p params) int {
    id := p[1]

    if m.regionType(id) == regionError {
        return regionError
    }

    parts, ok := m.readRegion(p[2], p[3])

    if !ok {
        return pmFalse
    }

    m.replaceRegion(id, parts)

    return pmTrue
}

// gpiOffsetRegion translates a region only if every resulting rectangle fits the
// device.
func (m *Machine) gpiOffsetRegion(p params) int {
    id := p[1]

    if m.regionType(id) == regionError {
        return regionError
    }

    if p[2] == nullPointer {
        return pmFalse
    }

    vector := m.gpiPoint(p[2])
    offset := image.Pt(vector[0], vector[1])
    parts := slices.Clone(m.regionParts(id))

    for i := range parts {
        r := parts[i].Add(offset)

        if !validDeviceRect(r) {
            return pmFalse
        }

        parts[i] = r
    }

    m.replaceRegion(id, parts)

    return pmTrue
}

// gpiCombineRegion applies the requested set operation and reports the new
// complexity.
func (m *Machine) gpiCombineRegion(p params) int {
    id := p[1]

    if m.regionType(id) == regionError {
        return regionError
    }

    if m.regionType(p[2]) == regionError || p[4] != regionCopy && m.regionType(p[3]) == regionError {
        return pmFalse
    }

    parts, ok := combineParts(m.regionParts(p[2]), m.regionParts(p[3]), p[4])

    if !ok {
        return pmFalse
    }

    return m.replaceRegion(id, parts)
}

// gpiQueryRegionRects enumerates the requested rectangles of a valid region.
func (m *Machine) gpiQueryRegionRects(p params) int {
    id := p[1]

    if m.regionType(id) == regionError {
        return regionError
    }

    return m.queryRegionRects(p)
}

// gpiDestroyRegion releases both the region bounds and any disjoint bands.
func (m *Machine) gpiDestroyRegion(p params) int {
    id := p[1]

    if m.regionType(id) == regionError {
        return regionError
    }

    delete(m.regions, id)
    delete(m.bands, id)

    return pmTrue
}

// gpiPaintRegion fills each part of a valid region.
func (m *Machine) gpiPaintRegion(p params) int {
    id := p[1]

    if m.regionType(id) == regionError {
        return regionError
    }

    for _, r := range m.regionParts(id) {
        m.paintArea(p[0], r)
    }

    return pmTrue
}

// validDeviceRect rejects an offset that would wrap a signed OS/2 LONG.
func validDeviceRect(r image.Rectangle) bool {
    return r.Min.X >= -1 << 31 && r.Min.Y >= -1 << 31 &&
        r.Max.X < 1 << 31 && r.Max.Y < 1 << 31
}
