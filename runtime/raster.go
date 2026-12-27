package pm

import (
    "image"
    "image/color"
    "image/draw"
    "time"

    "pmanywhere/internal/pmfont"
)

// rasterSurface retains direct GPI writes made between paints. A bounded
// pixel buffer replaces an unbounded list of strokes for animated windows.
type rasterSurface struct {
    image *image.RGBA
    font  pmfont.Painter
    next  time.Time
    dirty bool
}

// patSymHalftone selects a device-aligned 50 percent halftone.
// mixOverpaint replaces the destination with ink or paper.
// backLeaveAlone preserves the pixels between ink dots.
const (
    patSymHalftone = 17
    mixOverpaint   = 2
    backLeaveAlone = 5
)

// writableBitmap selects the bitmap attached to a memory presentation space.
// A decoded indexed or non-premultiplied image becomes a writable RGBA
// surface on the first draw. Subsequent copies read from that same surface.
func (m *Machine) writableBitmap(h int) *image.RGBA {
    id := m.values[pair{h, psBitmap}]
    bitmap := m.bitmaps[id]

    if bitmap == nil {
        return nil
    }

    if target, ok := bitmap.(*image.RGBA); ok {
        return target
    }

    bounds := bitmap.Bounds()
    target := image.NewRGBA(bounds)

    draw.Draw(target, bounds, bitmap, bounds.Min, draw.Src)

    m.bitmaps[id] = target

    return target
}

// rasterColor converts a resolved GPI RGB value to an opaque pixel.
func rasterColor(rgb int) color.RGBA {
    return color.RGBA{byte(rgb >> 16), byte(rgb >> 8), byte(rgb), 255}
}

// fillHalftone alternates ink and paper in device coordinates. The reference
// point is in bottom-left GPI coordinates and stays fixed across clipped boxes.
// A transparent background keeps the destination pixels between ink dots.
func fillHalftone(
    dst *image.RGBA,
    rect image.Rectangle,
    origin image.Point,
    ink, paper color.RGBA,
    transparent bool,
) {
    if rect.Empty() {
        return
    }

    phase := (rect.Min.X ^ origin.X ^ (dst.Rect.Max.Y - 1 - rect.Min.Y) ^ origin.Y) & 1

    if transparent {
        for y := rect.Min.Y; y < rect.Max.Y; y++ {
            for x := rect.Min.X + phase; x < rect.Max.X; x += 2 {
                dst.SetRGBA(x, y, ink)
            }

            phase ^= 1
        }

        return
    }

    //only the first two rows need to be built pixel by pixel
    for y := rect.Min.Y; y < min(rect.Min.Y + 2, rect.Max.Y); y++ {
        for x := rect.Min.X; x < rect.Max.X; x++ {
            if (x - rect.Min.X) & 1 == phase {
                dst.SetRGBA(x, y, ink)
            } else {
                dst.SetRGBA(x, y, paper)
            }
        }

        phase ^= 1
    }

    width := 4 * rect.Dx()

    for y := rect.Min.Y + 2; y < rect.Max.Y; y++ {
        start := dst.PixOffset(rect.Min.X, y)
        source := start - 2 * dst.Stride

        copy(dst.Pix[start:start + width], dst.Pix[source:source + width])
    }
}

