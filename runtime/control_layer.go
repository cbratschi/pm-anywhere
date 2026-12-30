package pm

import (
    "image"
    "image/color"
    "image/draw"
    "iter"
    "math"
    "slices"

    xdraw "golang.org/x/image/draw"
    "golang.org/x/image/vector"
)

// controlPath records a filled outline at its position in the PM paint order.
// Coordinates remain in logical client pixels until a host requests a layer.
type controlPath struct {
    before  int
    rgb     int
    points  []image.Point
    clip    image.Rectangle  // Optional exposed portion of a nested control in logical pels.
    arc     int              // A circular disk or one half of a recessed ring.
    choice  *choiceIndicator // A single PM check or radio indicator at its original origin.
    caption *captionButton   // One embedded frame button rendered at the host pixel size.
}

// polygon inserts a closed control outline before the next solid fill.
func (v *ClientView) polygon(rgb int, points ...image.Point) {
    v.paths = append(v.paths, controlPath{
        before: len(v.Marks),
        rgb:    rgb,
        points: points,
    })
}

// deviceShape reports an operation whose geometry must be rendered once
// in the shared painter at the final density, including clipped fills.
func (m Mark) deviceShape() bool {
    return m.pixels != nil || m.Disk || m.Dotted || m.arrow != noArrow || !m.clip.Empty()
}

// controlSize returns the physical extent of a client that needs the
// shared shape painter. Both the logical and device dimensions are bounded
// before multiplication so the same checks apply on 32-bit hosts.
func (v *ClientView) controlSize(dpi int) image.Point {
    if dpi < logicalDPI || dpi > maxControlDPI ||
        v.Width < 1 || v.Width > maxSurfaceAxis || v.Height < 1 || v.Height > maxSurfaceAxis {
        return image.Point{}
    }

    if !v.controls && len(v.paths) == 0 &&
        !slices.ContainsFunc(v.Marks, Mark.deviceShape) {
        return image.Point{}
    }

    width := (v.Width * dpi + logicalDPI / 2) / logicalDPI
    height := (v.Height * dpi + logicalDPI / 2) / logicalDPI

    if width > maxSurfaceAxis || height > maxSurfaceAxis || width > maxSurfacePixels / height {
        return image.Point{}
    }

    return image.Pt(width, height)
}

// ControlLayer renders a client that fits a single control backing store.
// Larger clients can still use the shared painter through ControlBands.
func (v *ClientView) ControlLayer(dpi int) *image.RGBA {
    size := v.controlSize(dpi)

    if size.X == 0 || size.X * size.Y > maxControlPixels {
        return nil
    }

    layer := image.NewRGBA(image.Rectangle{Max: size})

    v.paintControls(layer, dpi)

    return layer
}

// ControlBand holds a horizontal slice of a control layer. The logical
// position and height locate the slice on a Tk canvas. Image bounds are
// absolute device coordinates, including the top of the band.
type ControlBand struct {
    Top, Height int
    Image       *image.RGBA
}

// ControlBands paints one bounded image at a time. Split only on logical
// row boundaries and round each shared edge once to preserve pen positions
// and dash phase across adjacent bands. Simple clients yield no images.
func (v *ClientView) ControlBands(dpi int) iter.Seq[ControlBand] {
    return func(yield func(ControlBand) bool) {
        size := v.controlSize(dpi)

        if size.X == 0 {
            return
        }

        rows := maxControlPixels / size.X * logicalDPI / dpi

        if size.X * size.Y <= maxControlPixels {
            rows = v.Height
        }

        for top := 0; top < v.Height; top += rows {
            bottom := min(top + rows, v.Height)
            first := (top * dpi + logicalDPI / 2) / logicalDPI
            last := (bottom * dpi + logicalDPI / 2) / logicalDPI
            dst := image.NewRGBA(image.Rect(0, first, size.X, last))

            v.paintControls(dst, dpi)

            if !yield(ControlBand{Top: top, Height: bottom - top, Image: dst}) {
                return
            }
        }
    }
}

// ScrollLayer renders just the vertical frame control at the host density.
// Its bounds include the physical client offset. This keeps the vector
// arrows sharp without allocating a full image of a scrolling document.
// A client without a scrollbar or outside the surface limits returns nil.
func (v *ClientView) ScrollLayer(dpi int) *image.RGBA {
    if v.scroll == nil || dpi < logicalDPI || dpi > maxControlDPI ||
        v.Width > maxSurfaceAxis || v.Height > maxSurfaceAxis {
        return nil
    }

    px := func(n int) int {
        return (n * dpi + logicalDPI / 2) / logicalDPI
    }
    bounds := image.Rect(px(v.Width - v.ScrollWidth), 0, px(v.Width), px(v.scroll.Height))

    if bounds.Empty() || bounds.Dx() > maxControlPixels / bounds.Dy() {
        return nil
    }

    layer := image.NewRGBA(bounds)

    v.scroll.paintControls(layer, dpi)

    return layer
}

