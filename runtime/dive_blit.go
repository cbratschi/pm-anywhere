package pm

import (
    "image"
    "math/bits"
)

// diveBlitter holds one validated SETUP_BLITTER. Source rows are top-down.
// The destination origin and visible rectangles are local PM coordinates,
// relative to the lower left of the window at screen.
type diveBlitter struct {
    invert         int
    input, output  int
    source, target image.Rectangle
    screen         image.Point
    full           bool
    visible        []image.Rectangle
}

// SETUP_BLITTER permits six exact prefix lengths. Dither applies only to
// direct-color conversion to indexed output, absent from the BGR4 plane.
const (
    diveInvertBytes   = 2 * dwordBytes
    diveSourceBytes   = diveInvertBytes + 5 * dwordBytes
    diveDitherBytes   = diveSourceBytes + dwordBytes
    diveTargetBytes   = diveDitherBytes + 5 * dwordBytes
    divePositionBytes = diveTargetBytes + pointBytes
    diveSetupBytes    = divePositionBytes + 2 * dwordBytes
    diveFullyVisible  = dwordMask // DIVE_FULLY_VISIBLE
    diveUpright       = 0         // No inversion of the source rectangle.
    diveFlipY         = 1         // fInvert reflects about the horizontal axis, reversing rows.
    diveFlipX         = 2         // Reflection about the vertical axis reverses columns.
)

// diveSetupBlitter copies visible rectangles before returning to the guest.
// Shorter structures preserve omitted fields. An invalid update retains the
// old settings. A null structure disables the blitter during window changes.
func (m *Machine) diveSetupBlitter(p params) int {
    d := &m.display

    if !d.valid(p[0]) {
        return diveInvalidInstance
    }

    if p[1] == nullPointer {
        m.stopVideo()

        d.blitter = diveBlitter{}

        return rcOK
    }

    size := m.word(p[1])

    switch size {
        case diveInvertBytes, diveSourceBytes, diveDitherBytes,
            diveTargetBytes, divePositionBytes, diveSetupBytes:

        default:
            return diveBufferTooSmall
    }

    next := d.blitter

    if next.target.Empty() {
        //a first setup without a visible-rectangle list covers the target
        next.full = true
    }

    fields := reader{data: m.read(p[1] + dwordBytes, size - dwordBytes)}
    next.invert = fields.u32()

    if size >= diveSourceBytes {
        next.input = diveFormat(fields.u32())

        if next.input != diveLUT8 && next.input != diveBGR4 && next.input != diveRGB4 {
            return diveSourceFormat
        }

        extent := image.Pt(fields.u32(), fields.u32())
        start := image.Pt(fields.u32(), fields.u32())

        if !validDiveSize(extent) || start.X > maxSurfaceAxis || start.Y > maxSurfaceAxis {
            return diveOutOfRange
        }

        next.source = image.Rectangle{Min: start, Max: start.Add(extent)}
    }

    if size >= diveTargetBytes {
        fields.u32() // ulDitherType

        next.output = diveFormat(fields.u32())

        if next.output != diveBGR4 && next.output != diveRGB4 {
            return diveDestinationFormat
        }

        extent := image.Pt(fields.u32(), fields.u32())
        start := fields.divePosition()

        if !validDiveSize(extent) {
            return diveInvalidRects
        }

        next.target = image.Rectangle{Min: start, Max: start.Add(extent)}
    }

    if size >= divePositionBytes {
        next.screen = fields.divePosition()
    }

    if size == diveSetupBytes {
        count, at := fields.u32(), fields.u32()
        next.full = count == diveFullyVisible
        next.visible = nil

        if !next.full {
            parts, ok := m.readRegion(count, at)

            if !ok {
                return diveInvalidRects
            }

            next.visible = parts
        }
    }

    d.blitter = next
    d.preparing = nullHandle

    if next.targetsClient(m.Presentation) {
        d.preparing = m.clientHWND
    }

    return rcOK
}

// divePosition decodes two signed LONGs in the blitter configuration.
func (r *reader) divePosition() image.Point {
    return image.Pt(int(int32(r.u32())), int(int32(r.u32())))
}

// buffer resolves screen aliases and application-owned DIVE image numbers.
func (d *diveDisplay) buffer(id int) *diveImage {
    if id == diveScreenBuffer || id == diveScreen {
        width, height, _ := diveGeometry()

        return &diveImage{
            address: diveBase,
            format:  diveBGR4,
            size:    image.Pt(width, height),
            stride:  width * divePixelBytes,
        }
    }

    return d.images[id]
}

// targetsClient recognizes a PM visible-region setup before the first
// frame. DIVE_FULLY_VISIBLE alone is ambiguous because an offscreen
// conversion may use it too. No setup grants input to the blitter.
func (b *diveBlitter) targetsClient(p *Presentation) bool {
    h := p.clientHWND

    if !p.visibility[h] || b.full || b.target.Empty() || b.target != p.clientRect(h) {
        return false
    }

    origin := p.origin(h)

    return b.screen == image.Pt(origin[0], origin[1]) && b.intersects(b.target)
}

