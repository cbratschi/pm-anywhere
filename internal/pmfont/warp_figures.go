package pmfont

// numeral sets all figures on the common cap line and baseline. Paired
// counters share both their centerline and the crossbar of a capital B.
func (p *warpPen) numeral(r rune) bool {
    const (
        crossHeight = 0.72 // Position of the low horizontal stroke in four.
        flagHeight  = 0.18 // Depth of the leading flag on one.
        foot        = 0.34 // End of the diagonal of seven within the digit width.
        cut         = 0.12 // Height of each tangent at the center of two.
    )

    w, h, s, t := p.width, p.height, p.stem, p.bar
    left, right := s / 2, w - s / 2
    top, base := t / 2, h - t / 2
    center, mid := w / 2, p.middle
    radius := p.bodyRadius
    reach := radius + t

    switch r {
        case '0':
            p.loop(0, 0, w, h, p.capRadius)

        case '1':
            y := flagHeight * h

            p.block(w - s, 0, w, h)
            p.polygon(0, y, right, 0, right, t, 0, y + t)

        case '2':
            p.sweep(
                left, reach,
                left, top, center, top,
                right, top, right, reach,
                right, mid - cut * h, center, mid,
                left, mid + cut * h, left, base,
            )
            p.block(0, h - t, w, h)

        case '3':
            p.stroke(radius, left, reach, left, top, right, top, right, mid, center - t / 2, mid)
            p.stroke(radius, center - t / 2, mid, right, mid, right, base, left, base, left, h - reach)

        case '4':
            x, y := w - t - s, h * crossHeight

            p.block(x, 0, x + s, h)
            p.block(0, y - t / 2, w, y + t / 2)
            p.polygon(x, 0, x + s, 0, t, y, 0, y, 0, y - t / 2)

        case '5':
            y := mid - t

            p.block(0, 0, w, t)
            p.block(0, 0, s, y + t / 2)
            p.stroke(radius, left, y, right, y, right, base, left, base, left, h - reach)

        case '6':
            p.loop(0, mid - t / 2, w, h, radius)
            p.stroke(p.capRadius, w - left, top, left, top, left, h - reach)

        case '7':
            end := foot * w
            extent := p.slopeWidth(w - end, h - top)

            p.block(0, 0, w, t)
            p.polygon(w - extent, top, w, top, end + extent, h, end, h)

        case '8':
            p.loop(0, 0, w, mid + t / 2, radius)
            p.loop(0, mid - t / 2, w, h, radius)

        case '9':
            p.loop(0, 0, w, mid + t / 2, radius)
            p.stroke(p.capRadius, right, reach, right, base, left, base)

        default:
            return false
    }

    return true
}

// punctuation fits separators, brackets and mathematical symbols to
// their own measured rows. A standalone accent can be only one row high.
func (p *warpPen) punctuation(r rune) bool {
    w, h, s, t := p.width, p.height, p.stem, p.bar
    mid, center := p.middle, w / 2
    extent := min(w, max(t, p.slopeWidth(w, h)))

    switch r {
        case '/':
            p.polygon(w - extent, 0, w, 0, extent, h, 0, h)

        case '\\':
            p.polygon(0, 0, extent, 0, w, h, w - extent, h)

        case '(', ')':
            end, inner := w - s / 2, s / 2

            if r == ')' {
                end, inner = inner, end
            }

            p.sweep(end, t / 2, inner, h / 4, inner, mid, inner, h * 3 / 4, end, h - t / 2)

        case '<':
            p.polygon(0, mid - t / 2, w, 0, w, t, t, mid, w, h - t, w, h, 0, mid + t / 2)

        case '>':
            p.polygon(w, mid - t / 2, 0, 0, 0, t, w - t, mid, 0, h - t, 0, h, w, mid + t / 2)

        case '%':
            p.stem = t
            extent = p.slopeWidth(w, h)

            p.polygon(w - extent, 0, w, 0, extent, h, 0, h)
            p.loop(0, 0, center - t / 2, mid - t / 2, p.bodyRadius)
            p.loop(center + t / 2, mid + t / 2, w, h, p.bodyRadius)

        case '#':
            pitch := w / 3

            p.slant(pitch + t / 2, 0, pitch - t / 2, h, t)
            p.slant(w - pitch + t / 2, 0, w - pitch - t / 2, h, t)
            p.block(0, h / 3 - t / 2, w, h / 3 + t / 2)
            p.block(0, h * 2 / 3 - t / 2, w, h * 2 / 3 + t / 2)

        case '*':
            //six arms, with the diagonal terminals inset one bar from the tips
            p.block(center - t / 2, 0, center + t / 2, h)
            p.polygon(0, t, 0, 2 * t, w, h - t, w, h - 2 * t)
            p.polygon(w, t, w, 2 * t, 0, h - t, 0, h - 2 * t)

        case '×':
            p.stem = t
            extent = p.slopeWidth(w, h)

            p.polygon(0, 0, extent, 0, w, h, w - extent, h)
            p.polygon(w - extent, 0, w, 0, extent, h, 0, h)

        case '?':
            left, right := s / 2, w - s / 2
            top, reach := t / 2, h / 4

            p.sweep(
                left, reach,
                left, top, center, top,
                right, top, right, reach,
                right, mid - t, (right + center) / 2, mid - t / 2,
                center, mid, center, h - s - t,
            )
            p.block(center - s / 2, h - s, center + s / 2, h)

        case '&':
            p.ampersand()

        default:
            return p.symbol(r)
    }

    return true
}

// ampersand sweeps the two loops as one crossing stroke. Both open
// terminals and the small upper counter retain the same pen angle.
func (p *warpPen) ampersand() {
    const (
        eyeLeft   = 0.21 // Centerline of the left side of the small loop.
        eyeRight  = 0.64 // Right side of the upper loop relative to the ink width.
        eyeHeight = 0.23 // Height of the eye center from the cap line.
        arm       = 0.54 // Height of the rising terminal.
    )

    w, h := p.width, p.height
    left, right := p.stem / 2, w - p.stem / 2
    top, base := p.bar / 2, h - p.bar / 2
    x, y, end := w * eyeLeft, h * eyeHeight, w * eyeRight
    center := (x + end) / 2

    p.sweep(
        right, base,
        x, p.middle - top, x, y,
        x, top, center, top,
        end, top, end, y,
        end, p.middle - y / 2, (end + left) / 2, p.middle,
        left, p.middle + y / 2, left, h - y,
        left, base, (end + left) / 2, base,
        end, base, right, arm * h,
    )
}
