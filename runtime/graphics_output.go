package pm

import (
    "image"
    "image/draw"
    "math"
)

// simpleRaster keeps the direct worker loop for untransformed, unclipped
// primitives. A path bracket always takes precedence over immediate output.
func (p *Presentation) simpleRaster(h int) bool {
    return p.paintDamage(h) == nil && p.plainDevice(h)
}

// plainDevice allows direct output for identity transforms and default
// drawing controls. Callers must still enforce the system's visible region.
func (p *Presentation) plainDevice(h int) bool {
    s := p.spaces[h]

    if s == nil {
        return p.values[pair{h, psClipRegion}] == nullHandle
    }

    return p.recorders[s.device] == nil &&
        s.field == nil &&
        s.controls[displayControl] != drawControlOff &&
        s.controls[boundaryControl] == drawControlOff &&
        !s.path.open &&
        s.segments.open == nil &&
        s.defaultView == identityTransform &&
        s.model == identityTransform &&
        s.deviceTransform() == identityTransform &&
        p.values[pair{h, psClipRegion}] == nullHandle
}

// paintDevice applies a selected clip region before drawing to memory or
// emitting retained marks. Device coordinates use the PM bottom-left origin.
func (m *Machine) paintDevice(h int, r image.Rectangle, ink int, dotted bool) {
    if r.Empty() {
        return
    }

    if s := m.spaces[h]; s != nil && s.controls[displayControl] == drawControlOff {
        return
    }

    if parts, clipped := m.drawingClip(h); clipped {
        for _, clip := range parts {
            if part := r.Intersect(clip); !part.Empty() {
                m.paintPart(h, part, ink, dotted)
            }
        }

        return
    }

    m.paintPart(h, r, ink, dotted)
}

// paintPart paints one clipped rectangle into an offscreen bitmap, a worker
// surface or a window. RGBA rows run in the opposite direction from GPI.
func (m *Machine) paintPart(h int, r image.Rectangle, ink int, dotted bool) {
    dst := m.writableBitmap(h)

    if dst == nil && m.workerFrame && m.drawingWindow(h) == m.clientHWND && m.surface != nil {
        dst = m.surface.image
        m.surface.dirty = true
    }

    if dst == nil {
        if !dotted && m.invertPicture(h, r) {
            return
        }

        m.mark(h, r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, ink, dotted)

        return
    }

    bounds := dst.Bounds()
    boundsPM := image.Rect(0, 0, bounds.Dx(), bounds.Dy())
    part := r.Intersect(boundsPM)

    if part.Empty() {
        return
    }

    //a solid background clears any pointer fragments from the previous frame
    if !dotted && part == boundsPM {
        delete(m.planes, m.values[pair{h, psBitmap}])
    }

    pixel := rasterColor(m.resolveColor(h, ink))

    if part.Dx() == 1 && part.Dy() == 1 {
        dst.SetRGBA(bounds.Min.X + part.Min.X, bounds.Max.Y - 1 - part.Min.Y, pixel)

        return
    }

    if dotted {
        for y := part.Min.Y; y < part.Max.Y; y++ {
            for x := part.Min.X; x < part.Max.X; x++ {
                if (x - r.Min.X + y - r.Min.Y) & 1 == 0 {
                    dst.SetRGBA(bounds.Min.X + x, bounds.Max.Y - 1 - y, pixel)
                }
            }
        }

        return
    }

    target := image.Rect(
        bounds.Min.X + part.Min.X,
        bounds.Max.Y - part.Max.Y,
        bounds.Min.X + part.Max.X,
        bounds.Max.Y - part.Min.Y,
    )

    draw.Draw(dst, target, image.NewUniform(pixel), image.Point{}, draw.Src)
}

// drawBox records or draws an inclusive box and advances the current point.
func (m *Machine) drawBox(p params) int {
    if p[2] == nullPointer {
        return pmFalse
    }

    h := p[0]
    a, b := m.positions[h], m.gpiPoint(p[2])
    m.positions[h] = b

    if s := m.spaces[h]; s != nil && s.path.open {
        return s.path.add([]pair{a, {b[0], a[1]}, b, {a[0], b[1]}, a}, true)
    }

    draw, ok := m.retainOrder(h, graphicOrder{kind: orderBox, start: a, end: b, box: p[1]})

    if !ok {
        return pmFalse
    }

    if !draw {
        return pmTrue
    }

    return m.outputBox(h, a, b, p[1])
}

