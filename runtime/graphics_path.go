package pm

import (
    "image"
    "math"
    "slices"
)

// graphicsPath collects separate contours between GpiBeginPath and GpiEndPath.
// Vertices use world coordinates until stroke, fill or region conversion.
type graphicsPath struct {
    id       int
    open     bool
    moved    bool
    count    int
    contours [][]pair
}

// add appends a polyline to a path, starting a new figure after a move.
// Reject the entire append if it would exceed the path vertex budget.
func (path *graphicsPath) add(points []pair, separate bool) int {
    if !path.open || len(points) == 0 || path.count + len(points) > 16384 {
        return 0
    }

    n := len(path.contours)

    if separate || n == 0 || path.moved {
        path.contours = append(path.contours, slices.Clone(points))
    } else {
        path.contours[n - 1] = append(path.contours[n - 1], points[1:]...)
    }

    path.moved = separate
    path.count += len(points)

    return 1
}

// pathCrossing records an oriented intersection with a pixel-center scan line.
type pathCrossing struct {
    x         int
    direction int
}

// compareCrossing orders scan intersections from left to right.
func compareCrossing(a, b pathCrossing) int {
    return a.x - b.x
}

// contourRegion rasterizes alternate or winding path interiors into PM bands.
// Shared vertices count once by including the lower edge and excluding the upper.
func contourRegion(contours [][]pair, winding bool) ([]image.Rectangle, bool) {
    bottom, top, count := math.MaxInt32, math.MinInt32, 0

    for _, contour := range contours {
        count += len(contour)

        for _, pt := range contour {
            bottom = min(bottom, pt[1])
            top = max(top, pt[1])
        }
    }

    if top - bottom > 16384 || (top - bottom) * count > 32 << 20 {
        return nil, false
    }

    var parts []image.Rectangle
    var crossings []pathCrossing

    for y := bottom; y < top; y++ {
        crossings = crossings[:0]

        for _, contour := range contours {
            if len(contour) < 3 {
                continue
            }

            a := contour[len(contour) - 1]

            for _, b := range contour {
                if (a[1] > y) != (b[1] > y) {
                    direction := 1

                    if a[1] > b[1] {
                        direction = -1
                    }

                    t := (float64(y - a[1]) + 0.5) / float64(b[1] - a[1])
                    x := int(math.Ceil(float64(a[0]) + t * float64(b[0] - a[0]) - 0.5))

                    crossings = append(crossings, pathCrossing{x, direction})
                }

                a = b
            }
        }

        slices.SortFunc(crossings, compareCrossing)

        level, start := 0, 0

        for _, c := range crossings {
            if level == 0 {
                start = c.x
            }

            if winding {
                level += c.direction
            } else {
                level ^= 1
            }

            if level == 0 && c.x > start {
                if n := len(parts); n > 0 && parts[n - 1].Min.X == start &&
                    parts[n - 1].Max.X == c.x && parts[n - 1].Max.Y == y {
                    parts[n - 1].Max.Y++

                    continue
                }

                if len(parts) >= maxRegionParts {
                    return nil, false
                }

                parts = append(parts, image.Rect(start, y, c.x, y + 1))
            }
        }
    }

    return parts, true
}

// deviceContours transforms a copy so a conversion never mutates a saved path.
func (s *graphicsSpace) deviceContours(contours [][]pair) ([][]pair, bool) {
    transform := s.model.then(s.deviceTransform())
    mapped := make([][]pair, len(contours))

    for i, points := range contours {
        mapped[i] = make([]pair, len(points))

        for j, point := range points {
            xy, ok := transform.apply(point)

            if !ok {
                return nil, false
            }

            mapped[i][j] = xy
        }
    }

    return mapped, true
}