// deviceRect converts logical GPI coordinates to absolute device edges.
// One-pel strokes keep a constant weight even at fractional zoom.
func (mark Mark) deviceRect(dpi int) image.Rectangle {
    bounds := image.Rect(
        textPixel(mark.X, dpi),
        textPixel(mark.Y, dpi),
        textPixel(mark.X + mark.W, dpi),
        textPixel(mark.Y + mark.H, dpi),
    )

    const hairline = 1 // Single PM pel.

    if mark.W == hairline {
        if mark.anchorEnd {
            bounds.Min.X = bounds.Max.X - textPixel(hairline, dpi)
        } else {
            bounds.Max.X = bounds.Min.X + textPixel(hairline, dpi)
        }
    }

    if mark.H == hairline {
        if mark.anchorEnd {
            bounds.Min.Y = bounds.Max.Y - textPixel(hairline, dpi)
        } else {
            bounds.Max.Y = bounds.Min.Y + textPixel(hairline, dpi)
        }
    }

    return bounds
}

// paintControls snaps flat fills to device boundaries and smooths only paths.
// The same order applies to live windows and suspended dialog owners.
func (v *ClientView) paintControls(dst *image.RGBA, dpi int) {
    paths := v.paths
    px := func(n int) int {
        return int(math.Round(float64(n) * float64(dpi) / logicalDPI))
    }

    for i, mark := range v.Marks {
        for len(paths) > 0 && paths[0].before == i {
            paths[0].paint(dst, dpi)

            paths = paths[1:]
        }

        target := dst

        if !mark.clip.Empty() {
            r := mark.clip
            clip := image.Rect(px(r.Min.X), px(r.Min.Y), px(r.Max.X), px(r.Max.Y)).Intersect(dst.Rect)

            if clip.Empty() {
                continue
            }

            target = dst.SubImage(clip).(*image.RGBA)
        }

        if mark.pixels != nil {
            bounds := image.Rect(px(mark.X), px(mark.Y), px(mark.X + mark.W), px(mark.Y + mark.H))

            xdraw.ApproxBiLinear.Scale(target, bounds, mark.pixels, mark.pixels.Bounds(), draw.Src, nil)

            continue
        }

        if mark.arrow != noArrow {
            mark.paintArrow(target, dpi)

            continue
        }

        if mark.Disk {
            path := controlPath{
                rgb:    mark.RGB,
                points: []image.Point{image.Pt(mark.X, mark.Y), image.Pt(mark.X + mark.W, mark.Y + mark.H)},
                arc:    filledDisk,
            }

            path.paint(target, dpi)

            continue
        }

        bounds := mark.deviceRect(dpi)
        ink := image.NewUniform(rasterColor(mark.RGB))

        if mark.Dotted {
            //keep the PM dash and gap the same width at fractional scales
            dot := px(1) // One PM pel per dot and per gap.
            clipped := bounds.Intersect(target.Bounds())
            horizontal := mark.W >= mark.H
            start, end := clipped.Min.X, clipped.Max.X
            origin := bounds.Min.X

            if !horizontal {
                start, end = clipped.Min.Y, clipped.Max.Y
                origin = bounds.Min.Y
            }

            period := 2 * dot

            for at := start - (start - origin) % period; at < end; at += period {
                part := clipped

                if horizontal {
                    part.Min.X, part.Max.X = at, min(at + dot, end)
                } else {
                    part.Min.Y, part.Max.Y = at, min(at + dot, end)
                }

                draw.Draw(target, part, ink, image.Point{}, draw.Src)
            }

            continue
        }

        draw.Draw(target, bounds, ink, image.Point{}, draw.Src)
    }

    for _, path := range paths {
        path.paint(dst, dpi)
    }

    if v.scroll != nil {
        v.scroll.paintControls(dst, dpi)
    }

    for _, mark := range v.scrollGrip(dpi) {
        bounds := image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H)

        draw.Draw(dst, bounds, image.NewUniform(rasterColor(mark.RGB)), image.Point{}, draw.Src)
    }
}