// outputBox maps opposite corners for axis-aligned boxes and all four
// corners for rotated boxes. It never edits a retained segment.
func (m *Machine) outputBox(h int, a, b pair, style int) int {
    const defaultPathOptions = 0 // Default alternate fill, including the boundary.

    if s := m.spaces[h]; s != nil {
        transform := s.worldToDevice()

        if transform.xy != 0 || transform.yx != 0 {
            if page := m.recorders[s.device]; page != nil {
                page.failed = true

                return pmFalse
            }

            points := []pair{a, {b[0], a[1]}, b, {a[0], b[1]}, a}

            return m.outputContours(
                h,
                [][]pair{points},
                style != drawOutline,
                style != drawFill,
                defaultPathOptions,
            )
        }
    }

    first, ok := m.outputPoint(h, a)
    last, visible := m.outputPoint(h, b)

    if !ok || !visible {
        return pmTrue
    }

    if page := m.metafileOutput(h); page != nil {
        if style != drawOutline {
            page.box(first, last, metBoxFill, m.resolveColor(h, m.primitiveInk(h, areaPrimitive)))
        }

        if style != drawFill {
            page.box(first, last, metBoxBoundary, m.resolveColor(h, m.primitiveInk(h, linePrimitive)))
        }

        if page.failed {
            return pmFalse
        }

        return pmTrue
    }

    l, r := min(first[0], last[0]), max(first[0], last[0]) + 1
    bottom, top := min(first[1], last[1]), max(first[1], last[1]) + 1

    if style != drawOutline {
        m.paintArea(h, image.Rect(l, bottom, r, top))
    }

    if style != drawFill {
        ink := m.primitiveInk(h, linePrimitive)

        m.paintDevice(h, image.Rect(l, bottom, r, bottom + 1), ink, false)
        m.paintDevice(h, image.Rect(l, top - 1, r, top), ink, false)
        m.paintDevice(h, image.Rect(l, bottom, l + 1, top), ink, false)
        m.paintDevice(h, image.Rect(r - 1, bottom, r, top), ink, false)
    }

    return pmTrue
}

// outputLine projects and draws a single cosmetic line without moving the pen.
func (m *Machine) outputLine(h int, from, to pair) {
    first, ok := m.outputPoint(h, from)
    last, visible := m.outputPoint(h, to)

    if ok && visible {
        if page := m.metafileOutput(h); page != nil {
            page.line(first, last, m.resolveColor(h, m.primitiveInk(h, linePrimitive)))

            return
        }

        m.strokeSegment(h, first, last, linePel)
    }
}

// strokeSegment renders a line in device coordinates. Geometric path strokes
// may be wider than one pel. Limit traversal even for offscreen guest data.
func (m *Machine) strokeSegment(h int, a, b pair, width int) {
    pattern := m.values[pair{h, psLineType}]

    if pattern == 8 {
        return
    }

    ink := m.primitiveInk(h, linePrimitive)
    x, y, u, v := a[0], a[1], b[0], b[1]
    low, high := width / 2, width - width / 2

    if x == u || y == v {
        if pattern != 1 && pattern != 9 {
            area := image.Rect(min(x, u) - low, min(y, v) - low, max(x, u) + high, max(y, v) + high)

            m.paintDevice(h, area, ink, false)

            return
        }

        if !m.workerFrame && m.sizes[m.drawingWindow(h)] != (pair{}) {
            if _, clipped := m.drawingClip(h); !clipped {
                m.dottedLine(h, x, y, u, v, pattern == 9)

                return
            }
        }
    }

    dx, dy := u - x, v - y
    steps := max(dx, -dx, dy, -dy)

    if steps < 1 || steps > maxSurfaceAxis {
        return
    }

    for i := 0; i <= steps; i++ {
        if pattern == 1 && i % 2 != 0 || pattern == 9 && i % 2 == 0 {
            continue
        }

        cx := x + int(math.Round(float64(dx * i) / float64(steps)))
        cy := y + int(math.Round(float64(dy * i) / float64(steps)))

        m.paintDevice(h, image.Rect(cx - low, cy - low, cx + high, cy + high), ink, false)
    }
}
