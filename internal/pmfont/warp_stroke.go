package pmfont

import (
    "math"
    "slices"
)

// axisPoint locates a stroke center in the original FOCA pixel grid.
// Coordinates stay fractional until the two stroke edges are emitted.
type axisPoint struct {
    x, y float64
}

// toward returns the direction of a horizontal or vertical segment.
// A coincident endpoint has no direction.
func (a axisPoint) toward(b axisPoint) axisPoint {
    if a == b {
        return axisPoint{}
    }

    if a.x == b.x {
        return axisPoint{y: math.Copysign(1, b.y - a.y)}
    }

    return axisPoint{x: math.Copysign(1, b.x - a.x)}
}

// pairSize is the number of coordinates in a point along a stroke.
const pairSize = 2

// stroke expands an orthogonal centerline into two parallel edges with
// flat ends. Each pair in coordinates is a vertex. Bends are tangent to
// both straight segments. A zero radius makes a square join.
func (p *warpPen) stroke(radius float64, coordinates ...float64) {
    axis := make([]axisPoint, 0, len(coordinates) / pairSize)

    for len(coordinates) != 0 {
        pos := axisPoint{coordinates[0], coordinates[1]}
        coordinates = coordinates[pairSize:]

        if len(axis) == 0 || pos != axis[len(axis) - 1] {
            axis = append(axis, pos)
        }
    }

    if len(axis) < 2 {
        return
    }

    p.finish(false)
    p.strokeEdge(axis, radius)
    slices.Reverse(axis)
    p.strokeEdge(axis, radius)
    p.finish(false)
}

// strokeEdge follows one side of a pen path. The two normals at a turn
// meet at the offset corner. Its tangent points share a center with the
// opposite edge, preserving the stem and bar weights through the bend.
func (p *warpPen) strokeEdge(axis []axisPoint, radius float64) {
    for i, pos := range axis {
        var in, out axisPoint

        if i > 0 {
            in = axis[i - 1].toward(pos)
        }

        if i + 1 < len(axis) {
            out = pos.toward(axis[i + 1])
        }

        normal := axisPoint{-(in.y + out.y) * p.stem / 2, (in.x + out.x) * p.bar / 2}
        x, y := pos.x + normal.x, pos.y + normal.y
        turn := in.x * out.y - in.y * out.x

        if turn == 0 || radius <= 0 {
            p.line(x, y)

            continue
        }

        before := math.Abs(pos.x - axis[i - 1].x) + math.Abs(pos.y - axis[i - 1].y)
        after := math.Abs(axis[i + 1].x - pos.x) + math.Abs(axis[i + 1].y - pos.y)

        //two neighboring bends can each use half of their shared segment
        if i > 1 {
            before /= 2
        }

        if i + 2 < len(axis) {
            after /= 2
        }

        reach := min(radius, before, after)
        rx, ry := max(0, reach - turn * p.stem / 2), max(0, reach - turn * p.bar / 2)

        p.quarterTurn(x, y, in.x * rx, in.y * ry, out.x * rx, out.y * ry)
    }
}

// quarterTurn follows a quarter ellipse with tangent quadratic arcs on
// either side of its diagonal. This keeps the centerline radius constant
// through the corner, including the much smaller inner counter.
func (p *warpPen) quarterTurn(x, y, dx, dy, ex, ey float64) {
    const (
        diagonal = 1 - 1 / math.Sqrt2 // Distance from the virtual corner to the arc midpoint.
        control  = 2 - math.Sqrt2   // Tangent intersection for each 45 degree arc.
    )

    p.line(x - dx, y - dy)
    p.bend(x - dx * control, y - dy * control, x + (ex - dx) * diagonal, y + (ey - dy) * diagonal)
    p.bend(x + ex * control, y + ey * control, x + ex, y + ey)
}

// terminalArc joins two angles in radians on an ellipse centered at x, y.
// The angles start on the vertical axis toward the signed radius ry.
// Each quadratic control point is the intersection of the endpoint tangents.
func (p *warpPen) terminalArc(x, y, rx, ry, start, end float64) {
    const sections = 2 // Match quarterTurn with at most 45 degrees per quadratic.

    step := (end - start) / sections
    scale := math.Cos(step / 2)

    p.line(x + rx * math.Sin(start), y + ry * math.Cos(start))

    for i := range sections {
        tip := start + float64(i + 1) * step
        mid := tip - step / 2

        p.bend(
            x + rx * math.Sin(mid) / scale,
            y + ry * math.Cos(mid) / scale,
            x + rx * math.Sin(tip),
            y + ry * math.Cos(tip),
        )
    }
}

// slant draws a straight oblique with horizontal terminals. The centerline
// joins the given points and the weight is measured perpendicular to it.
func (p *warpPen) slant(x, y, end, bottom, weight float64) {
    if bottom == y {
        p.block(min(x, end), y - weight / 2, max(x, end), y + weight / 2)

        return
    }

    half := weight * math.Hypot(end - x, bottom - y) / math.Abs(bottom - y) / 2

    p.polygon(x - half, y, x + half, y, end + half, bottom, end - half, bottom)
}

// slopeWidth solves for the horizontal extent of a full-height diagonal
// that fits its ink box at both ends. Iteration accounts for the change
// in inclination as the terminals move inward.
func (p *warpPen) slopeWidth(width, height float64) float64 {
    const (
        passes       = 4    // Subpixel convergence for the screen strike aspect ratios.
        compensation = 0.95 // Optical correction where diagonal stems meet.
    )

    nib := compensation * p.stem
    extent := nib

    if height <= 0 {
        return min(width, extent)
    }

    for range passes {
        extent = min(width, nib * math.Hypot(width - extent, height) / height)
    }

    return extent
}