// rasterOp handles direct drawing and source copies for temporary PM frames.
// Unsupported raster operations continue through the normal GPI dispatcher.
func (m *Machine) rasterOp(api string, p params) bool {
    switch api {
        case "GpiBox", "GpiLine", "GpiBitBlt", "GpiCharStringAt":

        default:
            return false
    }

    h := p[0]
    s := m.sizes[m.clientHWND]

    if s[0] < 1 || s[1] < 1 || s[0] > 2048 || s[1] > 1536 {
        return false
    }

    if m.surface == nil || m.surface.image.Rect.Size() != image.Pt(s[0], s[1]) {
        screen := image.NewRGBA(image.Rect(0, 0, s[0], s[1]))

        //unpainted display memory is opaque black on the reference eCS driver
        draw.Draw(screen, screen.Rect, image.Black, image.Point{}, draw.Src)

        m.surface = &rasterSurface{image: screen}
    }

    r := m.surface
    dst := r.image

    if h != m.clientHWND {
        target := m.writableBitmap(h)

        if target == nil {
            return false
        }

        dst = target
    }

    r.dirty = true
    kind := linePrimitive

    if api == "GpiBox" {
        kind = areaPrimitive
    } else if api == "GpiCharStringAt" {
        kind = charPrimitive
    }

    rgb := m.resolveColor(h, m.primitiveInk(h, kind))
    ink := rasterColor(rgb)
    height := dst.Rect.Dy()
    point := func(addr int) image.Point {
        return image.Pt(int(int32(m.word(addr))), int(int32(m.word(addr + 4))))
    }

    switch api {
        case "GpiBitBlt":
            if p[2] != 3 || p[4] != 0xcc {
                return false
            }

            var src image.Image = r.image

            if p[1] != m.clientHWND {
                src = m.bitmaps[m.values[pair{p[1], psBitmap}]]
            }

            if src == nil {
                return false
            }

            a, b, c := point(p[3]), point(p[3] + 8), point(p[3] + 16)
            rect := image.Rect(a.X, height - b.Y, b.X, height - a.Y)
            start := image.Pt(c.X, src.Bounds().Dy() - c.Y - rect.Dy())

            draw.Draw(dst, rect, src, start, draw.Src)

        case "GpiBox":
            if p[1] != 1 {
                return false
            }

            if s := m.spaces[h]; s != nil && s.attrs[areaPrimitive - 1].fields[4][0] != 0 {
                return false
            }

            a, b := m.positions[h], point(p[2])
            m.positions[h] = pair{b.X, b.Y}
            rect := image.Rect(
                min(a[0], b.X),
                height - 1 - max(a[1], b.Y),
                max(a[0], b.X) + 1,
                height - min(a[1], b.Y),
            ).Intersect(dst.Rect)

            pattern := m.values[pair{h, psPattern}]

            if pattern == patSymHalftone || (pattern > 0 && pattern < 16) {
                origin := image.Pt(m.values[pair{h, psPatternX}], m.values[pair{h, psPatternY}])
                paper := rasterColor(pmColor(m.values[pair{h, psBackColor}]))
                transparent := m.values[pair{h, psBackMix}] == backLeaveAlone

                fillHalftone(dst, rect, origin, ink, paper, transparent)
            } else {
                draw.Draw(dst, rect, image.NewUniform(ink), image.Point{}, draw.Src)
            }

        case "GpiLine":
            a, b := m.positions[h], point(p[1])
            m.positions[h] = pair{b.X, b.Y}

            start := image.Pt(a[0], height - 1 - a[1])
            end := image.Pt(b.X, height - 1 - b.Y)
            overpaint := m.values[pair{h, psMix}] == mixOverpaint

            rasterLine(dst, start, end, ink, overpaint)

        case "GpiCharStringAt":
            if p[2] > 4096 {
                return false
            }

            if p[2] == 0 {
                return true
            }

            pos := m.positions[h]
            at := image.Pt(pos[0], pos[1])

            if p[1] != 0 {
                at = point(p[1])
            }

            face := m.gpiFace(h)
            left, _ := face.Overhang()
            text := decode(m.read(p[3], p[2]))
            strip := r.font.Draw(face, text, rgb, 96, dst.Rect.Dx())
            start := image.Pt(at.X - left, height - at.Y - face.Metrics().Ascent)
            rect := strip.Rect.Add(start)

            if m.values[pair{h, psBackMix}] == mixOverpaint {
                paper := rasterColor(pmColor(m.values[pair{h, psBackColor}]))

                draw.Draw(dst, rect, image.NewUniform(paper), image.Point{}, draw.Src)
            }

            draw.Draw(dst, rect, strip, image.Point{}, draw.Over)

            m.positions[h] = pair{at.X + face.Metrics().Width(text), at.Y}
    }

    return true
}

