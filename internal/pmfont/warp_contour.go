package pmfont

import "image"

// strikeSide bounds one WarpSans cell with 16 bits per row. A grid vertex can
// sit on the far edge of a cell. Half-pixel controls are exact in these
// font units, including at the smaller of the two FOCA resolutions.
const (
    strikeSide = 16
    gridSide   = strikeSide + 1
    warpUnits  = 64 // Font units per original screen pixel.
    firstDot   = 1 << (strikeSide - 1)
)

// outlinePoint is one TrueType on-curve point or quadratic control point.
// Coordinates are in font units, relative to the pen and baseline, y up.
type outlinePoint struct {
    image.Point
    control bool
}

// edgeGrid stores outgoing directed edges in screen coordinates. Each
// boundary keeps ink on its right so that counters wind against the exterior.
type edgeGrid [gridSide][gridSide]byte

// east starts the four clockwise directions indexing the outgoing edge mask.
const (
    east = iota
    south
    west
    north
    directionCount
)

// edgeDelta advances one pixel along a directed edge of a FOCA cell.
var edgeDelta = [directionCount]image.Point{
    east:  image.Pt(1, 0),
    south: image.Pt(0, 1),
    west:  image.Pt(-1, 0),
    north: image.Pt(0, -1),
}

// outlineGrid cancels shared pixel edges. Only the boundary of each ink
// region remains. Ignore padding outside the character's declared advance.
func (s *strike) outlineGrid(code byte) edgeGrid {
    var grid edgeGrid

    width := int(s.Advances[code])
    height := int(s.Fields[warpHeight])

    ink := func(x, y int) bool {
        return x >= 0 && x < width && y >= 0 && y < height && s.Rows[code][y] & (firstDot >> x) != 0
    }

    for y := range height {
        for x := range width {
            if !ink(x, y) {
                continue
            }

            if !ink(x, y - 1) {
                grid[y][x] |= 1 << east
            }

            if !ink(x + 1, y) {
                grid[y][x + 1] |= 1 << south
            }

            if !ink(x, y + 1) {
                grid[y + 1][x + 1] |= 1 << west
            }

            if !ink(x - 1, y) {
                grid[y + 1][x] |= 1 << north
            }
        }
    }

    return grid
}

// traceContour walks a closed, consistently oriented boundary. Diagonally
// touching pixels form one stroke. At their crossing, turn left and omit
// the shared vertex on both passes to connect the two sides with diagonals.
func (grid *edgeGrid) traceContour(start image.Point, direction int, crossings *edgeGrid) []image.Point {
    var corners []image.Point

    pos := start
    first := direction

    for {
        grid[pos.Y][pos.X] &^= 1 << direction
        pos = pos.Add(edgeDelta[direction])
        next := grid[pos.Y][pos.X]

        if pos == start {
            next |= 1 << first
        }

        incoming := direction

        if crossings[pos.Y][pos.X] != 0 {
            direction = (incoming + directionCount - 1) % directionCount
        } else {
            corners = append(corners, pos)

            if next & (1 << incoming) == 0 {
                direction = (incoming + 1) % directionCount

                if next & (1 << direction) == 0 {
                    direction = (incoming + directionCount - 1) % directionCount
                }
            }
        }

        if pos == start && direction == first {
            return corners
        }
    }
}

// warpContour preserves square stem ends and straight edges. A change of
// direction along a diagonal becomes a quadratic join, limited to one
// source pixel on either side so a curve cannot close a narrow counter.
func warpContour(corners []image.Point, ascent int) []outlinePoint {
    var result []outlinePoint

    for i, corner := range corners {
        before := corners[(i + len(corners) - 1) % len(corners)]
        after := corners[(i + 1) % len(corners)]
        in, out := corner.Sub(before), after.Sub(corner)
        dot := in.X * out.X + in.Y * out.Y
        cross := in.X * out.Y - in.Y * out.X

        if cross == 0 && dot > 0 {
            continue
        }

        vertex := image.Pt(corner.X, ascent - corner.Y).Mul(warpUnits)

        if dot <= 0 {
            result = append(result, outlinePoint{Point: vertex})

            continue
        }

        result = append(result,
            outlinePoint{Point: vertex.Sub(curveStep(in))},
            outlinePoint{Point: vertex, control: true},
            outlinePoint{Point: vertex.Add(curveStep(out))},
        )
    }

    return result
}

// curveStep converts a screen-space edge to a tangent in font units. Each
// join uses at most half of its edge, leaving any long straight portion intact.
func curveStep(edge image.Point) image.Point {
    const halves = 2 // Two adjacent curves can share one straight edge.

    extent := max(halves, edge.X, -edge.X, edge.Y, -edge.Y)

    return image.Pt(edge.X, -edge.Y).Mul(warpUnits).Div(extent)
}

// glyphContours fits known stroke families and traces every other symbol.
func (s *strike) glyphContours(code byte) [][]outlinePoint {
    if contours, ok := s.fittedContours(code); ok {
        return contours
    }

    return s.tracedContours(code)
}

// tracedContours follows connected components and interior holes. Each
// call consumes only its own bounded grid.
func (s *strike) tracedContours(code byte) [][]outlinePoint {
    grid := s.outlineGrid(code)
    crossings := grid

    for y, row := range grid {
        for x, edges := range row {
            crossings[y][x] = edges & (edges - 1)
        }
    }

    var contours [][]outlinePoint

    for y := range grid {
        for x := range grid[y] {
            for direction := range directionCount {
                if grid[y][x] & (1 << direction) == 0 {
                    continue
                }

                corners := grid.traceContour(image.Pt(x, y), direction, &crossings)
                points := warpContour(smoothStairs(corners), int(s.Fields[warpAscent]))

                if len(points) != 0 {
                    contours = append(contours, points)
                }
            }
        }
    }

    return contours
}

// smoothStairs joins two edges of a one-pixel stair with a diagonal.
// An interior turn must continue in the same directions on both sides.
// Leave corners of small rectangles, isolated dots and counters intact.
func smoothStairs(points []image.Point) []image.Point {
    const (
        rectangleCorners = 4
        pixelStep        = 1 // Edges on the FOCA grid are horizontal or vertical.
    )

    var corners []image.Point

    for i, point := range points {
        in := point.Sub(points[(i + len(points) - 1) % len(points)])
        out := points[(i + 1) % len(points)].Sub(point)

        if in.X * out.Y != out.X * in.Y {
            corners = append(corners, point)
        }
    }

    count := len(corners)

    if count <= rectangleCorners {
        return corners
    }

    var result []image.Point

    for i, point := range corners {
        previous := corners[(i + count - 1) % count]
        next := corners[(i + 1) % count]
        before := previous.Sub(corners[(i + count - 2) % count])
        after := corners[(i + 2) % count].Sub(next)
        in, out := point.Sub(previous), next.Sub(point)

        if max(in.X, -in.X, in.Y, -in.Y) == pixelStep &&
            max(out.X, -out.X, out.Y, -out.Y) == pixelStep &&
            before.X * out.X + before.Y * out.Y > 0 &&
            in.X * after.X + in.Y * after.Y > 0 &&
            in.X * out.Y - in.Y * out.X < 0 {
            continue
        }

        result = append(result, point)
    }

    return result
}
