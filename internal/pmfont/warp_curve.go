package pmfont

import (
    "math"
    "slices"
)

// sweep draws a smooth stroke with a flat cap at each end. The first
// coordinate pair is the start. Each following pair of points supplies
// a quadratic control and its endpoint. Consecutive curves share a
// tangent, including straight sections with a collinear control.
func (p *warpPen) sweep(coordinates ...float64) {
    axis := make([]axisPoint, 0, len(coordinates) / pairSize)

    for len(coordinates) != 0 {
        axis = append(axis, axisPoint{coordinates[0], coordinates[1]})
        coordinates = coordinates[pairSize:]
    }

    p.finish(false)
    p.sweepEdge(axis)
    slices.Reverse(axis)
    p.sweepEdge(axis)
    p.finish(false)
}

// sweepEdge approximates the parallel curve by short quadratic arcs.
// Fit each arc through both ends and the exact midpoint of the offset.
func (p *warpPen) sweepEdge(axis []axisPoint) {
    const (
        sections = 4 // Split a quarter turn into four arcs before quantization.
        step     = 1.0 / sections
        segment  = 2 // One quadratic control point and its endpoint.
    )

    for len(axis) > segment {
        curve := [3]axisPoint(axis)
        start := p.offset(curve, 0)

        p.line(start.x, start.y)

        for i := range sections {
            mid := p.offset(curve, (float64(i) + 0.5) * step)
            end := p.offset(curve, float64(i + 1) * step)
            x := 2 * mid.x - (start.x + end.x) / 2
            y := 2 * mid.y - (start.y + end.y) / 2

            p.bend(x, y, end.x, end.y)

            start = end
        }

        axis = axis[segment:]
    }
}

// offset evaluates the quadratic centerline and its unit normal. The
// same pen as the upright strokes sets the horizontal and vertical radii.
func (p *warpPen) offset(curve [3]axisPoint, t float64) axisPoint {
    start, control, end := curve[0], curve[1], curve[2]
    u := 1 - t
    dx := u * (control.x - start.x) + t * (end.x - control.x)
    dy := u * (control.y - start.y) + t * (end.y - control.y)
    x := u * u * start.x + 2 * u * t * control.x + t * t * end.x
    y := u * u * start.y + 2 * u * t * control.y + t * t * end.y
    length := math.Hypot(dx, dy)

    if length == 0 {
        return axisPoint{x, y}
    }

    return axisPoint{x - dy * p.stem / (2 * length), y + dx * p.bar / (2 * length)}
}