// maxRasterWidth and maxRasterHeight limit the temporary worker image.
// Larger or transformed presentations use the ordinary drawing path.
const (
    maxRasterWidth  = 2048 // Logical pixels.
    maxRasterHeight = 1536 // Logical pixels.
    solidPattern    = 16   // PATSYM_SOLID, above the device dither patterns.
    rasterDPI       = 96   // The worker buffer uses one pixel per PM logical unit.
)

// rasterTarget selects the direct drawing destination for a worker frame.
// Unsupported output falls back to the ordinary GPI method.
func (m *Machine) rasterTarget(h int) *image.RGBA {
    if !m.simpleRaster(h) {
        return nil
    }

    s := m.sizes[m.clientHWND]

    if s[0] < 1 || s[1] < 1 || s[0] > maxRasterWidth || s[1] > maxRasterHeight {
        return nil
    }

    if m.surface == nil || m.surface.image.Rect.Size() != image.Pt(s[0], s[1]) {
        screen := image.NewRGBA(image.Rect(0, 0, s[0], s[1]))

        //unpainted display memory is opaque black on the reference eCS driver
        draw.Draw(screen, screen.Rect, image.Black, image.Point{}, draw.Src)

        m.surface = &rasterSurface{image: screen}
    }

    r := m.surface
    dst := r.image

    if h != m.clientHWND {
        target := m.writableBitmap(h)

        if target == nil {
            return nil
        }

        dst = target
    }

    r.dirty = true

    return dst
}

// rasterPoint reads a signed guest POINTL without allocating a temporary buffer.
func (m *Machine) rasterPoint(addr int) image.Point {
    return image.Pt(int(int32(m.word(addr))), int(int32(m.word(addr + dwordBytes))))
}

// rasterCopy copies an unscaled source rectangle when the worker can satisfy the
// complete blit.
func (m *Machine) rasterCopy(p params) bool {
    h := p[0]
    dst := m.rasterTarget(h)

    if dst == nil {
        return false
    }

    height := dst.Rect.Dy()

    if p[2] != copyPointCount || p[4] != ropSourceCopy {
        return false
    }

    var src image.Image = m.surface.image

    if p[1] != m.clientHWND {
        src = m.bitmaps[m.values[pair{p[1], psBitmap}]]
    }

    if src == nil {
        return false
    }

    a := m.rasterPoint(p[3])
    b := m.rasterPoint(p[3] + pointBytes)
    c := m.rasterPoint(p[3] + 2 * pointBytes)
    rect := image.Rect(a.X, height - b.Y, b.X, height - a.Y)
    start := image.Pt(c.X, src.Bounds().Dy() - c.Y - rect.Dy())

    draw.Draw(dst, rect, src, start, draw.Src)

    return true
}

// rasterBox fills a worker rectangle with a solid or device-aligned halftone brush.
func (m *Machine) rasterBox(p params) bool {
    h := p[0]
    dst := m.rasterTarget(h)

    if dst == nil {
        return false
    }

    rgb := m.resolveColor(h, m.primitiveInk(h, areaPrimitive))
    ink := rasterColor(rgb)
    height := dst.Rect.Dy()

    if p[1] != drawFill {
        return false
    }

    if s := m.spaces[h]; s != nil && s.attrs[areaPrimitive - 1].fields[areaSetField][0] != defaultSetID {
        return false
    }

    a, b := m.positions[h], m.rasterPoint(p[2])
    m.positions[h] = pair{b.X, b.Y}
    rect := image.Rect(
        min(a[0], b.X),
        height - 1 - max(a[1], b.Y),
        max(a[0], b.X) + 1,
        height - min(a[1], b.Y),
    ).Intersect(dst.Rect)

    pattern := m.values[pair{h, psPattern}]

    if pattern == patSymHalftone || (pattern > 0 && pattern < solidPattern) {
        origin := image.Pt(m.values[pair{h, psPatternX}], m.values[pair{h, psPatternY}])
        paper := rasterColor(pmColor(m.values[pair{h, psBackColor}]))
        transparent := m.values[pair{h, psBackMix}] == backLeaveAlone

        fillHalftone(dst, rect, origin, ink, paper, transparent)
    } else {
        draw.Draw(dst, rect, image.NewUniform(ink), image.Point{}, draw.Src)
    }

    return true
}

