package pmfont

// lowercase fits the shared x-height between the ascender and baseline.
// Upright strokes start and end on the same grid across the alphabet.
func (p *warpPen) lowercase(r rune) bool {
    w, h, s, t := p.width, p.height, p.stem, p.bar
    top := max(0, p.xTop)
    bottom := min(h, p.baseline)
    left, right := s / 2, w - s / 2
    shoulder, base := top + t / 2, bottom - t / 2
    radius := p.bodyRadius

    const clearance = 0.5 // Keep a half-pixel gap before overhanging crossbars.

    switch r {
        case 'a':
            //leave a full bar of background between the hook and the bowl
            hook := min(radius + t, p.middle - t - t / 2)

            //a projecting foot occupies the last column only at the baseline
            if p.flatBase && p.upperWidth > 2 * s && p.upperWidth < w {
                right = p.upperWidth - s / 2

                p.stroke(radius, left, hook, left, shoulder, right, shoulder, right, base, w, base)
            } else {
                p.stroke(radius, left, hook, left, shoulder, right, shoulder, right, h)
            }

            p.stroke(radius, right, p.middle, left, p.middle, left, base, right, base, right, p.middle)

        case 'b', 'd', 'p', 'q', 'g':
            p.loop(0, top, w, bottom, radius)

            if r == 'b' || r == 'p' {
                p.block(0, 0, s, h)
            } else if r == 'g' {
                p.stroke(radius, right, 0, right, h - t / 2, left, h - t / 2)
            } else {
                p.block(w - s, 0, w, h)
            }

        case 'c', 'e':
            p.openBowl(r)

        case 'f':
            p.stroke(radius, w / 2, h, w / 2, t / 2, w, t / 2)
            p.block(clearance, top, w, top + t)

        case 'h', 'n', 'm', 'r':
            p.block(0, 0, s, h)

            if r == 'm' {
                p.arch(left, w / 2, shoulder)
                p.arch(w / 2, right, shoulder)
            } else if r == 'r' {
                p.sweep(left, shoulder + s + radius, left, shoulder, w, shoulder)
            } else {
                p.arch(left, right, shoulder)
            }

        case 'i', 'j':
            x := max(0, w - s)

            if r == 'i' {
                x = 0
            }

            p.block(x, 0, w, min(p.dot, top - t))

            if r == 'j' {
                p.stroke(radius, right, top, right, h - t / 2, 0, h - t / 2)
            } else {
                p.block(x, top, w, h)
            }

        case 'l':
            if w > s + clearance && p.foot < w {
                p.stroke(radius, left, 0, left, base, w, base)
            } else {
                p.block(0, 0, w, h)
            }

        case 'o':
            p.loop(0, 0, w, h, radius)

        case 's':
            p.spine()

        case 't':
            if p.foot > s + clearance {
                p.stroke(radius, w / 2, 0, w / 2, base, w, base)
            } else {
                p.block((w - s) / 2, 0, (w + s) / 2, h)
            }

            p.block(clearance, top, w, top + t)

        case 'u':
            p.stroke(radius, left, 0, left, base, right, base, right, base - 2 * radius)
            p.block(w - s, 0, w, h)

        case 'y':
            extent := p.slopeWidth(w / 2, bottom)
            joint := w / 2
            end := joint - (right - joint) * (base - bottom + t) / bottom

            p.polygon(0, 0, extent, 0, joint + extent / 2, bottom, joint - extent / 2, bottom)
            p.polygon(w - extent, 0, w, 0, joint + extent / 2, bottom, joint - extent / 2, bottom)
            p.sweep(joint, bottom, end, h - t / 2, 0, h - t / 2)

        default:
            return false
    }

    return true
}

// arch draws one lowercase shoulder between two stem axes. The initial
// turn meets the upright below the x-height, leaving a small open join.
func (p *warpPen) arch(left, right, top float64) {
    const rise = 0.32 // Portion of a stem above the shoulder junction.

    join := top + (p.height - top) * rise
    middle := (left + right) / 2
    start := left + p.stem / 4

    p.sweep(start, join, start, top, middle, top, right, top, right, join)
    p.block(right - p.stem / 2, join, right + p.stem / 2, p.height)
}
