package pm

import "image"

// bitmapPattern describes a repeated area fill in device coordinates.
// The reference point identifies the bottom-left pel of the first tile.
type bitmapPattern struct {
    tile        image.Image
    symbol      int // A PM device pattern when the pattern set has no bitmap.
    origin      image.Point
    ink, paper  int
    monochrome  bool
    transparent bool
}

// bitmapUse distinguishes a memory DC selection from a local pattern tag.
// Both reserve the same HBITMAP throughout the process.
type bitmapUse int

// bitmapAvailable permits either selection or tagging. A selected bitmap
// also has a distinct error code when the caller attempts to delete it.
const (
    bitmapAvailable bitmapUse = iota
    bitmapSelected
    bitmapTagged
)

// patternTag reports whether a local set or a restorable set still refers
// to the bitmap. GpiDeleteSetId affects only the current state.
func patternTag(bitmap int, ids map[int]int, saved []savedSpace) bool {
    for _, handle := range ids {
        if handle == bitmap {
            return true
        }
    }

    for _, state := range saved {
        for _, handle := range state.bitmapIDs {
            if handle == bitmap {
                return true
            }
        }
    }

    return false
}

// bitmapUseOf checks every open frame before reserving or deleting a bitmap.
// WinBeginPaint can temporarily suspend a memory PS and its save levels.
func (p *Presentation) bitmapUseOf(bitmap int) bitmapUse {
    for view := range p.messageFrames {
        for key, value := range view.values {
            if key[1] == psBitmap && value == bitmap {
                return bitmapSelected
            }
        }

        for _, space := range view.spaces {
            if patternTag(bitmap, space.bitmapIDs, space.saved) {
                return bitmapTagged
            }
        }

        for _, clip := range view.paintClips {
            if clip.prior == nil {
                continue
            }

            if clip.prior.bitmap == bitmap {
                return bitmapSelected
            }

            if patternTag(bitmap, clip.prior.state.bitmapIDs, clip.prior.saved) {
                return bitmapTagged
            }
        }
    }

    return bitmapAvailable
}

// currentPattern resolves the selected PM pattern, colors and transformed
// reference point once for a fill or raster operation. A local bitmap takes
// precedence over the stock symbol, as specified by GpiSetPatternSet.
func (p *Presentation) currentPattern(h int) bitmapPattern {
    pattern := bitmapPattern{ink: p.resolveColor(h, p.primitiveInk(h, areaPrimitive))}
    s := p.spaces[h]

    if s == nil {
        return pattern
    }

    area := &s.attrs[areaPrimitive - 1]
    id := s.bitmapIDs[area.fields[areaSetField][0]]
    pattern.tile = p.bitmaps[id]
    pattern.paper = p.resolveColor(h, area.fields[backColorField][0])
    pattern.transparent = area.fields[backMixField][0] == backLeaveAlone

    if pattern.tile == nil {
        pattern.symbol = area.fields[areaPatternField][0]
    } else {
        pattern.monochrome = p.bitmapDepth(id) == bitmapMono
    }

    origin, ok := s.worldToDevice().apply(area.fields[areaReferenceField])

    if ok {
        pattern.origin = image.Pt(origin[0], origin[1])
    }

    return pattern
}

// sample returns one repeating pattern pixel and its coverage. Floor
// division keeps the tile aligned left of and below the reference point.
func (pattern bitmapPattern) sample(x, y int) (int, bool) {
    if pattern.tile == nil {
        switch pattern.symbol {
            case patSymHalftone:
                if (x - pattern.origin.X) & 1 != (y - pattern.origin.Y) & 1 {
                    return pattern.paper, !pattern.transparent
                }

            case patSymVert:
                if (x - pattern.origin.X) % stripePitch != 0 {
                    return pattern.paper, !pattern.transparent
                }

            case patSymHoriz:
                if (y - pattern.origin.Y) % stripePitch != 0 {
                    return pattern.paper, !pattern.transparent
                }
        }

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

// patSymVert and patSymHoriz are the standard PM stripe symbols in PMGPI.H.
// The device pattern stays in pels when the world transform changes.
const (
    patSymVert     = 9    // PATSYM_VERT
    patSymHoriz    = 10   // PATSYM_HORIZ
    stripePitch    = 4    // Device pels between consecutive lines of the stripe patterns.
    ropPatternCopy = 0xf0 // ROP_PATCOPY, independent of source and destination.
)

// paintStripes aligns the virtual display's one-pel lines to the transformed
// lower-left GpiSetPatternRefPoint. Each clipped band uses the same origin.
// BM_DEFAULT leaves the destination between the lines unchanged.
func (m *Machine) paintStripes(h int, s *graphicsSpace, r image.Rectangle, symbol int) {
    area := &s.attrs[areaPrimitive - 1]
    origin, ok := s.worldToDevice().apply(area.fields[areaReferenceField])
    r = r.Intersect(image.Rect(0, 0, maxSurfaceAxis, maxSurfaceAxis))

    if !ok || r.Empty() {
        return
    }

    if area.fields[backMixField][0] == mixOverpaint {
        m.paintDevice(h, r, area.fields[backColorField][0], false)
    }

    ink := m.primitiveInk(h, areaPrimitive)

    if symbol == patSymVert {
        first := r.Min.X + (origin[0] - r.Min.X) & (stripePitch - 1)

        for x := first; x < r.Max.X; x += stripePitch {
            m.paintDevice(h, image.Rect(x, r.Min.Y, x + linePel, r.Max.Y), ink, false)
        }

        return
    }

    first := r.Min.Y + (origin[1] - r.Min.Y) & (stripePitch - 1)

    for y := first; y < r.Max.Y; y += stripePitch {
        m.paintDevice(h, image.Rect(r.Min.X, y, r.Max.X, y + linePel), ink, false)
    }
}

// paintArea fills one device rectangle using the selected local or standard
// pattern. Reuse the blit path so clipped bands share a single pattern origin.
func (m *Machine) paintArea(h int, r image.Rectangle) {
    s := m.spaces[h]

    if s != nil {
        fields := &s.attrs[areaPrimitive - 1].fields

        if fields[areaSetField][0] != defaultSetID || fields[areaPatternField][0] == patSymHalftone {
            op := bitmapTransfer{
                to:      r,
                rop:     ropPatternCopy,
                pattern: m.currentPattern(h),
            }

            m.drawTransfer(h, &op)

            return
        }

        symbol := fields[areaPatternField][0]

        if symbol == patSymVert || symbol == patSymHoriz {
            m.paintStripes(h, s, r, symbol)

            return
        }
    }

    m.paintDevice(h, r, m.primitiveInk(h, areaPrimitive), false)
}
