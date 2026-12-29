package pm

import (
    "image"
    "image/draw"
)

// The transfer header starts with cbFix. OS/2 1.x uses unsigned short
// dimensions. Later versions have LONG dimensions and optionally carry
// compression, color counts and halftone parameters.
const (
    coreHeaderBytes     = 12 // BITMAPINFOHEADER.
    shortHeaderBytes    = 16 // Through cBitCount in BITMAPINFOHEADER2.
    commonHeaderBytes   = 40 // Through cclrImportant.
    extendedHeaderBytes = 64 // Full BITMAPINFOHEADER2.
    firstScan           = 0  // PM numbers rows from the bottom.
    bitmapPointCount    = 4  // Two target points followed by two source points.
    bboOr               = 0  // BBO_OR
    bboAnd              = 1  // BBO_AND
    bboIgnore           = 2  // BBO_IGNORE
)

// bitmapInputFormat validates the full header and any RGB or RGB2 table
// before the decoder reads the caller's buffer.
func (m *Machine) bitmapInputFormat(info int) (scanFormat, bool) {
    if !m.guestBuffer(info, dwordBytes, readAccess) {
        return scanFormat{}, false
    }

    size := m.word(info)

    switch size {
        case coreHeaderBytes, shortHeaderBytes, commonHeaderBytes, extendedHeaderBytes:
            if !m.guestBuffer(info, size, readAccess) {
                return scanFormat{}, false
            }

        default:
            return scanFormat{}, false
    }

    f, ok := m.bitmapScanFormat(info)

    if !ok || f.colors < 0 || f.colors > 0 && !m.guestBuffer(info + size, f.colors * f.entryBytes, readAccess) {
        return scanFormat{}, false
    }

    return f, true
}

// uploadedScans snapshots a bounded bottom-up source buffer. The guest may
// release it after the call, including when a segment retains the image.
func (m *Machine) uploadedScans(f scanFormat, pixels, info int) (image.Image, bool) {
    if f.height <= 0 || f.height > maxSurfaceAxis || f.width * f.height > maxControlPixels ||
        f.stride * f.height > maxFile || pixels % dwordBytes != 0 ||
        !m.guestBuffer(pixels, f.stride * f.height, readAccess) {
        return nil, false
    }

    return m.decodeScans(f, pixels, info), true
}

// gpiSetBitmapBits replaces complete rows of the selected memory bitmap
// without applying the presentation space's transforms or clipping objects.
func (m *Machine) gpiSetBitmapBits(p params) int {
    h, pixels, info := p[0], p[3], p[4]
    start, count := int(int32(p[1])), int(int32(p[2]))
    space := m.checkedSpace(h)

    if space == nil {
        return m.gpiAltFailure(pmerrInvHPS)
    }

    if m.devices[space.device] != memoryDevice {
        return m.gpiAltFailure(pmerrIncorrectDCType)
    }

    bitmap := m.values[pair{h, psBitmap}]
    target := m.bitmaps[bitmap]

    if target == nil {
        return m.gpiAltFailure(pmerrNoBitmapSelected)
    }

    bounds := target.Bounds()

    if start < firstScan || start >= bounds.Dy() {
        return m.gpiAltFailure(pmerrInvScanStart)
    }

    if count < 0 {
        return m.gpiAltFailure(pmerrInvLengthOrCount)
    }

    if count == 0 {
        return 0
    }

    f, ok := m.bitmapInputFormat(info)

    if !ok || f.width != bounds.Dx() {
        return m.gpiAltFailure(pmerrInvInfoTable)
    }

    f.height = min(count, bounds.Dy() - start)
    src, ok := m.uploadedScans(f, pixels, info)

    if !ok {
        return m.gpiAltFailure(pmerrParameterRange)
    }

    depth := m.bitmapDepth(bitmap)

    if f.depth != depth && depth <= bitmapRGB555 {
        format := f
        format.depth = depth

        src = convertBitmap(src, format)
    }

    if f.height == bounds.Dy() && src.Bounds() == bounds {
        m.bitmaps[bitmap] = src

        delete(m.planes, bitmap)
    } else {
        area := bounds
        area.Max.Y -= start
        area.Min.Y = area.Max.Y - f.height

        m.updateBitmapRows(h, target, area, src)
    }

    return f.height
}

// updateBitmapRows preserves untouched rows and their palette. Map each
// source index once, even when the guest supplies a large indexed strip.
func (m *Machine) updateBitmapRows(h int, target image.Image, area image.Rectangle, src image.Image) {
    dst, indexedTarget := target.(*image.Paletted)
    from, indexedSource := src.(*image.Paletted)

    if !indexedTarget || !indexedSource {
        draw.Draw(m.writableBitmap(h), area, src, src.Bounds().Min, draw.Src)

        return
    }

    var indices [1 << byteBits]byte

    for i, entry := range from.Palette {
        if i < len(dst.Palette) && packedRGB(entry) == packedRGB(dst.Palette[i]) {
            indices[i] = byte(i)
        } else {
            indices[i] = byte(dst.Palette.Index(entry))
        }
    }

    for row := range area.Dy() {
        in := from.Pix[row * from.Stride:]
        out := dst.Pix[dst.PixOffset(area.Min.X, area.Min.Y + row):]

        for col := range area.Dx() {
            out[col] = indices[in[col]]
        }
    }
}

