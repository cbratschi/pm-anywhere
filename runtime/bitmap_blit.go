package pm

import (
    "image"
    "image/draw"
    "slices"
)

// bitmapTransfer keeps OS/2 rectangles in device coordinates until the last
// step. The destination can be a small clipped part of a larger client.
type bitmapTransfer struct {
    src     image.Image
    dst     *image.RGBA
    from    image.Rectangle
    to      image.Rectangle
    height  int // Height of the complete target in device pixels.
    rop     int // Truth table indexed by pattern, source and destination bits.
    pattern bitmapPattern
    button  *buttonPaint // Active BN_PAINT destination, if the PS belongs to its owner.
    mode    int          // Combination of source pixels when reducing the image.
}

// usesSource compares ROP truth table entries that differ only in their
// source bit. A source-independent fill never reads the guest's pixel data.
func (op *bitmapTransfer) usesSource() bool {
    const (
        sourceShift = 2    // S is the middle bit of the P,S,T selector.
        lowPairs    = 0x33 // Compare both values of T for each P.
    )

    return (op.rop ^ op.rop >> sourceShift) & lowPairs != 0
}

// usesPattern compares the two halves of the P,S,T truth table.
func (op *bitmapTransfer) usesPattern() bool {
    const (
        patternShift = 4 // Four combinations of S and T per value of P.
        lowHalf      = 1 << patternShift - 1
    )

    return op.rop >> patternShift != op.rop & lowHalf
}

// transferSource expands a monochrome source with the destination PS image
// colors. Only the palette is private to this transfer. The source bits and
// colors selected in the memory PS must remain unchanged.
func (p *Presentation) transferSource(h, source int) image.Image {
    const monoColors = 1 << bitmapMono // One background and one foreground entry.

    src := p.bitmaps[source]
    target := p.values[pair{h, psBitmap}]

    if p.bitmapDepth(source) == bitmapMono && p.bitmapDepth(target) != bitmapMono {
        if plane, ok := src.(*image.Paletted); ok && len(plane.Palette) >= monoColors {
            mask := *plane
            mask.Palette = slices.Clone(plane.Palette)

            p.imagePalette(h, &mask)

            return &mask
        }
    }

    return src
}

// transferPS takes the selected source bitmap from its own presentation.
// GpiBitBlt uses the destination's colors for monochrome expansion. A
// raster client can also supply its current pixels through a window PS.
func (p *Presentation) transferPS(target, source int) image.Image {
    from := p.spaceFrame(source)
    bitmap := from.values[pair{source, psBitmap}]

    if bitmap != nullHandle {
        return p.transferSource(target, bitmap)
    }

    if from.workerFrame && from.surface != nil && from.drawingWindow(source) == from.clientHWND {
        return from.surface.image
    }

    return nil
}

// bitmapBlit handles memory and owner-drawn output for GpiBitBlt and
// GpiWCBitBlt. World coordinates include the target's upper-right pixel.
// Device rectangles and both source forms exclude the upper-right pixel.
func (m *Machine) bitmapBlit(p params, world bool) int {
    if p[2] < 2 || p[2] > 4 || p[3] == 0 || p[4] < 0 || p[4] > 255 || p[5] & 3 == 3 {
        return 0
    }

    h, source := p[0], p[1]
    op := bitmapTransfer{
        rop:  p[4],
        mode: p[5] & 3,
    }

    if op.usesSource() {
        if world {
            op.src = m.transferSource(h, source)
        } else {
            op.src = m.transferPS(h, source)
        }

        if p[2] == 2 || op.src == nil {
            return 0
        }
    }

    if op.usesPattern() {
        op.pattern = m.currentPattern(h)
    }

    if !m.transferBounds(&op, h, p[2], p[3], world) {
        return 0
    }

    return m.drawTransfer(h, &op)
}

