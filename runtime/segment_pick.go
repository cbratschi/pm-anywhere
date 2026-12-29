package pm

import (
    "image"
    "math"
)

// PICKSEL_VISIBLE considers only visible, detectable segments. PICKSEL_ALL
// also picks hidden geometry. One flat hit contains a pair of guest LONGs.
const (
    pickVisible   = 0
    pickAll       = 1
    pickPairWords = 2
    maxPickPairs  = maxFile / (pickPairWords * dwordBytes)
)

// gpiCorrelateChain finds tagged primitives in the page-space aperture.
// Count every hit, but write only the requested number of segment/tag paths.
// A flat primitive has one level, followed by zeros up to the requested depth.
func (m *Machine) gpiCorrelateChain(p params) int {
    selection, maxHits, depth, out := p[1], p[3], p[4], p[5]

    if selection != pickVisible && selection != pickAll || maxHits < 0 ||
        depth <= 0 || depth > maxPickPairs || maxHits > maxPickPairs / depth ||
        maxHits > 0 && out == nullPointer {
        return gpiAltError
    }

    space := m.space(p[0])
    point := space.pick

    if p[2] != nullPointer {
        point = m.gpiPoint(p[2])
    }

    size := space.pickSize()
    width, height := max(1, size[0]), max(1, size[1])
    left, bottom := point[0] - width / 2, point[1] - height / 2
    aperture := image.Rect(left, bottom, left + width, bottom + height)
    hits := 0

    var record []byte

    for _, segment := range space.segments.picture {
        if segment.id == unnamedSegment || !segment.enabled(segmentChained) ||
            selection == pickVisible && (!segment.enabled(segmentDetectable) || !segment.enabled(segmentVisible)) {
            continue
        }

        for _, order := range segment.orders {
            if order.tag == untagged || !order.picked(space.defaultView, aperture) {
                continue
            }

            if hits < maxHits {
                if record == nil {
                    record = make([]byte, depth * pickPairWords * dwordBytes)
                }

                le.PutUint32(record, uint32(segment.id))
                le.PutUint32(record[dwordBytes:], uint32(order.tag))
                m.write(out + hits * len(record), record)
            }

            hits++
        }
    }

    return hits
}

// picked evaluates stored geometry before device clipping or host scaling.
// Text uses the measured cell strip. An outline excludes the box interior.
func (o graphicOrder) picked(view affine, pick image.Rectangle) bool {
    transform := o.style.model.then(view)

    if o.kind == orderContour {
        return o.pickContour(transform, pick)
    }

    a, ok := transform.apply(o.start)

    if !ok {
        return false
    }

    if o.kind == orderText {
        run := *o.text
        run.X += a[0]
        run.Y += a[1]
        x := run.Left()

        return pick.Overlaps(image.Rect(x, run.Y, x + run.Width(), run.Y + run.Font.Metrics().Height()))
    }

    b, ok := transform.apply(o.end)

    if !ok {
        return false
    }

    if o.kind == orderLine {
        return lineHits(a, b, pick)
    }

    c, firstOK := transform.apply(pair{o.start[0], o.end[1]})
    d, lastOK := transform.apply(pair{o.end[0], o.start[1]})

    if !firstOK || !lastOK {
        return false
    }

    if lineHits(a, c, pick) || lineHits(c, b, pick) || lineHits(b, d, pick) || lineHits(d, a, pick) {
        return true
    }

    if o.box == drawOutline {
        return false
    }

    //with no crossing edge, a hit requires the aperture to be inside the box
    inverse, valid := transform.inverse()

    if !valid {
        return false
    }

    inside, valid := inverse.apply(pair{pick.Min.X, pick.Min.Y})

    return valid && inside[0] >= min(o.start[0], o.end[0]) && inside[0] <= max(o.start[0], o.end[0]) &&
        inside[1] >= min(o.start[1], o.end[1]) && inside[1] <= max(o.start[1], o.end[1])
}

// pickContour tests the edges of a closed contour and uses the alternate
// fill rule when the aperture lies wholly inside a filled area.
func (o graphicOrder) pickContour(transform affine, pick image.Rectangle) bool {
    last, ok := transform.apply(o.contour[len(o.contour) - 1])
    inside := false

    if !ok {
        return false
    }

    for _, vertex := range o.contour {
        point, valid := transform.apply(vertex)

        if !valid {
            return false
        }

        if lineHits(last, point, pick) {
            return true
        }

        if (point[1] > pick.Min.Y) != (last[1] > pick.Min.Y) {
            t := (float64(pick.Min.Y) - float64(last[1])) / (float64(point[1]) - float64(last[1]))
            x := float64(last[0]) + t * (float64(point[0]) - float64(last[0]))

            if x > float64(pick.Min.X) {
                inside = !inside
            }
        }

        last = point
    }

    return inside && o.box != drawOutline
}

// lineHits intersects the segment's parameter interval with the aperture
// along each axis. Convert before subtraction to cover the full LONG range.
func lineHits(a, b pair, pick image.Rectangle) bool {
    enter, leave := 0.0, 1.0
    low := pair{pick.Min.X, pick.Min.Y}
    high := pair{pick.Max.X - 1, pick.Max.Y - 1}

    for axis, from := range a {
        if from == b[axis] {
            if from < low[axis] || from > high[axis] {
                return false
            }

            continue
        }

        direction := float64(b[axis]) - float64(from)
        t1 := (float64(low[axis]) - float64(from)) / direction
        t2 := (float64(high[axis]) - float64(from)) / direction
        enter = math.Max(enter, math.Min(t1, t2))
        leave = math.Min(leave, math.Max(t1, t2))
    }

    return enter <= leave
}