// arrowMask holds the resized logical ink bands relative to a retained
// arrow origin. Fragments share this immutable geometry across clips.
type arrowMask [systemArrowHeight]image.Rectangle

// arrowBand maps one scan line of the original vertical arrow into
// logical destination pels. An enlarged one-bit bitmap replicates its
// source samples. A reduced bitmap can omit a scan line entirely.
func (m Mark) arrowBand(row int) image.Rectangle {
    if m.arrowRows != nil {
        return m.arrowRows[row].Add(image.Pt(m.X, m.Y))
    }

    inset := row

    if m.arrow == arrowUp {
        inset = systemArrowHeight - row - 1
    }

    y := m.Y + row

    return image.Rect(m.X + inset, y, m.X + m.W - inset, y + 1)
}

// paintArrow preserves the one-bit source mask in logical pels. Higher
// display densities use the full triangle before device clipping.
func (m Mark) paintArrow(dst *image.RGBA, dpi int) {
    if dpi != logicalDPI || m.arrow == arrowLeft || m.arrow == arrowRight {
        path := controlPath{rgb: m.RGB, points: m.Triangle()}

        path.paint(dst, dpi)

        return
    }

    ink := image.NewUniform(rasterColor(m.RGB))

    for row := range systemArrowHeight {
        strip := m.arrowBand(row)

        if m.stipple != solidArrow {
            const pitch = 2 // Every other pel of the black system bitmap.

            start := strip.Min.X

            if m.stipple == oddArrow {
                start++
            }

            for x := start; x < strip.Max.X; x += pitch {
                dst.SetRGBA(x, strip.Min.Y, rasterColor(pmColor(clrBlack)))
            }

            continue
        }

        draw.Draw(dst, strip, ink, image.Point{}, draw.Src)
    }
}

// fallbackArrow identifies a clip or resized mask that cannot use
// the plain triangle accepted by the native and browser fallback painters.
func (m Mark) fallbackArrow() bool {
    return m.arrow == arrowDown && (!m.clip.Empty() || m.arrowRows != nil) && m.stipple == solidArrow
}

// appendFallbackMarks emits only the visible portions of clipped bitmap
// arrows. At most one opaque rectangle is needed per source scan line.
func appendFallbackMarks(dst, marks []Mark) []Mark {
    for _, mark := range marks {
        if !mark.fallbackArrow() {
            dst = append(dst, mark)

            continue
        }

        for row := range systemArrowHeight {
            part := mark.arrowBand(row).Intersect(mark.visibleBounds())

            if !part.Empty() {
                dst = append(dst, Mark{
                    X:   part.Min.X,
                    Y:   part.Min.Y,
                    W:   part.Dx(),
                    H:   part.Dy(),
                    RGB: mark.RGB,
                })
            }
        }
    }

    return dst
}

// ControlMarks flattens paths into logical scan lines when the full control
// layer exceeds the host allocation limit. Check marks, tabs, radio buttons
// and spin arrows retain their original order relative to solid fills.
func (v *ClientView) ControlMarks() []Mark {
    if len(v.paths) == 0 && !slices.ContainsFunc(v.Marks, Mark.fallbackArrow) {
        return v.Marks
    }

    clip := image.Rect(0, 0, v.Width, v.Height)
    out := make([]Mark, 0, len(v.Marks))
    first := 0

    for _, path := range v.paths {
        out = appendFallbackMarks(out, v.Marks[first:path.before])
        first = path.before

        bounds := path.bounds(logicalDPI).Intersect(clip)

        if bounds.Empty() || bounds.Dx() > maxControlPixels / bounds.Dy() {
            continue
        }

        mask := image.NewRGBA(bounds)

        path.paint(mask, logicalDPI)

        for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
            for x := bounds.Min.X; x < bounds.Max.X; {
                const coverage = 64 // Retain at least one quarter of a fallback pel.

                pixel := mask.RGBAAt(x, y)

                if pixel.A < coverage {
                    x++

                    continue
                }

                left := x

                for x < bounds.Max.X && mask.RGBAAt(x, y) == pixel {
                    x++
                }

                //the fallback accepts opaque ink, so remove premultiplied coverage
                ink := color.NRGBAModel.Convert(pixel).(color.NRGBA)
                ink.A = math.MaxUint8

                out = append(out, Mark{X: left, Y: y, W: x - left, H: 1, RGB: packedRGB(ink)})
            }
        }
    }

    return appendFallbackMarks(out, v.Marks[first:])
}