// drawTransfer chooses the PM drawing target before intersecting the
// transfer with its clip region. It returns zero for an invalid target.
func (m *Machine) drawTransfer(h int, op *bitmapTransfer) int {
    if space := m.spaces[h]; space != nil && space.controls[displayControl] == drawControlOff {
        return 1
    }

    window := m.drawingWindow(h)

    if button := m.buttonPaint; button != nil && button.handle == window {
        button.flush(m.marks[window])

        op.button = button
        op.dst = button.face
        op.height = op.dst.Bounds().Dy()
    } else if c := m.containers[window]; c != nil && c.target != nil {
        op.dst = c.target
        op.height = m.sizes[window][1]
    } else if target := m.writableBitmap(h); target != nil {
        op.dst = target
        op.height = target.Bounds().Dy()
    } else if m.workerFrame && window == m.clientHWND && m.surface != nil {
        op.dst = m.surface.image
        op.height = op.dst.Bounds().Dy()
        m.surface.dirty = true
    } else if size := m.sizes[window]; size[0] > 0 && size[1] > 0 {
        return m.transferWindow(h, window, op)
    } else {
        return 0
    }

    if op.src == op.dst {
        //overlapping regions must read the original pixels even when stretched
        clone := image.NewRGBA(op.dst.Bounds())

        draw.Draw(clone, clone.Rect, op.src, clone.Rect.Min, draw.Src)

        op.src = clone
    }

    if parts, clipped := m.drawingClip(h); clipped {
        for _, r := range parts {
            op.copyPart(r.Intersect(op.to))
        }
    } else {
        op.copyPart(op.to)
    }

    return 1
}

// transferAreas intersects a device-space destination with the system,
// page and application clips. Its disjoint results keep the unclipped
// transfer origin available for sampling, even on an obscured window.
func (p *Presentation) transferAreas(h int, target image.Rectangle) []image.Rectangle {
    if target.Empty() {
        return nil
    }

    if clips, limited := p.drawingClip(h); limited {
        return markClips(nil, target, clips)
    }

    return []image.Rectangle{target}
}

// transferWindow reconstructs and replaces only the visible bands of
// a window raster. A bounding rectangle would also erase retained text,
// icons and inversions in the holes of a complex clip.
func (m *Machine) transferWindow(h, window int, op *bitmapTransfer) int {
    const maxWindowTransfer = 65536 // Bound scratch pixels per window blit.

    target := op.to.Intersect(m.clientRect(window))
    areas := m.transferAreas(h, target)

    if len(areas) == 0 {
        return pmTrue
    }

    if target.Dx() * target.Dy() > maxWindowTransfer || len(areas) > maxWindowMarks {
        return pmFalse
    }

    op.height = m.sizes[window][1]

    for _, area := range areas {
        op.dst = m.windowPixels(window, area)

        op.copyPart(area)
        m.retainPixels(window, area, op.dst)
    }

    return pmTrue
}

// windowPixels reconstructs the visible background for mask and color
// operations on small child windows such as status-bar indicators.
func (p *Presentation) windowPixels(h int, area image.Rectangle) *image.RGBA {
    height := p.sizes[h][1]
    bounds := image.Rect(area.Min.X, height - area.Max.Y, area.Max.X, height - area.Min.Y)
    dst := image.NewRGBA(bounds)

    draw.Draw(dst, bounds, image.NewUniform(rasterColor(p.controlFace())), image.Point{}, draw.Src)

    for _, mark := range p.marks[h] {
        rect := image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H)

        if part := rect.Intersect(bounds); !part.Empty() {
            if mark.pixels != nil {
                src := mark.pixels.Bounds().Min.Add(part.Min.Sub(rect.Min))

                draw.Draw(dst, part, mark.pixels, src, draw.Src)
            } else if mark.arrow != noArrow {
                path := controlPath{rgb: mark.RGB, points: mark.Triangle()}

                path.paint(dst, logicalDPI)
            } else {
                draw.Draw(dst, part, image.NewUniform(rasterColor(mark.RGB)), image.Point{}, draw.Src)
            }
        }
    }

    return dst
}