// intersects reports whether any destination pixel survives the clip.
// Passing a nonempty list does not guarantee that it covers the blit.
func (b *diveBlitter) intersects(bounds image.Rectangle) bool {
    if b.full {
        return true
    }

    for _, visible := range b.visible {
        if bounds.Overlaps(visible) {
            return true
        }
    }

    return false
}

// diveBlitImage converts one image into a direct-color target. Each source snapshot
// precedes any writes so overlapping guest buffers are safe. Off-screen
// copies ignore the visible region and never replace the PM client image.
func (m *Machine) diveBlitImage(p params) int {
    const (
        noRow       = -1 // Source scan lines are zero-based.
        doubleWidth = 2  // Two adjacent destination pixels per palette index.
    )

    d := &m.display

    if !d.valid(p[0]) {
        return diveInvalidInstance
    }

    b := d.blitter

    if b.source.Empty() || b.target.Empty() {
        return diveNotSetup
    }

    src, dst := d.buffer(p[1]), d.buffer(p[2])

    if src == nil || dst == nil {
        return diveInvalidPlane
    }

    if src.format != b.input {
        return diveSourceFormat
    }

    //the physical screen has a fixed byte order regardless of the requested output
    screen := p[2] == diveScreenBuffer || p[2] == diveScreen

    if !screen && dst.format != b.output {
        return diveDestinationFormat
    }

    if !b.source.In(image.Rectangle{Max: src.size}) {
        return diveOutOfRange
    }

    d.preparing = nullHandle

    if !screen {
        b.screen = image.Point{}
        b.full = true
    }

    bounds := image.Rectangle{Max: dst.size}.Sub(b.screen).Intersect(b.target)

    if bounds.Empty() || !b.intersects(bounds) {
        if screen {
            m.stopVideo()
        }

        return rcOK
    }

    if b.full {
        b.visible = []image.Rectangle{bounds}
    }

    scratch := &d.scratch
    size := src.stride * src.size.Y

    check(size > 0 && size <= maxFile, "oversize DIVE source")

    scratch.pixels = scratchSpace(scratch.pixels, size)
    scratch.line = scratchSpace(scratch.line, bounds.Dx() * divePixelBytes)
    pixels, line := scratch.pixels, scratch.line

    uc(memRead(m.handle, uint64(src.address), &pixels[0], uintptr(size)))

    complete := b.full || len(b.visible) == 1 && bounds.In(b.visible[0])
    indexed := screen && src.format == diveLUT8
    forward := indexed && b.invert & diveFlipX == 0
    contiguous := forward && b.source.Dx() == b.target.Dx()
    doubled := forward && complete && bounds == b.target &&
        b.target.Dx() == doubleWidth * b.source.Dx()

    var frame *image.RGBA

    opaque := &scratch.palette

    var columns []int

    if screen {
        frame = d.frames.next(bounds.Size(), m.Drawing, complete)
    }

    if indexed {
        //pack straight RGBA once per index instead of swapping every pixel
        for i, entry := range d.source {
            opaque[i] = bits.ReverseBytes32(entry) >> byteBits | ^uint32(rgbMask)
        }
    }

    if complete && indexed && nativeDiveBatchEnabled() {
        m.batchDiveIndexed(b, bounds, src, dst, pixels, line, frame, opaque, contiguous, doubled)
    } else {
        if !contiguous && !doubled {
            scratch.columns = b.sourceColumns(bounds, scratch.columns)
            columns = scratch.columns
        }

        for _, visible := range b.visible {
            part := bounds.Intersect(visible)

            if part.Empty() {
                continue
            }

            var previous []byte
            var span []int

            row := line[:part.Dx() * divePixelBytes]
            left := part.Min.X - bounds.Min.X
            last := noRow

            if !contiguous && !doubled {
                span = columns[left : left + part.Dx()]
            }

            for y := part.Min.Y; y < part.Max.Y; y++ {
                var client []byte

                if frame != nil {
                    at := frame.PixOffset(left, bounds.Max.Y - y - 1)

                    client = frame.Pix[at : at + len(row)]
                }

                top := b.sourceRow(y)

                if top == last {
                    //the BGR4 row is still valid when a scaled image repeats a line
                    copy(client, previous)
                } else {
                    data := pixels[top * src.stride:]

                    if contiguous {
                        first := b.source.Min.X + part.Min.X - b.target.Min.X
                        indices := data[first : first + part.Dx()]

                        diveIndexedLine(row, client, indices, &d.source, opaque)
                    } else if doubled {
                        indices := data[b.source.Min.X:b.source.Max.X]

                        diveDoubledLine(row, client, indices, &d.source, opaque)
                    } else if indexed {
                        diveScaledLine(row, client, data, span, &d.source, opaque)
                    } else {
                        diveBufferLine(row, data, span, src.format, dst.format, &d.source)

                        if client != nil {
                            copyDiveLine(client, row)
                        }
                    }

                    last = top
                    previous = client
                }

                rowOffset := (dst.size.Y - (b.screen.Y + y) - 1) * dst.stride
                columnOffset := (b.screen.X + part.Min.X) * divePixelBytes

                m.write(dst.address + rowOffset + columnOffset, row)
            }
        }
    }

    if frame != nil {
        d.videoID = p[1]
        d.presented = true

        m.publishVideoFrame(&Drawing{
            Image:  frame,
            video:  d.images[p[1]],
            Opaque: complete,
            X:      bounds.Min.X,
            Y:      max(0, m.sizes[m.clientHWND][1] - bounds.Max.Y),
            W:      bounds.Dx(),
            H:      bounds.Dy(),
        })
    }

    return rcOK
}

