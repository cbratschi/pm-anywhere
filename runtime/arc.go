package pm

import (
    "image"
    "math"
)

// arcRadiusLimit bounds the number of pixels sampled for a single guest arc.
const arcRadiusLimit = 8192

// arcAxes converts PM's P, Q, R and S parameters into the matrix that maps
// a unit circle onto the requested ellipse, including skew and reflection.
func (s *graphicsSpace) arcAxes() affine {
    return affine{
        xx: float64(s.arc[0]),
        xy: float64(s.arc[3]),
        yx: float64(s.arc[2]),
        yy: float64(s.arc[1]),
    }
}

// ellipsePoints samples a parametric arc in world units. Consecutive duplicate
// pels are dropped to keep small arcs from generating repeated drawing orders.
func ellipsePoints(axes affine, radius, start, sweep float64) ([]pair, bool) {
    extent := radius * max(math.Hypot(axes.xx, axes.yx), math.Hypot(axes.xy, axes.yy))

    if radius < 0 || extent > arcRadiusLimit || math.IsNaN(extent) {
        return nil, false
    }

    if math.Abs(sweep) > 2 * math.Pi {
        sweep = math.Copysign(2 * math.Pi, sweep) + math.Mod(sweep, 2 * math.Pi)
    }

    steps := min(8192, max(1, int(math.Ceil(math.Abs(sweep) * math.Sqrt(2 * extent)))))
    points := make([]pair, 0, steps + 1)

    for i := 0; i <= steps; i++ {
        sin, cos := math.Sincos(start + sweep * float64(i) / float64(steps))
        x := math.Round(axes.dx + radius * (axes.xx * cos + axes.yx * sin))
        y := math.Round(axes.dy + radius * (axes.xy * cos + axes.yy * sin))

        if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 {
            return nil, false
        }

        pt := pair{int(x), int(y)}

        if len(points) == 0 || points[len(points) - 1] != pt {
            points = append(points, pt)
        }
    }

    return points, true
}

// threePointArc solves for the circumcircle in unskewed coordinates, then
// sweeps through the intermediate point before restoring the ellipse axes.
func threePointArc(axes affine, a, b, c pair) ([]pair, bool) {
    inverse, ok := axes.inverse()

    if !ok {
        return nil, false
    }

    bx, by := float64(b[0] - a[0]), float64(b[1] - a[1])
    cx, cy := float64(c[0] - a[0]), float64(c[1] - a[1])
    x1, y1 := bx * inverse.xx + by * inverse.yx, bx * inverse.xy + by * inverse.yy
    x2, y2 := cx * inverse.xx + cy * inverse.yx, cx * inverse.xy + cy * inverse.yy
    det := 2 * (x1 * y2 - y1 * x2)

    if det == 0 {
        return []pair{a, b, c}, true
    }

    d1, d2 := x1 * x1 + y1 * y1, x2 * x2 + y2 * y2
    x, y := (y2 * d1 - y1 * d2) / det, (x1 * d2 - x2 * d1) / det
    axes.dx = float64(a[0]) + x * axes.xx + y * axes.yx
    axes.dy = float64(a[1]) + x * axes.xy + y * axes.yy
    start := math.Atan2(-y, -x)
    sweep := math.Atan2(y2 - y, x2 - x) - start

    if det > 0 && sweep < 0 {
        sweep += 2 * math.Pi
    } else if det < 0 && sweep > 0 {
        sweep -= 2 * math.Pi
    }

    return ellipsePoints(axes, math.Hypot(x, y), start, sweep)
}

// drawFill and related GPI modes select the interior, outline or both.
const (
    drawFill        = 1 // DRO_FILL
    drawOutline     = 2 // DRO_OUTLINE
    drawOutlineFill = 3 // DRO_OUTLINEFILL
)

// radiansPerDegree converts an OS/2 angle in degrees to Go trigonometric units.
const radiansPerDegree = math.Pi / 180

// gpiSetArcParams stores the four ellipse axes, substituting a unit circle for the
// default vector.
func (m *Machine) gpiSetArcParams(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    first, last := m.gpiPoint(p[1]), m.gpiPoint(p[1] + pointBytes)
    params := [4]int{first[0], first[1], last[0], last[1]}

    if params == ([4]int{}) {
        params = [4]int{1, 1}
    }

    m.space(p[0]).arc = params

    return pmTrue
}

// gpiSetDefArcParams uses the same private ellipse axes for default arc requests.
func (m *Machine) gpiSetDefArcParams(p params) int {
    return m.gpiSetArcParams(p)
}