// retainImage keeps an immutable child raster in paint order. Count images
// and pixels independently of the bounded list of solid GPI strokes.
func (p *Presentation) retainImage(h int, pixels *image.RGBA) {
    bounds := pixels.Bounds()
    count, total := 1, bounds.Dx() * bounds.Dy()
    replaced := 0

    //keep the old display intact if the replacement exceeds a drawing limit
    for target, marks := range p.marks {
        for _, mark := range marks {
            if target == h && mark.coveredBy(bounds) {
                replaced++

                continue
            }

            if mark.pixels != nil {
                count++

                total += mark.W * mark.H
            }
        }
    }

    if count > maxPictures || total > maxPicturePixels ||
        len(p.marks[h]) - replaced >= maxWindowMarks || p.markCount - replaced >= maxSessionMarks {
        return
    }

    height := p.sizes[h][1]
    area := image.Rect(bounds.Min.X, height - bounds.Max.Y, bounds.Max.X, height - bounds.Min.Y)

    p.dropCoveredMarks(h, area)
    p.dropCoveredContent(h, area)

    p.marks[h] = append(p.marks[h], Mark{
        X:      bounds.Min.X,
        Y:      bounds.Min.Y,
        W:      bounds.Dx(),
        H:      bounds.Dy(),
        pixels: pixels,
    })

    p.markCount++
    p.paintSerial++
}

// retainPixels replaces fully covered marks with the final blit. A dense
// control image can need more runs than an entire window's stroke budget.
func (p *Presentation) retainPixels(h int, area image.Rectangle, pixels *image.RGBA) {
    if area.Dx() * area.Dy() >= maxWindowMarks {
        p.retainImage(h, pixels)

        return
    }

    p.dropCoveredMarks(h, area)
    p.dropCoveredContent(h, area)

    height := p.sizes[h][1]
    bounds := pixels.Bounds()

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        for x := bounds.Min.X; x < bounds.Max.X; {
            if len(p.marks[h]) >= maxWindowMarks || p.markCount >= maxSessionMarks {
                return
            }

            pixel := pixels.RGBAAt(x, y)
            end := x + 1

            for end < bounds.Max.X && pixels.RGBAAt(end, y) == pixel {
                end++
            }

            p.rectMark(h, x, height - 1 - y, end, height - y, packedRGB(pixel))

            x = end
        }
    }
}

// transferBounds validates the source, the two destination points and
// the optional stretch extent before calculating any pixel offsets.
func (m *Machine) transferBounds(op *bitmapTransfer, h, count, ptr int, world bool) bool {
    a, b := m.gpiPoint(ptr), m.gpiPoint(ptr + 8)
    low := pair{}

    if op.src != nil {
        low = m.gpiPoint(ptr + 16)
    }

    if world {
        a, _ = m.outputPoint(h, a)
        b, _ = m.outputPoint(h, b)

        b[0]++
        b[1]++
    }

    high := pair{low[0] + b[0] - a[0], low[1] + b[1] - a[1]}

    if count == 4 && op.src != nil {
        high = m.gpiPoint(ptr + 24)
    }

    return op.setBounds(a, b, low, high)
}

// setBounds limits both input and output spans, including the combined
// work for transfers that enlarge one axis and shrink the other.
func (op *bitmapTransfer) setBounds(a, b, low, high pair) bool {
    const (
        maxOffset       = 1 << wordBits // Allow translated offscreen coordinates near a device.
        maxSourcePixels = 8_000_000     // Bound sampling work for a single raster transfer.
    )

    for _, point := range []pair{a, b, low, high} {
        if point[0] < -maxOffset || point[0] > maxOffset || point[1] < -maxOffset || point[1] > maxOffset {
            return false
        }
    }

    op.to = image.Rectangle{Min: image.Pt(a[0], a[1]), Max: image.Pt(b[0], b[1])}
    op.from = image.Rectangle{Min: image.Pt(low[0], low[1]), Max: image.Pt(high[0], high[1])}

    return !op.to.Empty() && !op.from.Empty() &&
        op.to.Dx() <= maxSurfaceAxis && op.to.Dy() <= maxSurfaceAxis &&
        op.from.Dx() <= maxSurfaceAxis && op.from.Dy() <= maxSurfaceAxis &&
        op.from.Dx() * op.from.Dy() <= maxSourcePixels &&
        max(op.to.Dx(), op.from.Dx()) * max(op.to.Dy(), op.from.Dy()) <= maxSurfacePixels
}

