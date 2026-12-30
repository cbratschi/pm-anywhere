package pm

import (
    "image"
    "math"
)

// clipEdges holds the transformed corners of an inclusive world rectangle
// in perimeter order. A model transform can rotate or shear its edges.
type clipEdges [4]pair

// clipRectangle maps the four corners to device pels. Region bands have
// exclusive upper bounds, so their last pel needs room for one more LONG.
func (s *graphicsSpace) clipRectangle(rect image.Rectangle) ([]image.Rectangle, bool) {
    corners := clipEdges{
        {rect.Min.X, rect.Min.Y},
        {rect.Max.X, rect.Min.Y},
        {rect.Max.X, rect.Max.Y},
        {rect.Min.X, rect.Max.Y},
    }
    transform := s.worldToDevice()

    var bounds image.Rectangle

    for i, vertex := range corners {
        xy, ok := transform.apply(vertex)

        if !ok || xy[0] == math.MaxInt32 || xy[1] == math.MaxInt32 {
            return nil, false
        }

        corners[i] = xy
        bounds = bounds.Union(image.Rect(xy[0], xy[1], xy[0] + 1, xy[1] + 1))
    }

    previous := corners[len(corners) - 1]

    for _, point := range corners {
        if point[0] != previous[0] && point[1] != previous[1] {
            return corners.clipBands(bounds)
        }

        previous = point
    }

    return []image.Rectangle{bounds}, true
}

// clipBands samples the closed polygon at integer device pels. A row can
// contribute at most one span because an affine image of a box is convex.
// Bound the scan before multiplying coordinate differences.
func (corners clipEdges) clipBands(bounds image.Rectangle) ([]image.Rectangle, bool) {
    if bounds.Dy() > maxRegionParts {
        return nil, false
    }

    var bands []image.Rectangle

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        left, right := bounds.Max.X, bounds.Min.X - 1
        previous := corners[len(corners) - 1]

        for _, point := range corners {
            a, b := previous, point
            previous = point

            if a[1] > b[1] {
                a, b = b, a
            }

            if y < a[1] || y > b[1] {
                continue
            }

            if a[1] == b[1] {
                left = min(left, a[0], b[0])
                right = max(right, a[0], b[0])

                continue
            }

            //ceil the left edge and floor the right, including exact crossings
            rise := b[1] - a[1]
            delta := (y - a[1]) * (b[0] - a[0])
            x := a[0] + delta / rise
            lower, upper := x, x

            if remainder := delta % rise; remainder < 0 {
                upper--
            } else if remainder > 0 {
                lower++
            }

            left = min(left, lower)
            right = max(right, upper)
        }

        if left > right {
            continue
        }

        span := image.Rect(left, y, right + 1, y + 1)

        if n := len(bands); n > 0 && bands[n - 1].Max.Y == y &&
            bands[n - 1].Min.X == span.Min.X && bands[n - 1].Max.X == span.Max.X {
            bands[n - 1].Max.Y++

            continue
        }

        bands = append(bands, span)
    }

    return bands, true
}

// clipSpace checks the context shared by visibility queries and clip
// changes. The GPI function context table prohibits both in an open path.
func (p *Presentation) clipSpace(h int) (*graphicsSpace, int) {
    s := p.checkedSpace(h)

    if s == nil {
        return nil, pmerrInvHPS
    }

    if s.path.open {
        return nil, pmerrInPath
    }

    return s, rcOK
}

// worldClipRectangle validates an inclusive world RECTL and transforms
// it to disjoint device bands for clip changes and visibility tests.
// A malformed input returns a PM error before any clip is changed.
func (m *Machine) worldClipRectangle(h, at int) ([]image.Rectangle, int) {
    s, code := m.clipSpace(h)

    if code != rcOK {
        return nil, code
    }

    if !m.guestBuffer(at, rectBytes, readAccess) {
        return nil, pmerrInvRect
    }

    rect := m.gpiRect(at)

    if rect.Min.X > rect.Max.X || rect.Min.Y > rect.Max.Y {
        return nil, pmerrInvRect
    }

    parts, ok := s.clipRectangle(rect)

    if !ok {
        return nil, pmerrInvCoordinate
    }

    return parts, rcOK
}

// gpiIntersectClipRectangle changes the selected region in device space
// or creates the first clip for this PS. Only the returned complexity
// includes the graphics field, paint damage and destination boundaries.
func (m *Machine) gpiIntersectClipRectangle(p params) int {
    return m.changeClipRectangle(p[0], p[1], regionIntersection)
}

// gpiExcludeClipRectangle removes the entire transformed rectangle,
// including its border, and returns the effective clipping complexity.
func (m *Machine) gpiExcludeClipRectangle(p params) int {
    return m.changeClipRectangle(p[0], p[1], regionDifference)
}

// changeClipRectangle applies an intersection or difference to the
// selected region. The first exclusion starts with the drawing surface,
// keeping temporary field, visibility and paint limits out of the HRGN.
func (m *Machine) changeClipRectangle(h, at, operation int) int {
    parts, code := m.worldClipRectangle(h, at)

    if code != rcOK {
        return m.pmFailure(code)
    }

    id := m.values[pair{h, psClipRegion}]

    if id == nullHandle && operation == regionIntersection {
        return m.installClipBands(h, id, parts)
    }

    current := m.regionParts(id)

    if id == nullHandle {
        if device := m.clipDeviceBounds(h); !device.Empty() {
            current = []image.Rectangle{device}
        }
    } else if m.regionType(id) == regionError {
        return m.pmFailure(pmerrInvRegion)
    }

    next, ok := combineParts(current, parts, operation)

    if !ok {
        return m.pmFailure(pmerrResourceDepletion)
    }

    return m.installClipBands(h, id, next)
}

