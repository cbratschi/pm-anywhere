package pmfont

import (
    "image"
    "math"
    "math/bits"
    "slices"

    "golang.org/x/text/encoding/charmap"
    "golang.org/x/text/unicode/norm"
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
    upperTip              float64 // Depth in rows of the last upper pixel at the right edge.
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

// fittedContours uses the original footprint of the letter and the
// corresponding weight's reference strokes. Return false for symbols
// whose topology is best preserved by tracing each connected component.
func (s *strike) fittedContours(code byte) ([][]outlinePoint, bool) {
    letter := charmap.CodePage850.DecodeByte(code)
    components := []rune(norm.NFD.String(string(letter)))

    const withAccent = 2 // One base character and one combining mark.

    if len(components) == withAccent {
        return s.accentedContours(code, components[0], components[1])
    }

    return s.fitLetter(code, letter)
}

// accentedContours separates the accent using the original body rows.
// Even when the base character has a different advance, the accented
// glyph retains its own left bearing, baseline and ink width.
func (s *strike) accentedContours(code byte, base, accent rune) ([][]outlinePoint, bool) {
    if base == 'i' {
        base = 'l'
    }

    index, ok := charmap.CodePage850.EncodeRune(base)

    if !ok {
        return nil, false
    }

    bounds := s.inkBounds(index)

    if base == 'l' {
        bounds.Min.Y = s.inkBounds('o').Min.Y
    }

    body, mark := *s, *s

    for y := range s.Rows[code] {
        if y >= bounds.Min.Y && y < bounds.Max.Y {
            mark.Rows[code][y] = 0
        } else {
            body.Rows[code][y] = 0
        }
    }

    paths, ok := body.fitLetter(code, base)

    if !ok {
        return nil, false
    }

    var extra [][]outlinePoint

    switch accent {
        case '\u0301':
            extra, _ = mark.fitLetter(code, '/')

        case '\u0300':
            extra, _ = mark.fitLetter(code, '\\')

        default:
            extra = mark.tracedContours(code)
    }

    return append(paths, extra...), true
}

// fitLetter measures a letter in its own cell. Stem and bar samples
// always come from the same strike, including the selected bold weight.
func (s *strike) fitLetter(code byte, r rune) ([][]outlinePoint, bool) {
    bounds := s.inkBounds(code)

    if bounds.Empty() {
        return nil, true
    }

    stem := s.inkBounds('I')
    bar := s.inkBounds('-')
    body := s.inkBounds('o')
    caps := s.inkBounds('H')

    if stem.Empty() || bar.Empty() || body.Empty() || caps.Empty() {
        return nil, false
    }

    //one weight and two corner radii govern the entire family at this size
    const (
        balanceShare = 0.24 // Share of stem weight transferred to a thinner crossbar.
    )

    vertical := float64(stem.Dx())
    horizontal := 0.0

    for _, row := range s.Rows['H'] {
        if bits.OnesCount16(row) == caps.Dx() {
            horizontal++
        }
    }

    if horizontal == 0 {
        horizontal = float64(bar.Dy())
    }

    balance := (vertical - horizontal) * balanceShare
    stemWidth := vertical - balance
    barHeight := horizontal + balance
    capRadius := s.cornerRadius('O', stemWidth, barHeight)
    bodyRadius := s.cornerRadius('o', stemWidth, barHeight)

    p := warpPen{
        left:       float64(bounds.Min.X),
        baseline:   float64(int(s.Fields[warpAscent]) - bounds.Min.Y),
        width:      float64(bounds.Dx()),
        height:     float64(bounds.Dy()),
        xTop:       float64(body.Min.Y - bounds.Min.Y),
        stem:       stemWidth,
        bar:        barHeight,
        capRadius:  capRadius,
        bodyRadius: bodyRadius,
        foot:       float64(bits.OnesCount16(s.Rows[code][bounds.Max.Y - 1])),
        flatTop:    s.Rows[code][bounds.Min.Y] & (firstDot >> (bounds.Max.X - 1)) != 0,
        flatBase:   s.Rows[code][bounds.Max.Y - 1] & (firstDot >> (bounds.Max.X - 1)) != 0,
    }

    p.middle = p.height / 2

    if r == 'S' || r == 's' {
        p.flatBase = s.Rows[code][bounds.Max.Y - 1] & (firstDot >> bounds.Min.X) != 0
    }

    for y := bounds.Min.Y; y < bounds.Max.Y && s.Rows[code][y] != 0; y++ {
        p.dot++
    }

    for y := bounds.Min.Y; y < bounds.Min.Y + bounds.Dy() / 2; y++ {
        right := strikeSide - bits.TrailingZeros16(s.Rows[code][y])
        p.upperWidth = max(p.upperWidth, float64(right - bounds.Min.X))

        if right == bounds.Max.X {
            p.upperTip = float64(y - bounds.Min.Y + 1)
        }
    }

    if !p.capital(r) && !p.lowercase(r) && !p.numeral(r) && !p.punctuation(r) {
        return nil, false
    }

    p.finish(false)

    //an unusual cell can be too narrow for a fitted stroke. Keep its
    //observed ink instead of clipping an outline or moving its neighbors
    minInk := image.Pt(bounds.Min.X, int(s.Fields[warpAscent]) - bounds.Max.Y).Mul(warpUnits)
    maxInk := image.Pt(bounds.Max.X, int(s.Fields[warpAscent]) - bounds.Min.Y).Mul(warpUnits)

    for _, path := range p.paths {
        for _, point := range path {
            if point.X < minInk.X || point.X > maxInk.X ||
                point.Y < minInk.Y || point.Y > maxInk.Y {
                return nil, false
            }
        }
    }

    return p.paths, true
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