// copyPart maps the clipped target back to the uncut source rectangle,
// preserving the sampling origin when the PM region has multiple bands.
func (op *bitmapTransfer) copyPart(rect image.Rectangle) {
    bounds := op.dst.Bounds()
    clip := image.Rect(bounds.Min.X, op.height - bounds.Max.Y, bounds.Max.X, op.height - bounds.Min.Y)
    rect = rect.Intersect(clip)

    if rect.Empty() {
        return
    }

    if op.button != nil {
        op.button.recordCopy(image.Rect(rect.Min.X, op.height - rect.Max.Y, rect.Max.X, op.height - rect.Min.Y))
    }

    if op.rop == ropSourceCopy && op.from.Size() == op.to.Size() {
        source := op.src.Bounds()
        point := image.Pt(
            source.Min.X + op.from.Min.X + rect.Min.X - op.to.Min.X,
            source.Max.Y - op.from.Min.Y - rect.Max.Y + op.to.Min.Y,
        )
        target := image.Rect(rect.Min.X, op.height - rect.Max.Y, rect.Max.X, op.height - rect.Min.Y)

        draw.Draw(op.dst, target, op.src, point, draw.Src)

        return
    }

    for y := rect.Min.Y; y < rect.Max.Y; y++ {
        row := op.height - 1 - y

        for x := rect.Min.X; x < rect.Max.X; x++ {
            pixel, ok := op.sample(x, y)

            if !ok {
                continue
            }

            if op.rop != ropSourceCopy {
                previous := packedRGB(op.dst.RGBAAt(x, row))
                low := combinePixels(op.rop, pixel, previous)

                if op.usesPattern() {
                    mask, covered := op.pattern.sample(x, y)

                    if !covered {
                        continue
                    }

                    high := combinePixels(op.rop >> 4, pixel, previous)
                    low = low &^ mask | high & mask
                }

                pixel = low
            }

            op.dst.SetRGBA(x, row, rasterColor(pixel))
        }
    }
}

// sample reduces source cells with BBO_OR or BBO_AND. BBO_IGNORE and
// enlarged cells use a single source pixel. Out-of-range pixels are clipped.
func (op *bitmapTransfer) sample(x, y int) (int, bool) {
    if op.src == nil {
        return 0, true
    }

    u, v := x - op.to.Min.X, y - op.to.Min.Y
    start := op.from.Min.X + u * op.from.Dx() / op.to.Dx()
    bottom := op.from.Min.Y + v * op.from.Dy() / op.to.Dy()
    end, top := start + 1, bottom + 1

    if op.mode != 2 {
        end = max(end, op.from.Min.X + (u + 1) * op.from.Dx() / op.to.Dx())
        top = max(top, op.from.Min.Y + (v + 1) * op.from.Dy() / op.to.Dy())
    }

    bounds := op.src.Bounds()
    start, end = max(0, start), min(bounds.Dx(), end)
    bottom, top = max(0, bottom), min(bounds.Dy(), top)

    if start >= end || bottom >= top {
        return 0, false
    }

    result := 0

    if op.mode == 1 {
        result = 0xffffff
    }

    for j := bottom; j < top; j++ {
        for i := start; i < end; i++ {
            rgb := packedRGB(op.src.At(bounds.Min.X + i, bounds.Max.Y - 1 - j))

            if op.mode == 1 {
                result &= rgb
            } else {
                result |= rgb
            }
        }
    }

    return result, true
}

// combinePixels evaluates the four source/destination bit pairs in the
// low nibble. Pattern-dependent ROPs evaluate each nibble separately.
func combinePixels(rop, src, dst int) int {
    result := 0

    if rop & 1 != 0 {
        result |= ^(src | dst)
    }

    if rop & 2 != 0 {
        result |= dst &^ src
    }

    if rop & 4 != 0 {
        result |= src &^ dst
    }

    if rop & 8 != 0 {
        result |= src & dst
    }

    return result & rgbMask
}