// bitmapOrder retains a private, decoded source rectangle. The target
// points remain in world coordinates in the surrounding graphicOrder.
type bitmapOrder struct {
    source    image.Image
    low, high pair
    rop, mode int
}

// storageCharge counts source pixels and palette storage in units of the
// shared segment order budget. All retained bitmaps together stay within
// the same maximum byte count as a guest file.
func (b *bitmapOrder) storageCharge() int {
    const (
        bytesPerOrder = maxFile / maxPictureOrders
        colorBytes    = 32 // Bound a palette interface and its boxed color value.
    )

    length := 0

    switch src := b.source.(type) {
        case *image.RGBA:
            length = len(src.Pix)

        case *image.Paletted:
            length = len(src.Pix) + colorBytes * len(src.Palette)
    }

    return (length + bytesPerOrder - 1) / bytesPerOrder
}

// gpiDrawBits validates four POINTLs and copies uncompressed guest data
// through the same clipping, stretching and raster operations as GpiWCBitBlt.
func (m *Machine) gpiDrawBits(p params) int {
    h, pixels, info := p[0], p[1], p[2]
    count, points, rop, mode := p[3], p[4], p[5], p[6]
    space := m.checkedSpace(h)

    if space == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if count != bitmapPointCount {
        return m.pmFailure(pmerrInvLengthOrCount)
    }

    if !m.guestBuffer(points, bitmapPointCount * pointBytes, readAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    if rop &^ byteMask != 0 {
        return m.pmFailure(pmerrInvBitBltMix)
    }

    if mode != bboOr && mode != bboAnd && mode != bboIgnore {
        return m.pmFailure(pmerrInvBitBltStyle)
    }

    if m.metafileOutput(h) != nil ||
        m.devices[space.device] == memoryDevice && m.bitmaps[m.values[pair{h, psBitmap}]] == nil {
        return m.pmFailure(pmerrIncorrectDCType)
    }

    bits := &bitmapOrder{
        low:  m.gpiPoint(points + 2 * pointBytes),
        high: m.gpiPoint(points + 3 * pointBytes),
        rop:  rop,
        mode: mode,
    }
    order := graphicOrder{
        kind:   orderBitmap,
        start:  m.gpiPoint(points),
        end:    m.gpiPoint(points + pointBytes),
        box:    drawFill,
        bitmap: bits,
    }

    if order.end[0] < order.start[0] || order.end[1] < order.start[1] {
        return m.pmFailure(pmerrInvRect)
    }

    op := bitmapTransfer{rop: rop, mode: mode}

    if op.usesSource() {
        if bits.high[0] < bits.low[0] || bits.high[1] < bits.low[1] {
            return m.pmFailure(pmerrInvRect)
        }

        if bits.high[0] == bits.low[0] || bits.high[1] == bits.low[1] {
            return pmTrue
        }

        f, ok := m.bitmapInputFormat(info)

        if !ok {
            return m.pmFailure(pmerrInvInfoTable)
        }

        bits.source, ok = m.uploadedScans(f, pixels, info)

        if !ok {
            return m.pmFailure(pmerrParameterRange)
        }

        if f.depth == bitmapMono && m.bitmapDepth(m.values[pair{h, psBitmap}]) != bitmapMono {
            m.imagePalette(h, bits.source.(*image.Paletted))
        }
    }

    if !m.bitmapTarget(h, order, &op) {
        return m.pmFailure(pmerrInvCoordinate)
    }

    immediate, ok := m.retainOrder(h, order)

    if !ok {
        return m.pmFailure(pmerrHeapExhausted)
    }

    if immediate && m.drawTransfer(h, &op) == pmFalse {
        return m.pmFailure(pmerrIncorrectDCType)
    }

    return pmTrue
}

// imagePalette converts source zeros and ones to the current image
// background and foreground on a color device.
func (p *Presentation) imagePalette(h int, src *image.Paletted) {
    ink := p.primitiveInk(h, imagePrimitive)
    paper := clrBackground

    if space := p.spaces[h]; space != nil {
        paper = space.attrs[imagePrimitive - 1].fields[backColorField][0]
    }

    src.Palette[0] = rasterColor(p.resolveColor(h, paper))
    src.Palette[1] = rasterColor(p.resolveColor(h, ink))
}

// bitmapTarget computes an inclusive destination and an exclusive source
// for both immediate drawing and subsequent retained-segment playback.
func (m *Machine) bitmapTarget(h int, order graphicOrder, op *bitmapTransfer) bool {
    b := order.bitmap
    op.src, op.rop, op.mode = b.source, b.rop, b.mode

    if op.usesPattern() {
        op.pattern = m.currentPattern(h)
    }

    transform := m.space(h).worldToDevice()
    a, first := transform.apply(order.start)
    end, last := transform.apply(order.end)

    if !first || !last {
        return false
    }

    end[0]++
    end[1]++

    low, high := b.low, b.high

    if op.src == nil {
        low = pair{}
        high = pair{end[0] - a[0], end[1] - a[1]}
    }

    return op.setBounds(a, end, low, high)
}
