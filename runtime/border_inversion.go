package pm

import (
    "image"
    "slices"
)

// inverseRegions retains disjoint DB_DESTINVERT strips for each destination
// window. Capture belongs to input processing and has no effect on the ROP.
type inverseRegions struct {
    windows map[int][]image.Rectangle
    count   int // Shared rectangle budget across all window PSs in the frame.
}

// replace commits one complete region or preserves the previous contents
// if fragmentation would exceed the PM region budget.
func (r *inverseRegions) replace(h int, parts []image.Rectangle) bool {
    count := r.count - len(r.windows[h]) + len(parts)

    if count > maxRegionParts {
        return false
    }

    if len(parts) == 0 {
        delete(r.windows, h)
    } else {
        if r.windows == nil {
            r.windows = make(map[int][]image.Rectangle)
        }

        r.windows[h] = parts
    }

    r.count = count

    return true
}

// overwrite removes only those pels replaced by a later opaque operation.
func (r *inverseRegions) overwrite(h int, area image.Rectangle) {
    parts := r.windows[h]

    if len(parts) == 0 || !slices.ContainsFunc(parts, area.Overlaps) {
        return
    }

    if remaining, ok := subtractRegion(parts, []image.Rectangle{area}); ok {
        r.replace(h, remaining)
    }
}

// borderParts gives each corner to one side. WinDrawBorder draws a solid
// rectangle when the opposite sides touch or overlap. A zero side width
// leaves the perpendicular sides intact.
func borderParts(bounds image.Rectangle, dx, dy int) []image.Rectangle {
    middle := image.Rectangle{
        Min: image.Pt(bounds.Min.X + dx, bounds.Min.Y + dy),
        Max: image.Pt(bounds.Max.X - dx, bounds.Max.Y - dy),
    }

    return splitRect(nil, bounds, middle)
}

// invertBorder applies the clipped symmetric difference to the previous
// destination. Repeating the same operation restores the underlying drawing,
// including color changes along an edge and text or images under the border.
func (p *Presentation) invertBorder(space int, bounds image.Rectangle, dx, dy int, interior bool) bool {
    h := p.drawingWindow(space)
    window := p.clientRect(h)

    if window.Empty() || dx < 0 || dy < 0 {
        return false
    }

    strips := []image.Rectangle{bounds}

    if !interior {
        strips = borderParts(bounds, dx, dy)
    }

    parts, ok := combineParts(strips, []image.Rectangle{window}, regionIntersection)

    if !ok || len(parts) == 0 {
        return ok
    }

    if clip, clipped := p.drawingClip(space); clipped {
        parts, ok = combineParts(parts, clip, regionIntersection)

        if !ok || len(parts) == 0 {
            return ok
        }
    }

    result, ok := combineParts(p.inversions.windows[h], parts, regionXOR)

    if !ok || !p.inversions.replace(h, result) {
        return false
    }

    p.paintSerial++

    return true
}

// inverseMarks maps PM rectangles into the host's top-left device space.
// A white difference mask inverts each destination component independently.
func inverseMarks(out []Mark, parts []image.Rectangle, clip image.Rectangle, x, y int) []Mark {
    for _, r := range parts {
        part := r.Intersect(clip)

        if part.Empty() {
            continue
        }

        out = append(out, Mark{
            X:   x + part.Min.X,
            Y:   y + clip.Max.Y - part.Max.Y,
            W:   part.Dx(),
            H:   part.Dy(),
            RGB: rgbMask,
        })
    }

    return out
}

// addInversions places a window's retained XOR mask above its client image.
func (p *Presentation) addInversions(view *ClientView, h, x, y int) {
    if parts := p.inversions.windows[h]; len(parts) != 0 {
        view.Outline = inverseMarks(view.Outline, parts, p.clientRect(h), x, y)
    }
}
