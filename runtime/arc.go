package pm

import "math"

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

// arcAPI stores ellipse parameters and emits full, partial and three-point
// arcs. Only partial and point arcs advance the current world position.
func (m *Machine) arcAPI(api string, p params) int {
    h := p[0]
    s := m.space(h)
    current := m.positions[h]
    mode := 2

    var points []pair
    var ok bool

    switch api {
        case "GpiSetArcParams", "GpiSetDefArcParams":
            if p[1] == 0 {
                return 0
            }

            first, last := m.gpiPoint(p[1]), m.gpiPoint(p[1] + 8)
            params := [4]int{first[0], first[1], last[0], last[1]}

            if params == ([4]int{}) {
                params = [4]int{1, 1}
            }

            s.arc = params

            return 1

        case "GpiPointArc":
            if p[1] == 0 {
                return 0
            }

            middle, end := m.gpiPoint(p[1]), m.gpiPoint(p[1] + 8)
            points, ok = threePointArc(s.arcAxes(), current, middle, end)

        case "GpiPartialArc":
            if p[1] == 0 {
                return 0
            }

            axes := s.arcAxes()
            center := m.gpiPoint(p[1])
            axes.dx, axes.dy = float64(center[0]), float64(center[1])
            start, sweep := fixedValue(p[3]) * math.Pi / 180, fixedValue(p[4]) * math.Pi / 180
            points, ok = ellipsePoints(axes, fixedValue(p[2]), start, sweep)

            if ok && current != points[0] {
                points = append([]pair{current}, points...)
            }

        case "GpiFullArc":
            axes := s.arcAxes()
            axes.dx, axes.dy = float64(current[0]), float64(current[1])
            points, ok = ellipsePoints(axes, fixedValue(p[2]), 0, 2 * math.Pi)
            mode = p[1]
    }

    if !ok || mode < 1 || mode > 3 || len(points) == 0 {
        return 0
    }

    if api != "GpiFullArc" {
        m.positions[h] = points[len(points) - 1]
    }

    if s.path.open {
        return s.path.add(points, api == "GpiFullArc")
    }

    return m.outputContours(h, [][]pair{points}, mode != 2, mode != 1, 0)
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

// gpiFullArc draws a complete ellipse centered on the current position without moving
// it.
func (m *Machine) gpiFullArc(p params) int {
    h := p[0]
    s := m.space(h)
    current := m.positions[h]

    axes := s.arcAxes()
    axes.dx, axes.dy = float64(current[0]), float64(current[1])

    const fullCircle = 2 * math.Pi // Complete sweep in radians.

    points, ok := ellipsePoints(axes, fixedValue(p[2]), 0, fullCircle)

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