// bounds includes the partially covered edge pixels of a scaled outline.
func (path controlPath) bounds(dpi int) image.Rectangle {
    scale := float64(dpi) / logicalDPI

    var bounds image.Rectangle

    for _, pt := range path.points {
        x := int(math.Floor(float64(pt.X) * scale))
        y := int(math.Floor(float64(pt.Y) * scale))
        bounds = bounds.Union(image.Rect(x, y, x + 2, y + 2))
    }

    return bounds
}

// paint keeps the vector rasterizer's coordinate origin fixed when a
// clipped repaint or a band boundary cuts a path. Translating and clipping
// a curve before rasterization can change its antialiasing by one shade.
func (path controlPath) paint(dst *image.RGBA, dpi int) {
    bounds := path.bounds(dpi)
    clip := bounds.Intersect(dst.Bounds())

    if r := path.clip; !r.Empty() {
        clip = clip.Intersect(image.Rect(
            textPixel(r.Min.X, dpi),
            textPixel(r.Min.Y, dpi),
            textPixel(r.Max.X, dpi),
            textPixel(r.Max.Y, dpi),
        ))
    }

    if clip.Empty() {
        return
    }

    if clip == bounds || bounds.Dx() > maxControlPixels / bounds.Dy() {
        path.paintOutline(dst, clip, dpi)

        return
    }

    //preserve the existing colors under partially transparent edges
    scratch := image.NewRGBA(bounds)

    draw.Draw(scratch, clip, dst, clip.Min, draw.Src)
    path.paintOutline(scratch, bounds, dpi)
    draw.Draw(dst, clip, scratch, clip.Min, draw.Src)
}

// paintOutline rasterizes a shape inside a bounded physical rectangle.
func (path controlPath) paintOutline(dst *image.RGBA, bounds image.Rectangle, dpi int) {
    scale := float32(dpi) / logicalDPI

    if path.choice != nil {
        path.choice.draw(dst, bounds, path.points[0], path.points[1], dpi)

        return
    }

    if path.caption != nil {
        path.caption.draw(dst, bounds, path.points[0], path.points[1], dpi)

        return
    }

    pen := vector.NewRasterizer(bounds.Dx(), bounds.Dy())

    if path.arc != 0 {
        path.roundButton(pen, scale, bounds.Min)
    } else {
        for i, pt := range path.points {
            x := float32(pt.X) * scale - float32(bounds.Min.X)
            y := float32(pt.Y) * scale - float32(bounds.Min.Y)

            if i == 0 {
                pen.MoveTo(x, y)
            } else {
                pen.LineTo(x, y)
            }
        }
    }

    pen.ClosePath()
    pen.Draw(dst, bounds, image.NewUniform(rasterColor(path.rgb)), image.Point{})
}

// Circle parts used by GPI disks and the opposing PM radio highlights.
const (
    leadingArc = iota + 1
    trailingArc
    filledDisk
)

// roundButton traces a circular fill relative to a clipped destination.
func (path controlPath) roundButton(pen *vector.Rasterizer, scale float32, origin image.Point) {
    a, b := path.points[0], path.points[1]
    cx := float32(a.X + b.X) * scale / 2 - float32(origin.X)
    cy := float32(a.Y + b.Y) * scale / 2 - float32(origin.Y)
    radius := float32(b.X - a.X) * scale / 2

    traceCircle(pen, cx, cy, radius, 0, path.arc)
}

// traceCircle traces a filled disk or a half ring using device coordinates.
// The rim changes color on the diagonal between the two light sources.
func traceCircle(pen *vector.Rasterizer, cx, cy, radius, inner float32, part int) {
    const (
        steps    = 64 // Keep chords below a physical pixel on a 200 percent radio rim.
        diagonal = steps / 8
        half     = steps / 2
    )

    start, end := 0, steps

    switch part {
        case leadingArc:
            start = half - diagonal
            end = start + half

        case trailingArc:
            start = steps - diagonal
            end = start + half
    }

    //round both radius products before center translation to prevent fused ARM64 arithmetic
    for i := start; i <= end; i++ {
        y, x := math.Sincos(float64(i) * 2 * math.Pi / steps)
        dx, dy := float32(float32(x) * radius), float32(float32(y) * radius)

        if i == start {
            pen.MoveTo(cx + dx, cy + dy)
        } else {
            pen.LineTo(cx + dx, cy + dy)
        }
    }

    if part == filledDisk {
        return
    }

    for i := end; i >= start; i-- {
        y, x := math.Sincos(float64(i) * 2 * math.Pi / steps)
        dx, dy := float32(float32(x) * inner), float32(float32(y) * inner)

        pen.LineTo(cx + dx, cy + dy)
    }
}
