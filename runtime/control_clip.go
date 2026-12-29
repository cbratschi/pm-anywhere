package pm

import (
    "cmp"
    "image"
    "slices"
)

// bounds returns the full client rectangle of a laid-out control.
func (box ControlBox) bounds() image.Rectangle {
    return image.Rect(box.X, box.Y, box.X + box.W, box.Y + box.H)
}

// withBounds substitutes a visible rectangle without changing the caption.
func (box ControlBox) withBounds(area image.Rectangle) ControlBox {
    box.X, box.Y, box.W, box.H = area.Min.X, area.Min.Y, area.Dx(), area.Dy()

    return box
}

// intersectControl applies the next ancestor's clip to an editor or
// scrollbar. A nil clip denotes the full box, an empty one hides the child.
func intersectControl(box ControlBox, current, visible []image.Rectangle) []image.Rectangle {
    if current == nil {
        current = []image.Rectangle{box.bounds()}
    }

    parts, ok := combineParts(current, visible, regionIntersection)

    if !ok {
        return []image.Rectangle{}
    }

    return controlRegion(box.bounds(), parts)
}

// clipArea sums disjoint rectangular clips in pels. The original frame
// and a solid partial clip can both span more than one input band.
func clipArea(parts []image.Rectangle) int64 {
    var area int64

    for _, part := range parts {
        area += int64(part.Dx()) * int64(part.Dy())
    }

    return area
}

// joinClipBands joins consecutive spans with identical opposite edges.
// Transpose each surviving rectangle in place for the next pass. Two
// passes join both axes and restore the original coordinate system.
func joinClipBands(parts []image.Rectangle) []image.Rectangle {
    slices.SortFunc(parts, func(a, b image.Rectangle) int {
        return cmp.Or(
            cmp.Compare(a.Min.X, b.Min.X),
            cmp.Compare(a.Max.X, b.Max.X),
            cmp.Compare(a.Min.Y, b.Min.Y),
        )
    })

    joined := parts[:0]

    for _, part := range parts {
        rotated := image.Rect(part.Min.Y, part.Min.X, part.Max.Y, part.Max.X)

        if len(joined) != 0 {
            last := &joined[len(joined) - 1]

            if last.Max.X == rotated.Min.X && last.Min.Y == rotated.Min.Y && last.Max.Y == rotated.Max.Y {
                last.Max.X = rotated.Max.X

                continue
            }
        }

        joined = append(joined, rotated)
    }

    return joined
}

// controlRegion reduces disjoint parts in place inside the given control bounds.
// Avoid allocating a second drawing surface for an entirely visible child
// even when a neighboring window split the area into several rectangles.
func controlRegion(bounds image.Rectangle, parts []image.Rectangle) []image.Rectangle {
    if len(parts) == 0 {
        return []image.Rectangle{}
    }

    area := clipArea(parts)

    if area == int64(bounds.Dx()) * int64(bounds.Dy()) {
        return nil
    }

    if len(parts) > 1 {
        envelope := regionBounds(parts)

        if area == int64(envelope.Dx()) * int64(envelope.Dy()) {
            return append(parts[:0], envelope)
        }

        return joinClipBands(joinClipBands(parts))
    }

    return parts
}

// clippedControl merges only exposed parts of a partially obscured child.
// Every part retains the original glyph positions, path origin and press
// rectangle. Guest calls and control layout run once, even for disjoint parts.
func (v *ClientView) clippedControl(child *ClientView, visible []image.Rectangle) {
    v.controls = v.controls || child.controls

    for _, run := range child.Runs {
        v.addVisibleText(run, run.glyphCell(), visible)
    }

    budget := maxRegionComparisons

    for _, part := range visible {
        budget -= len(child.Marks) + len(child.paths) + len(child.Outline)

        if budget < 0 {
            break
        }

        paths := child.paths

        for i, mark := range child.Marks {
            for len(paths) > 0 && paths[0].before == i {
                v.addClippedPath(paths[0], part)

                paths = paths[1:]
            }

            box := image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H)
            area := box.Intersect(part)

            if !mark.clip.Empty() {
                area = area.Intersect(mark.clip)
            }

            if !area.Empty() {
                if area != box {
                    mark.clip = area
                }

                v.Marks = append(v.Marks, mark)
            }
        }

        for _, path := range paths {
            v.addClippedPath(path, part)
        }

        for _, edge := range child.Outline {
            area := image.Rect(edge.X, edge.Y, edge.X + edge.W, edge.Y + edge.H).Intersect(part)

            if !area.Empty() {
                edge.X, edge.Y, edge.W, edge.H = area.Min.X, area.Min.Y, area.Dx(), area.Dy()
                v.Outline = append(v.Outline, edge)
            }
        }

        for _, box := range child.Buttons {
            if area := box.bounds().Intersect(part); !area.Empty() {
                v.Buttons = append(v.Buttons, box.withBounds(area))
            }
        }
    }

    for _, field := range child.Fields {
        box := field.ControlBox

        if page := field.Viewport; page != nil {
            box.W, box.H = page.Width, page.Height
        }

        field.Clips = intersectControl(box, field.Clips, visible)

        if field.Clips == nil || len(field.Clips) != 0 {
            v.Fields = append(v.Fields, field)
        }
    }

    for _, bar := range child.scrollChildren {
        bar.visible = intersectControl(bar.box, bar.visible, visible)

        v.addScrollChild(bar)
    }
}

// addClippedPath records the position relative to the destination marks
// without modifying the points used to rasterize a vector shape.
func (v *ClientView) addClippedPath(path controlPath, part image.Rectangle) {
    if !path.clip.Empty() {
        part = part.Intersect(path.clip)
    }

    if part.Empty() || !path.bounds(logicalDPI).Overlaps(part) {
        return
    }

    path.before = len(v.Marks)
    path.clip = part
    v.paths = append(v.paths, path)
}