// sourceColumns computes horizontal samples once for the entire target.
// Clipping must preserve the original scale and reflection origin.
func (b *diveBlitter) sourceColumns(bounds image.Rectangle, buffer []int) []int {
    columns := scratchSpace(buffer, bounds.Dx())

    for i := range columns {
        left := (bounds.Min.X + i - b.target.Min.X) * b.source.Dx() / b.target.Dx()

        if b.invert & diveFlipX != 0 {
            left = b.source.Dx() - left - 1
        }

        columns[i] = b.source.Min.X + left
    }

    return columns
}

// sourceRow converts a bottom-up destination coordinate into the top-down
// source image, preserving the sampling phase across visible rectangles.
func (b *diveBlitter) sourceRow(y int) int {
    top := (b.target.Max.Y - y - 1) * b.source.Dy() / b.target.Dy()

    if b.invert & diveFlipY != 0 {
        top = b.source.Dy() - top - 1
    }

    return b.source.Min.Y + top
}

// diveIndexedLine expands a contiguous indexed row directly to the guest BGR4
// framebuffer and the host RGBA image. Both slices cover only the visible span.
func diveIndexedLine(bgr, rgba, indices []byte, source, opaque *divePalette) {
    for i, index := range indices {
        offset := i * divePixelBytes

        le.PutUint32(bgr[offset:], source[index])
        le.PutUint32(rgba[offset:], opaque[index])
    }
}

// diveDoubledLine expands a full double-width row with a single palette
// lookup and one store per pixel pair in each destination.
func diveDoubledLine(bgr, rgba, indices []byte, source, opaque *divePalette) {
    const pairBytes = 2 * divePixelBytes

    for i, index := range indices {
        offset := i * pairBytes
        guest := uint64(source[index])
        host := uint64(opaque[index])

        le.PutUint64(bgr[offset:], guest | guest << dwordBits)
        le.PutUint64(rgba[offset:], host | host << dwordBits)
    }
}

// diveScaledLine expands indexed pixels in destination order for a scaled
// or horizontally reflected display without dividing in the pixel loop.
func diveScaledLine(bgr, rgba, pixels []byte, columns []int, source, opaque *divePalette) {
    for i, x := range columns {
        index := pixels[x]
        offset := i * divePixelBytes

        le.PutUint32(bgr[offset:], source[index])
        le.PutUint32(rgba[offset:], opaque[index])
    }
}

// diveBufferLine converts a row to the target's byte order. Palette
// entries are BGR4. The fourth byte of a direct-color pixel is reserved.
func diveBufferLine(line, pixels []byte, columns []int, input, output int, palette *divePalette) {
    swap := (input == diveRGB4) != (output == diveRGB4)

    for i, x := range columns {
        offset := i * divePixelBytes

        var pixel uint32

        if input == diveLUT8 {
            pixel = palette[pixels[x]]
        } else {
            pixel = le.Uint32(pixels[x * divePixelBytes:])
        }

        if swap {
            pixel = bits.ReverseBytes32(pixel) >> byteBits
        }

        le.PutUint32(line[offset:], pixel & rgbMask)
    }
}

// copyDiveLine converts a BGR4 scan line to an opaque host RGBA row.
func copyDiveLine(dst, src []byte) {
    const (
        blueBGR  = 0 // Byte offsets in the guest BGR4 pixel.
        greenBGR = 1
        redBGR   = 2

        redRGBA   = 0 // Byte offsets in the host RGBA pixel.
        greenRGBA = 1
        blueRGBA  = 2
        alphaRGBA = 3
        opaque    = byteMask // The guest reserves the fourth byte.
    )

    for offset := 0; offset < len(src); offset += divePixelBytes {
        dst[offset + redRGBA] = src[offset + redBGR]
        dst[offset + greenRGBA] = src[offset + greenBGR]
        dst[offset + blueRGBA] = src[offset + blueBGR]
        dst[offset + alphaRGBA] = opaque
    }
}
