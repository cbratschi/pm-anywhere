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

// gpiIntersectClipRectangle changes the selected region in device space
// or creates the first clip for this PS. Only the returned complexity
// includes the graphics field, paint damage and destination boundaries.
func (m *Machine) gpiIntersectClipRectangle(p params) int {
    h, at := p[0], p[1]
    s := m.checkedSpace(h)

    if s == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if !m.guestBuffer(at, rectBytes, readAccess) {
        return m.pmFailure(pmerrInvRect)
    }

    rect := m.gpiRect(at)

    if rect.Min.X > rect.Max.X || rect.Min.Y > rect.Max.Y {
        return m.pmFailure(pmerrInvRect)
    }

    parts, ok := s.clipRectangle(rect)

    if !ok {
        return m.pmFailure(pmerrInvCoordinate)
    }

    key := pair{h, psClipRegion}
    id := m.values[key]

    if id == nullHandle {
        if len(m.regions) >= maxRegions {
            return regionError
        }

        id = m.next()
        m.values[key] = id
    } else {
        if m.regionType(id) == regionError {
            return m.pmFailure(pmerrInvRegion)
        }

        parts, ok = combineParts(m.regionParts(id), parts, regionIntersection)

        if !ok {
            return regionError
        }
    }

    m.replaceRegion(id, parts)

    _, complexity := m.effectiveClip(h)

    return complexity
}

// effectiveClip returns the bounds and complexity of the visible device
// rectangles. Clip each band before measuring to preserve gaps between
// bands outside the device. The input bands are disjoint.
func (p *Presentation) effectiveClip(h int) (image.Rectangle, int) {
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

    if device.Empty() {
        return image.Rectangle{}, regionEmpty
    }

    parts, clipped := p.drawingClip(h)

    if !clipped {
        return device, regionRectangle
    }

    var bounds image.Rectangle
    var area int64

    for _, part := range parts {
        visible := part.Intersect(device)
        bounds = bounds.Union(visible)
        area += int64(visible.Dx()) * int64(visible.Dy())
    }

    if bounds.Empty() {
        return image.Rectangle{}, regionEmpty
    }

    if int64(bounds.Dx()) * int64(bounds.Dy()) == area {
        return bounds, regionRectangle
    }

    return bounds, regionComplex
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
