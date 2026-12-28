package pmfont

import "math"

// capital draws the upright and curved capitals with the same pen and
// cap line. B, P and R share the spine and shoulder of their upper bowl.
func (p *warpPen) capital(r rune) bool {
    w, h, s, t := p.width, p.height, p.stem, p.bar
    left, right := s / 2, w - s / 2
    top, base := t / 2, h - t / 2
    mid := p.middle

    switch r {
        case 'B', 'P', 'R':
            end := right

            if r == 'R' {
                end = max(left + s, p.upperWidth - s / 2)
            }

            p.block(0, 0, s, h)
            p.stroke(p.bodyRadius, left, top, end, top, end, mid, left, mid)

            if r == 'B' {
                p.stroke(p.bodyRadius, left, mid, right, mid, right, base, left, base)
            } else if r == 'R' {
                join := end - p.bodyRadius
                extent := p.slopeWidth(w - join + s / 2, h - mid)

                p.polygon(join - extent / 2, mid, join + extent / 2, mid, w, h, w - extent, h)
            }

        case 'D':
            p.block(0, 0, s, h)
            p.stroke(p.capRadius, left, top, right, top, right, base, left, base)

        case 'C':
            p.capitalC()

        case 'G':
            p.openBowl(r)

        case 'E', 'F':
            p.block(0, 0, s, h)
            p.block(0, 0, w, t)
            p.block(0, mid - t / 2, w - s / 2, mid + t / 2)

            if r == 'E' {
                p.block(0, h - t, w, h)
            }

        case 'H':
            p.block(0, 0, s, h)
            p.block(w - s, 0, w, h)
            p.block(0, mid - t / 2, w, mid + t / 2)

        case 'I', 'L':
            if r == 'I' {
                p.block(0, 0, w, h)
            } else {
                p.block(0, 0, s, h)
                p.block(0, h - t, w, h)
            }

        case 'J', 'U':
            start := 0.0

            if r == 'J' {
                start = h - p.capRadius - t
            }

            p.stroke(p.capRadius, left, start, left, base, right, base, right, 0)

        case 'O', 'Q':
            bottom := min(h, p.baseline)

            p.loop(0, 0, w, bottom, p.capRadius)

            if r == 'Q' {
                p.stroke(p.bodyRadius, w / 2, bottom - t / 2, w / 2, base, w, base)
            }

        case 'S':
            p.spine()

        case 'T':
            p.block(0, 0, w, t)
            p.block((w - s) / 2, 0, (w + s) / 2, h)

        default:
            return p.straightLetter(r)
    }

    return true
}

// straightLetter keeps the tips of slanted strokes on their original
// rows. Shared endpoints avoid seams at the joins of a W, M or X.
func (p *warpPen) straightLetter(r rune) bool {
    const (
        apexHeight = 0.69 // Height of the crossbar measured from the cap line.
        valley     = 0.58 // Depth of the M's central joint.
        peak       = 0.22 // Inset of the middle peak of a W.
    )

    w, h, s, t := p.width, p.height, p.stem, p.bar
    d := p.slopeWidth(w, h)
    center := w / 2

    switch r {
        case 'A':
            d = p.slopeWidth(center, h)

            p.polygon(0, h, center - d / 2, 0, center + d / 2, 0, d, h)
            p.polygon(w - d, h, center - d / 2, 0, center + d / 2, 0, w, h)

            y := h * apexHeight
            x := (1 - apexHeight) * (w - d) / 2 + d / 2

            p.block(x, y - t / 2, w - x, y + t / 2)

        case 'K', 'k':
            y := max(0, p.xTop)

            if r == 'K' {
                y = 0
            }

            joint := (h + y) / 2
            arm := p.slopeWidth(w - s, joint - y)
            crotch := s + (w - s) / 3

            p.block(0, 0, s, h)
            p.polygon(s / 2, joint, w - arm, y, w, y, s, joint + t)
            p.polygon(crotch - arm / 2, joint - t / 2, crotch + arm / 2, joint - t / 2, w, h, w - arm, h)

        case 'M':
            d = p.slopeWidth(center, valley * h)

            p.block(0, 0, s, h)
            p.block(w - s, 0, w, h)

            depth := h * valley

            p.polygon(0, 0, s, 0, center + d / 2, depth, center - d / 2, depth)
            p.polygon(w - s, 0, w, 0, center + d / 2, depth, center - d / 2, depth)

        case 'N':
            p.block(0, 0, s, h)
            p.block(w - s, 0, w, h)
            p.polygon(0, 0, s, 0, w, h, w - s, h)

        case 'V', 'v':
            d = p.slopeWidth(center, h)

            p.polygon(0, 0, d, 0, center + d / 2, h, center - d / 2, h)
            p.polygon(w - d, 0, w, 0, center + d / 2, h, center - d / 2, h)

        case 'W', 'w':
            d = p.slopeWidth(center / 2, h)
            quarter := center / 2
            y := peak * h

            p.polygon(0, 0, d, 0, quarter + d / 2, h, quarter - d / 2, h)
            p.polygon(quarter - d / 2, h, quarter + d / 2, h, center + d / 2, y, center - d / 2, y)
            p.polygon(w - quarter - d / 2, h, w - quarter + d / 2, h, center + d / 2, y, center - d / 2, y)
            p.polygon(w - d, 0, w, 0, w - quarter + d / 2, h, w - quarter - d / 2, h)

        case 'X', 'x':
            p.polygon(0, 0, d, 0, w, h, w - d, h)
            p.polygon(w - d, 0, w, 0, d, h, 0, h)

        case 'Y':
            d = p.slopeWidth(center, valley * h)
            y := valley * h

            p.polygon(0, 0, d, 0, center + s / 2, y, center - s / 2, y)
            p.polygon(w - d, 0, w, 0, center + s / 2, y, center - s / 2, y)
            p.block(center - s / 2, y - t / 2, center + s / 2, h)

        case 'Z', 'z':
            p.block(0, 0, w, t)
            p.block(0, h - t, w, h)
            p.polygon(w - d, t / 2, w, t / 2, d, h - t / 2, 0, h - t / 2)

        default:
            return false
    }

    return true
}