// outputContours fills or outlines world-coordinate figures on a PS. Bounds
// are collected even when DCTL_DISPLAY is off. The current position is unchanged.
func (m *Machine) outputContours(h int, contours [][]pair, fill, stroke bool, options int) int {
    s := m.space(h)
    mapped, ok := s.deviceContours(contours)

    if !ok {
        return 0
    }

    if s.controls[boundaryControl] != drawControlOff {
        for _, contour := range contours {
            for _, vertex := range contour {
                m.outputPoint(h, vertex)
            }
        }
    }

    if s.controls[displayControl] == drawControlOff {
        return 1
    }

    if fill {
        parts, valid := contourRegion(mapped, options & 2 != 0)

        if !valid {
            return 0
        }

        for _, part := range parts {
            m.paintArea(h, part)
        }
    }

    if stroke {
        width := min(128, max(1, m.values[pair{h, psLineWidthGeom}]))
        budget := 1 << 22

        for _, points := range mapped {
            for i := 1; i < len(points); i++ {
                a, b := points[i - 1], points[i]
                dx, dy := b[0] - a[0], b[1] - a[1]
                budget -= max(dx, -dx, dy, -dy, 1) * width

                if budget < 0 {
                    return 0
                }

                m.strokeSegment(h, a, b, width)
            }
        }
    }

    return 1
}

// pathAPI handles the single OS/2 path identifier. A path bracket records
// vertices without drawing them. Converting a path creates an independent region.
func (m *Machine) pathAPI(api string, p params) int {
    h := p[0]
    s := m.space(h)
    path := &s.path

    switch api {
        case "GpiBeginPath":
            if p[1] != 1 || path.open {
                return 0
            }

            *path = graphicsPath{id: 1, open: true}

            return 1

        case "GpiEndPath":
            if !path.open {
                return 0
            }

            path.open = false

            return 1
    }

    if path.open || path.id != 1 || p[1] != 1 || p[2] &^ 10 != 0 {
        return 0
    }

    switch api {
        case "GpiStrokePath":
            if p[2] != 0 {
                return 0
            }

            return m.outputContours(h, path.contours, false, true, 0)

        case "GpiFillPath":
            return m.outputContours(h, path.contours, true, false, p[2])

        case "GpiPathToRegion":
            if len(m.regions) >= 1024 {
                return 0
            }

            mapped, ok := s.deviceContours(path.contours)

            if !ok {
                return 0
            }

            parts, valid := contourRegion(mapped, p[2] & 2 != 0)

            if !valid {
                return 0
            }

            id := m.next()

            m.replaceRegion(id, parts)

            return id
    }

    return 0
}

// pathIdentifier is the single supported OS/2 path ID. FPATH_WINDING
// selects the winding fill rule and FPATH_EXCL excludes boundary points.
const (
    pathIdentifier = 1
    pathWinding    = 0x02
    pathExclude    = 0x08
    pathOptions    = pathWinding | pathExclude
)

// ready reports whether an operation can consume the recorded path.
func (path *graphicsPath) ready(id, options int) bool {
    return !path.open && path.id == pathIdentifier && id == pathIdentifier && options &^ pathOptions == 0
}

// gpiBeginPath begins recording vertices without drawing them.
func (m *Machine) gpiBeginPath(p params) int {
    path := &m.space(p[0]).path

    if p[1] != pathIdentifier || path.open {
        return pmFalse
    }

    *path = graphicsPath{id: pathIdentifier, open: true}

    return pmTrue
}

// gpiEndPath closes a path bracket and retains its recorded vertices.
func (m *Machine) gpiEndPath(p params) int {
    path := &m.space(p[0]).path

    if !path.open {
        return pmFalse
    }

    path.open = false

    return pmTrue
}

// gpiStrokePath outlines the recorded contours without filling their interiors.
func (m *Machine) gpiStrokePath(p params) int {
    path := &m.space(p[0]).path

    if !path.ready(p[1], p[2]) {
        return pmFalse
    }

    if p[2] != 0 {
        return pmFalse
    }

    return m.outputContours(p[0], path.contours, false, true, 0)
}

// gpiFillPath fills the recorded contours using the requested rule.
func (m *Machine) gpiFillPath(p params) int {
    path := &m.space(p[0]).path

    if !path.ready(p[1], p[2]) {
        return pmFalse
    }

    return m.outputContours(p[0], path.contours, true, false, p[2])
}

// gpiPathToRegion transforms a completed path into an independent device region.
func (m *Machine) gpiPathToRegion(p params) int {
    s := m.space(p[0])
    path := &s.path

    if !path.ready(p[1], p[2]) {
        return nullHandle
    }

    if len(m.regions) >= maxRegions {
        return nullHandle
    }

    mapped, ok := s.deviceContours(path.contours)

    if !ok {
        return nullHandle
    }

    parts, valid := contourRegion(mapped, p[2] & pathWinding != 0)

    if !valid {
        return nullHandle
    }

    id := m.next()

    m.replaceRegion(id, parts)

    return id
}