// installClipBands verifies the paint intersection budget before replacing
// a selected region or allocating a new one. A failure leaves the previous
// handle and its contents intact.
func (m *Machine) installClipBands(h, id int, parts []image.Rectangle) int {
    if _, ok := windowIntersection(parts, m.paintDamage(h)); !ok {
        return m.pmFailure(pmerrResourceDepletion)
    }

    if id == nullHandle {
        if len(m.regions) >= maxRegions {
            return m.pmFailure(pmerrResourceDepletion)
        }

        id = m.next()
        m.values[pair{h, psClipRegion}] = id
    }

    m.replaceRegion(id, parts)

    _, complexity := m.effectiveClip(h)

    return complexity
}

// clipDeviceBounds returns the device extent before temporary paint,
// visibility and graphics field limits or an application clip are applied.
func (p *Presentation) clipDeviceBounds(h int) image.Rectangle {
    window := p.drawingWindow(h)
    size := p.sizes[window]

    if dst := p.bitmaps[p.values[pair{h, psBitmap}]]; dst != nil {
        size = pair{dst.Bounds().Dx(), dst.Bounds().Dy()}
    } else if window == hwndDesktop {
        size = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
    }

    device := image.Rect(0, 0, size[0], size[1])

    if ps, ok := p.cachedSpaces[h]; ok && p.activePaint(h) == nil && ps.flags & psfParentClip != 0 {
        parent := p.windowParent(window)

        if parent != nullHandle {
            device = p.clipWindowRect(parent, p.origin(window))
        }
    }

    return device
}

// effectiveClip returns the bounds and complexity of the visible device
// rectangles. Clip each band before measuring to preserve gaps between
// bands outside the device. The input bands are disjoint.
func (p *Presentation) effectiveClip(h int) (image.Rectangle, int) {
    return p.measureClip(h, nil)
}

// includeWorldBand expands an inclusive world box using the four outermost
// pels of a nonempty device band. A point or line is valid in this format,
// so image.Rectangle.Empty and Union cannot be used for this accumulation.
func (inverse affine) includeWorldBand(box *image.Rectangle, band image.Rectangle, first bool) bool {
    last := band.Max.Sub(image.Pt(1, 1))
    corners := clipEdges{
        {band.Min.X, band.Min.Y},
        {band.Min.X, last.Y},
        {last.X, last.Y},
        {last.X, band.Min.Y},
    }

    for _, corner := range corners {
        point, ok := inverse.apply(corner)

        if !ok {
            return false
        }

        if first {
            box.Min = image.Pt(point[0], point[1])
            box.Max = box.Min
            first = false

            continue
        }

        box.Min.X = min(box.Min.X, point[0])
        box.Min.Y = min(box.Min.Y, point[1])
        box.Max.X = max(box.Max.X, point[0])
        box.Max.Y = max(box.Max.Y, point[1])
    }

    return true
}

// measureClip returns half-open device bounds or, with an inverse
// transform, the inclusive world bounds specified by GPI2 topic 1349.
// A null world box has both axes reversed. Complexity describes the
// original device coverage even when a query changes coordinates.
func (p *Presentation) measureClip(h int, inverse *affine) (image.Rectangle, int) {
    const beforeOrigin = -1 // Last included coordinate for an empty axis.

    device := p.clipDeviceBounds(h)
    parts, clipped := p.drawingClip(h)

    if !clipped {
        parts = []image.Rectangle{device}
    }

    var bounds, world image.Rectangle
    var area uint64

    for _, part := range parts {
        visible := part.Intersect(device)

        if visible.Empty() {
            continue
        }

        if inverse != nil && !inverse.includeWorldBand(&world, visible, bounds.Empty()) {
            return image.Rectangle{}, regionError
        }

        bounds = bounds.Union(visible)
        area += regionRectArea(visible)
    }

    if bounds.Empty() {
        if inverse != nil {
            bounds.Max = image.Pt(beforeOrigin, beforeOrigin)
        }

        return bounds, regionEmpty
    }

    complexity := regionComplex

    if regionRectArea(bounds) == area {
        complexity = regionRectangle
    }

    if inverse != nil {
        return world, complexity
    }

    return bounds, complexity
}

// noSavedClips discards the entire clip stack when its device goes away.
const noSavedClips = 0

// discardSpaceClips retires references selected into a discarded PS or
// stack frame. Keep the selected handle of each retained snapshot alive.
// Regions the application already deselected remain its responsibility.
func (p *Presentation) discardSpaceClips(h int, space *graphicsSpace, keep int) {
    active := p.activePaint(h)

    release := func(id int) {
        //preexisting selections are owned by the caller of WinBeginPaint
        if id == nullHandle || active != nil && id <= active.serial {
            return
        }

        for _, state := range space.saved[:keep] {
            if state.values[psClipRegion] == id {
                return
            }
        }

        delete(p.regions, id)
        delete(p.bands, id)
    }

    key := pair{h, psClipRegion}

    release(p.values[key])
    delete(p.values, key)

    for _, state := range space.saved[keep:] {
        release(state.values[psClipRegion])
        delete(state.values, psClipRegion)
    }
}