// gpiPointArc draws through the supplied middle and end points and advances the pen.
func (m *Machine) gpiPointArc(p params) int {
    h := p[0]
    s := m.space(h)
    current := m.positions[h]

    if p[1] == nullPointer {
        return pmFalse
    }

    middle, end := m.gpiPoint(p[1]), m.gpiPoint(p[1] + pointBytes)
    points, ok := threePointArc(s.arcAxes(), current, middle, end)

    return m.finishArc(h, points, ok, drawOutline, false)
}

// gpiPartialArc joins the current position to an elliptic arc and advances the pen.
func (m *Machine) gpiPartialArc(p params) int {
    h := p[0]
    s := m.space(h)
    current := m.positions[h]

    if p[1] == nullPointer {
        return pmFalse
    }

    axes := s.arcAxes()
    center := m.gpiPoint(p[1])
    axes.dx, axes.dy = float64(center[0]), float64(center[1])
    start, sweep := fixedValue(p[3]) * radiansPerDegree, fixedValue(p[4]) * radiansPerDegree
    points, ok := ellipsePoints(axes, fixedValue(p[2]), start, sweep)

    if ok && current != points[0] {
        points = append([]pair{current}, points...)
    }

    return m.finishArc(h, points, ok, drawOutline, false)
}

// retainDisk keeps the inclusive bounds of a solid circular GPI order for
// host-resolution drawing. Transforms, clipping, paths and bitmap targets
// still require the general contour pipeline.
func (m *Machine) retainDisk(h, mode int, radius float64) bool {
    const (
        defaultLine = 0 // LINETYPE_DEFAULT
        solidLine   = 7 // LINETYPE_SOLID
        hairline    = 1 // One logical pel around the filled area.
    )

    window := m.drawingWindow(h)

    if mode != drawOutlineFill || !m.liveWindow(window) || m.workerFrame && window == m.clientHWND ||
        !m.plainDevice(h) || m.values[pair{h, psBitmap}] != nullHandle ||
        m.values[pair{h, psLineWidthGeom}] > hairline {
        return false
    }

    s := m.space(h)
    pattern := m.values[pair{h, psLineType}]
    ink := m.primitiveInk(h, areaPrimitive)

    if pattern != defaultLine && pattern != solidLine ||
        s.attrs[areaPrimitive - 1].fields[areaSetField][0] != nullHandle ||
        ink != m.primitiveInk(h, linePrimitive) ||
        s.arc[0] != s.arc[1] || s.arc[2] != 0 || s.arc[3] != 0 || radius <= 0 {
        return false
    }

    extent := math.Abs(float64(s.arc[0])) * radius
    r := int(extent)
    center, size := m.positions[h], m.sizes[window]
    x, y := center[0] - r, center[1] - r
    diameter := r * 2 + hairline

    if extent > arcRadiusLimit || extent != float64(r) || r < hairline ||
        size[0] > maxSurfaceAxis || size[1] > maxSurfaceAxis ||
        x < 0 || y < 0 || x + diameter > size[0] || y + diameter > size[1] ||
        len(m.marks[window]) >= maxWindowMarks || m.markCount >= maxSessionMarks {
        return false
    }

    if parts := m.paintDamage(h); parts != nil {
        bounds := image.Rect(x, y, x + diameter, y + diameter)
        outside, ok := subtractRegion([]image.Rectangle{bounds}, parts)

        if !ok || len(outside) != 0 {
            return false
        }
    }

    m.marks[window] = append(m.marks[window], Mark{
        X:    x,
        Y:    size[1] - y - diameter,
        W:    diameter,
        H:    diameter,
        RGB:  m.resolveColor(h, ink),
        Disk: true,
    })

    m.markCount++
    m.paintSerial++

    return true
}

// gpiFullArc draws a complete ellipse centered on the current position
// without moving it. Solid circles remain vector primitives on both hosts.
func (m *Machine) gpiFullArc(p params) int {
    h := p[0]
    s := m.space(h)
    current := m.positions[h]

    axes := s.arcAxes()
    axes.dx, axes.dy = float64(current[0]), float64(current[1])

    const fullCircle = 2 * math.Pi // Complete sweep in radians.

    radius := fixedValue(p[2])

    if m.retainDisk(h, p[1], radius) {
        return pmTrue
    }

    points, ok := ellipsePoints(axes, radius, 0, fullCircle)

    return m.finishArc(h, points, ok, p[1], true)
}

// finishArc records or draws sampled points. Only partial and three-point arcs
// advance the current world position.
func (m *Machine) finishArc(h int, points []pair, valid bool, mode int, closed bool) int {
    if !valid || mode < drawFill || mode > drawOutlineFill || len(points) == 0 {
        return pmFalse
    }

    if !closed {
        m.positions[h] = points[len(points) - 1]
    }

    if path := &m.space(h).path; path.open {
        return path.add(points, closed)
    }

    return m.outputContours(h, [][]pair{points}, mode != drawOutline, mode != drawFill, 0)
}
