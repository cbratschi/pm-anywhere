package pmfont

import (
    "image"
    "math"
    "math/bits"
    "slices"
)

// warpPen fits the stems, counters and curves of one screen character
// to its measured FOCA ink bounds. Work in original pixel coordinates,
// with the first ink row at the top. Only the final points are quantized.
type warpPen struct {
    left, baseline        float64
    width, height         float64
    stem, bar             float64 // Upright and horizontal weights in source pixels.
    xTop                  float64 // Top of the lowercase body, relative to the ink bounds.
    middle                float64 // Center of the main crossbar.
    capRadius, bodyRadius float64 // Shared centerline radii for capitals and lowercase.
    foot                  float64 // Width of the final scanline, for optional terminals.
    dot                   float64 // Height of the leading dot on i and j.
    upperWidth            float64 // Width of the first half, before a leg or tail.
    flatTop, flatBase     bool    // Open terminals that finish on the first or final row.
    paths                 [][]outlinePoint
    active                []outlinePoint
}

// inkBounds measures an original cell including accents and descenders.
// A blank cell has no outline but still contributes its FOCA advance.
func (s *strike) inkBounds(code byte) image.Rectangle {
    var bounds image.Rectangle

    mask := uint16(math.MaxUint16) << (strikeSide - s.Advances[code])

    for y := range int(s.Fields[warpHeight]) {
        row := s.Rows[code][y] & mask

        if row != 0 {
            left := bits.LeadingZeros16(row)
            right := strikeSide - bits.TrailingZeros16(row)
            bounds = bounds.Union(image.Rect(left, y, right, y + 1))
        }
    }

    return bounds
}

// cornerRadius matches the whitespace outside all four corners of O
// or o to the area outside a quarter circle. The resulting centerline
// radius is shared across letters of the same height and weight.
func (s *strike) cornerRadius(code byte, stem, bar float64) float64 {
    const corners = 4 // A circle inscribed in a square leaves four equal corners.

    box := s.inkBounds(code)
    space := 0

    for y := box.Min.Y; y < box.Max.Y; y++ {
        row := s.Rows[code][y]

        if row == 0 {
            continue
        }

        space += max(0, bits.LeadingZeros16(row) - box.Min.X)
        space += max(0, bits.TrailingZeros16(row) - (strikeSide - box.Max.X))
    }

    outer := math.Sqrt(float64(space) / (corners - math.Pi))
    penRadius := (stem + bar) / 2 / 2 // Half of the mean stroke width.

    return max(penRadius, outer - penRadius)
}

// point converts a stroke landmark to the TrueType baseline and records
// whether it is on the outline or controls a quadratic curve.
func (p *warpPen) point(x, y float64, control bool) {
    pos := image.Pt(
        int(math.Round((p.left + x) * warpUnits)),
        int(math.Round((p.baseline - y) * warpUnits)),
    )

    p.active = append(p.active, outlinePoint{Point: pos, control: control})
}

// finish normalizes contour winding, including strokes that overlap.
// A counter covers no ink and runs in the opposite direction.
func (p *warpPen) finish(counter bool) {
    if len(p.active) == 0 {
        return
    }

    area := 0
    last := p.active[len(p.active) - 1]

    for _, pt := range p.active {
        area += last.X * pt.Y - last.Y * pt.X
        last = pt
    }

    if (area > 0) != counter {
        slices.Reverse(p.active)
    }

    p.paths = append(p.paths, p.active)
    p.active = nil
}

// start starts a separate solid stroke, closing the preceding outline.
func (p *warpPen) start(x, y float64) {
    p.finish(false)
    p.point(x, y, false)
}

// line connects the current stroke to the next on-curve point.
func (p *warpPen) line(x, y float64) {
    p.point(x, y, false)
}

// bend follows a quadratic arc through a tangent intersection.
func (p *warpPen) bend(cx, cy, x, y float64) {
    p.point(cx, cy, true)
    p.line(x, y)
}

// polygon connects consecutive coordinate pairs with straight edges.
func (p *warpPen) polygon(coords ...float64) {
    p.finish(false)

    for len(coords) > 0 {
        p.line(coords[0], coords[1])

        coords = coords[pairSize:]
    }
}

// block draws a rectangular stem, crossbar or terminal.
func (p *warpPen) block(x, y, right, bottom float64) {
    p.polygon(x, y, right, y, right, bottom, x, bottom)
}

// bowl encloses an open counter with a single continuous stroke.
// The vertical and horizontal centerlines coincide with the straight
// strokes used by letters such as H and n.
func (p *warpPen) bowl(x, y, right, bottom float64) {
    radius := p.bodyRadius

    if bottom - y > p.height - p.xTop {
        radius = p.capRadius
    }

    p.loop(x, y, right, bottom, radius)
}

// loop draws the four straight sides of a counter with concentric corners.
func (p *warpPen) loop(x, y, right, bottom, radius float64) {
    left, top := x + p.stem / 2, y + p.bar / 2
    end, base := right - p.stem / 2, bottom - p.bar / 2
    mid := (top + base) / 2

    p.stroke(radius, left, mid, left, top, end, top, end, base, left, base, left, mid)
}