// rasterStroke draws one line and advances the worker's current position.
func (m *Machine) rasterStroke(p params) bool {
    h := p[0]
    dst := m.rasterTarget(h)

    if dst == nil {
        return false
    }

    rgb := m.resolveColor(h, m.primitiveInk(h, linePrimitive))
    ink := rasterColor(rgb)
    height := dst.Rect.Dy()

    a, b := m.positions[h], m.rasterPoint(p[1])
    m.positions[h] = pair{b.X, b.Y}

    start := image.Pt(a[0], height - 1 - a[1])
    end := image.Pt(b.X, height - 1 - b.Y)
    overpaint := m.values[pair{h, psMix}] == mixOverpaint

    rasterLine(dst, start, end, ink, overpaint)

    return true
}

// rasterText draws a bounded character run into a worker image and advances its pen.
func (m *Machine) rasterText(p params) bool {
    h := p[0]
    dst := m.rasterTarget(h)

    if dst == nil {
        return false
    }

    rgb := m.resolveColor(h, m.primitiveInk(h, charPrimitive))
    height := dst.Rect.Dy()

    if p[2] > maxGPITextBytes {
        return false
    }

    if p[2] == 0 {
        return true
    }

    pos := m.positions[h]
    at := image.Pt(pos[0], pos[1])

    if p[1] != nullPointer {
        at = m.rasterPoint(p[1])
    }

    face := m.gpiFace(h)
    left, _ := face.Overhang()
    text := decode(m.read(p[3], p[2]))
    strip := m.surface.font.Draw(face, text, rgb, rasterDPI, dst.Rect.Dx())
    start := image.Pt(at.X - left, height - at.Y - face.Metrics().Ascent)
    rect := strip.Rect.Add(start)

    if m.values[pair{h, psBackMix}] == mixOverpaint {
        paper := rasterColor(pmColor(m.values[pair{h, psBackColor}]))

        draw.Draw(dst, rect, image.NewUniform(paper), image.Point{}, draw.Src)
    }

    draw.Draw(dst, rect, strip, image.Point{}, draw.Over)

    m.positions[h] = pair{at.X + face.Metrics().Width(text), at.Y}

    return true
}

// rasterLine samples the nearest pixel on the major axis. Explicit overpaint
// includes the last pixel of a nonempty stroke so a subsequent bitmap copy
// retains both ends. A half-pixel tie goes to the larger coordinate in either
// direction so retracing a stroke cannot create a parallel second line.
func rasterLine(dst *image.RGBA, a, b image.Point, ink color.RGBA, overpaint bool) {
    dx, dy := b.X - a.X, b.Y - a.Y
    length := max(dx, -dx, dy, -dy)

    if length > maxSurfaceAxis {
        return
    }

    x, y := a.X, a.Y
    xError, yError := length / 2, length / 2

    for range length {
        dst.SetRGBA(x, y, ink)

        xError += dx
        yError += dy

        if xError >= length {
            x++

            xError -= length
        } else if xError < 0 {
            x--

            xError += length
        }

        if yError >= length {
            y++

            yError -= length
        } else if yError < 0 {
            y--

            yError += length
        }
    }

    if overpaint && length > 0 {
        dst.SetRGBA(b.X, b.Y, ink)
    }
}

// presentRaster takes an immutable snapshot at most ten times per second.
func (m *Machine) presentRaster() {
    r := m.surface

    if r == nil || !r.dirty || time.Now().Before(r.next) || m.display.acquired {
        return
    }

    frame := image.NewRGBA(r.image.Rect)

    copy(frame.Pix, r.image.Pix)

    m.setClientDrawing(&Drawing{
        Image: frame,
        W:     frame.Rect.Dx(),
        H:     frame.Rect.Dy(),
    })

    r.dirty = false
    r.next = time.Now().Add(100 * time.Millisecond)
}