// capitalC keeps the curvature of O on the left and stops the two right
// arcs partway through their turns. Inset symbols have no separate bitmap
// measurement and keep the common bowl.
func (p *warpPen) capitalC() {
    const (
        noTip         = 0           // No right edge in the upper half of the cell.
        quarterCircle = math.Pi / 2 // A complete turn from a bar to an upright.
    )

    w, h, s, t := p.width, p.height, p.stem, p.bar
    radius := min(p.capRadius, (w - s) / 2, (h - t) / 2)
    rx, ry := radius + s / 2, radius + t / 2
    ix, iy := radius - s / 2, radius - t / 2

    if p.upperTip == noTip || ix <= 0 || iy <= 0 {
        p.openBowl('C')

        return
    }

    //split the angle between the last ink row and a full turn to preserve
    //a rounded shoulder even when the bold bitmap ends on the first row
    terminal := math.Acos(max(0, 1 - p.upperTip / ry))
    angle := (terminal + quarterCircle) / 2
    center := w - rx * math.Sin(angle)

    p.terminalArc(center, ry, rx, -ry, angle, 0)
    p.quarterTurn(0, 0, -rx, 0, 0, ry)
    p.quarterTurn(0, h, 0, ry, rx, 0)
    p.terminalArc(center, h - ry, rx, ry, 0, angle)
    p.terminalArc(center, h - ry, ix, iy, angle, 0)
    p.quarterTurn(s, h - t, -ix, 0, 0, -iy)
    p.quarterTurn(s, t, 0, -iy, ix, 0)
    p.terminalArc(center, ry, ix, -iy, 0, angle)
}

// openBowl cuts the common C stroke at the measured x-height or capital
// opening. The middle arm of e meets a flat stem on each side.
func (p *warpPen) openBowl(r rune) {
    w, h, s, t := p.width, p.height, p.stem, p.bar
    left, right := s / 2, w - s / 2
    top, base := t / 2, h - t / 2
    radius := p.bodyRadius

    if r == 'C' || r == 'G' {
        radius = p.capRadius
    }

    reach := min(radius + t, p.middle - t)

    switch r {
        case 'G':
            p.stroke(radius, right, reach, right, top, left, top, left, base, right, base)
            p.block(w - s, p.middle, w, h)

        case 'e':
            if p.flatBase {
                p.stroke(radius, right, p.middle + t / 2, right, top, left, top, left, base, w, base)
            } else {
                p.stroke(
                    radius,
                    right, p.middle + t / 2,
                    right, top,
                    left, top,
                    left, base,
                    right, base,
                    right, h - reach,
                )
            }

            p.block(left, p.middle - t / 2, right, p.middle + t / 2)

        default:
            p.stroke(radius, right, reach, right, top, left, top, left, base, right, base, right, h - reach)
    }
}

// spine uses one continuous centerline through the waist of S, s and
// currency symbols. The shared horizontal is exactly one bar thick.
func (p *warpPen) spine() {
    w, h, s, t := p.width, p.height, p.stem, p.bar
    left, right := s / 2, w - s / 2
    top, base := t / 2, h - t / 2
    radius := p.bodyRadius
    reach := min(radius + t, p.middle - t - t / 2)

    if p.flatTop && p.flatBase {
        const shoulder = 0.28 // Depth of the sharp diagonal in the bold cut.

        turn := h * shoulder

        p.stroke(radius, w, top, left, top, left, turn)
        p.sweep(
            left, turn,
            left, p.middle - radius,
            w / 2, p.middle,
            right, p.middle + radius,
            right, h - turn,
        )
        p.stroke(radius, right, h - turn, right, base, 0, base)

        return
    }

    p.stroke(
        radius,
        right, reach, right, top, left, top, left, p.middle,
        right, p.middle, right, base, left, base, left, h - reach,
    )
}
