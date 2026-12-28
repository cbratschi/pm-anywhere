package pmfont

// inset lays out a smaller form in an existing screen cell. Scale its
// pen with its counters so the enclosed shapes stay open. The advance,
// side bearings and outer baseline still belong to the original cell.
func (p *warpPen) inset(x, y, right, bottom, weight float64) warpPen {
    return warpPen{
        left:       p.left + x,
        baseline:   bottom - y,
        width:      right - x,
        height:     bottom - y,
        upperWidth: right - x,
        stem:       p.stem * weight,
        bar:        p.bar * weight,
        middle:     (bottom - y) / 2,
        capRadius:  p.capRadius * weight,
        bodyRadius: p.bodyRadius * weight,
    }
}

// include moves an inset form onto the parent baseline. Both forms
// already have their final horizontal bearings in font units.
func (p *warpPen) include(child *warpPen, bottom float64) {
    child.finish(false)
    p.finish(false)

    delta := int((p.baseline - bottom) * warpUnits)

    for _, path := range child.paths {
        for i := range path {
            path[i].Y += delta
        }

        p.paths = append(p.paths, path)
    }
}

// symbol uses the text strokes inside common logos, currency symbols
// and ligatures. Other symbols keep their original traced components.
func (p *warpPen) symbol(r rune) bool {
    const (
        insetWeight = 0.72 // Relative pen width of letters inside symbols.
        ringInset   = 0.22 // Space for the outer ring and white margin.
        slashWeight = 0.85 // Relative pen width of a crossing slash.
    )

    w, h, s, t := p.width, p.height, p.stem, p.bar
    left, right := s / 2, w - s / 2
    top, base := t / 2, h - t / 2
    center, mid := w / 2, p.middle

    switch r {
        case '©', '®':
            x, y := w * ringInset, h * ringInset
            child := p.inset(x, y, w - x, h - y, insetWeight)
            letter := 'C'

            if r == '®' {
                letter = 'R'
            }

            child.capital(letter)
            p.include(&child, h - y)

            p.stem = t

            p.loop(0, 0, w, h, min(center, mid))

        case 'Ø', 'ø':
            p.bowl(0, 0, w, h)
            p.slant(left, h, right, 0, t * slashWeight)

        case '¢', '$':
            child := p.inset(0, t, w, h - t, 1)

            if r == '$' {
                child.spine()
            } else {
                child.openBowl('c')
            }

            p.include(&child, h - t)
            p.block(center - t / 2, 0, center + t / 2, h)

        case '£':
            p.stroke(p.capRadius, right, top + p.capRadius, right, top, s, top, s, base)
            p.block(0, mid - t / 2, w - t, mid + t / 2)
            p.block(0, h - t, w, h)

        case '¥':
            p.capital('Y')
            p.block(0, mid, w, mid + t)
            p.block(0, mid + 2 * t, w, mid + 3 * t)

        case '@':
            x, y := w * ringInset, h * ringInset
            child := p.inset(x, y, w - x, h - y, insetWeight)

            child.loop(0, 0, child.width, child.height, child.bodyRadius)
            p.include(&child, h - y)

            p.stem = child.stem
            left, right = p.stem / 2, w - p.stem / 2

            p.stroke(
                p.capRadius,
                w - x, base, left, base, left, top, right, top, right, h - y,
                w - x - p.stem / 2, h - y, w - x - p.stem / 2, y,
            )

        case 'Æ', 'æ':
            first := p.inset(0, 0, center + s / 2, h, 1)
            second := p.inset(center - s / 2, 0, w, h, 1)

            if r == 'Æ' {
                first.polygon(0, h, first.width - s, 0, first.width, 0, s, h)
                first.block(s, mid, first.width, mid + t)
                second.capital('E')
            } else {
                first.lowercase('a')
                second.openBowl('e')
            }

            p.include(&first, h)
            p.include(&second, h)

        default:
            return false
    }

    return true
}
