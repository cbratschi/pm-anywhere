package pm

import "image"

// bitmapPattern describes a repeated area fill in device coordinates.
// The reference point identifies the bottom-left pel of the first tile.
type bitmapPattern struct {
    tile        image.Image
    origin      image.Point
    ink, paper  int
    monochrome  bool
    transparent bool
}

// bitmapTagged reports whether a local pattern set still owns the bitmap.
// A saved presentation space may restore an ID that is no longer current.
func (p *Presentation) bitmapTagged(bitmap int) bool {
    for _, s := range p.spaces {
        for _, id := range s.bitmapIDs {
            if id == bitmap {
                return true
            }
        }

        for _, state := range s.saved {
            for _, id := range state.bitmapIDs {
                if id == bitmap {
                    return true
                }
            }
        }
    }

    return false
}

// currentPattern resolves the selected bitmap and the transformed origin
// once for a fill or raster operation. An empty tile uses the area color.
func (p *Presentation) currentPattern(h int) bitmapPattern {
    pattern := bitmapPattern{ink: p.resolveColor(h, p.primitiveInk(h, areaPrimitive))}
    s := p.spaces[h]

    if s == nil {
        return pattern
    }

    area := &s.attrs[areaPrimitive - 1]
    id := s.bitmapIDs[area.fields[4][0]]
    pattern.tile = p.bitmaps[id]

    if pattern.tile == nil {
        return pattern
    }

    origin, ok := s.model.then(s.deviceTransform()).apply(area.fields[6])

    if ok {
        pattern.origin = image.Pt(origin[0], origin[1])
    }

    if p.bitmapDepth(id) == 1 {
        pattern.monochrome = true
        pattern.paper = p.resolveColor(h, area.fields[1][0])
        pattern.transparent = area.fields[3][0] == backLeaveAlone
    }

    return pattern
}

// sample returns one repeating pattern pixel and its coverage. Floor
// division keeps the tile aligned left of and below the reference point.
func (pattern bitmapPattern) sample(x, y int) (int, bool) {
    if pattern.tile == nil {
        return pattern.ink, true
    }

    bounds := pattern.tile.Bounds()
    point := image.Pt(x, y).Sub(pattern.origin).Mod(image.Rectangle{Max: bounds.Size()})
    rgb := packedRGB(pattern.tile.At(bounds.Min.X + point.X, bounds.Max.Y - 1 - point.Y))

    if !pattern.monochrome {
        return rgb, true
    }

    if rgb == 0 {
        return pattern.ink, true
    }

    return pattern.paper, !pattern.transparent
}

// paintArea fills one device rectangle using the selected local pattern.
// Reuse the blit path so clipped bands share a single pattern origin.
func (m *Machine) paintArea(h int, r image.Rectangle) {
    if s := m.spaces[h]; s != nil && s.attrs[areaPrimitive - 1].fields[4][0] != 0 {
        op := bitmapTransfer{
            to:      r,
            rop:     0xf0,
            pattern: m.currentPattern(h),
        }

        m.drawTransfer(h, &op)

        return
    }

    m.paintDevice(h, r, m.primitiveInk(h, areaPrimitive), false)
}
