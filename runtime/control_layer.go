package pm

import (
    "image"
    "image/draw"
    "math"
    "slices"

    xdraw "golang.org/x/image/draw"
    "golang.org/x/image/vector"
)

// controlPath records a filled outline at its position in the PM paint order.
// Coordinates remain in logical client pixels until a host requests a layer.
type controlPath struct {
    before int
    rgb    int
    points []image.Point
    arc    int // Zero for polygons, 1 and 2 for the rim halves, 3 for a filled dot.
}

// polygon inserts a closed control outline before the next solid fill.
func (v *ClientView) polygon(rgb int, points ...image.Point) {
    v.paths = append(v.paths, controlPath{
        before: len(v.Marks),
        rgb:    rgb,
        points: points,
    })
}

// ControlLayer renders dialog shapes and retained images at the host density.
// A nil result keeps the inexpensive rectangle path for simple clients.
// The allocation limit also applies to unusually large guest templates.
func (v *ClientView) ControlLayer(dpi int) *image.RGBA {
    if dpi < logicalDPI || dpi > maxControlDPI ||
        len(v.paths) == 0 && !slices.ContainsFunc(v.Marks, func(mark Mark) bool { return mark.pixels != nil }) {
        return nil
    }

    w := (v.Width * dpi + logicalDPI / 2) / logicalDPI
    h := (v.Height * dpi + logicalDPI / 2) / logicalDPI

    if w < 1 || h < 1 || w > maxSurfaceAxis || h > maxSurfaceAxis || w * h > maxControlPixels {
        return nil
    }

    layer := image.NewRGBA(image.Rect(0, 0, w, h))

    v.paintControls(layer, dpi)

    return layer
}

// TrackingStrip paints only the inverted edge over the underlying client.
// Its bounds preserve the device origin for clipped vector and text output.
// Invalid sizes return nil just as they do for a full control layer.
func (v *ClientView) TrackingStrip(edge Mark, dpi int) *image.RGBA {
    if dpi < logicalDPI || dpi > maxControlDPI {
        return nil
    }

    px := func(n int) int {
        return (n * dpi + logicalDPI / 2) / logicalDPI
    }
    bounds := image.Rect(px(edge.X), px(edge.Y), px(edge.X + edge.W), px(edge.Y + edge.H))

    if bounds.Empty() || bounds.Dx() > maxSurfaceAxis || bounds.Dy() > maxSurfaceAxis ||
        bounds.Dx() > maxControlPixels / bounds.Dy() {
        return nil
    }

    layer := image.NewRGBA(bounds)

    v.PaintAtDPI(layer, dpi)

    return layer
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

        if mark.pixels != nil {
            bounds := image.Rect(px(mark.X), px(mark.Y), px(mark.X + mark.W), px(mark.Y + mark.H))

            xdraw.ApproxBiLinear.Scale(dst, bounds, mark.pixels, mark.pixels.Bounds(), draw.Src, nil)

            continue
        }

        if mark.arrow != noArrow {
            path := controlPath{rgb: mark.RGB, points: mark.Triangle()}

            path.paint(dst, dpi)

            continue
        }

        if mark.Disk {
            path := controlPath{
                rgb:    mark.RGB,
                points: []image.Point{image.Pt(mark.X, mark.Y), image.Pt(mark.X + mark.W, mark.Y + mark.H)},
                arc:    filledDisk,
            }

            path.paint(dst, dpi)

            continue
        }

        const hairline = 1 // A one-pel PM rule has uniform weight at every origin.

        bounds := image.Rect(px(mark.X), px(mark.Y), px(mark.X + mark.W), px(mark.Y + mark.H))

        if mark.W == hairline {
            bounds.Max.X = bounds.Min.X + px(hairline)
        }

        if mark.H == hairline {
            bounds.Max.Y = bounds.Min.Y + px(hairline)
        }

        ink := image.NewUniform(rasterColor(mark.RGB))

        if mark.Dotted {
            //keep the PM dash and gap the same width at fractional scales
            dot := px(hairline)
            clipped := bounds.Intersect(dst.Bounds())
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

                draw.Draw(dst, part, ink, image.Point{}, draw.Src)
            }

            continue
        }

        draw.Draw(dst, bounds, ink, image.Point{}, draw.Src)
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

// ControlMarks flattens paths into logical scan lines when the full control
// layer exceeds the host allocation limit. Check marks, tabs, radio buttons
// and spin arrows retain their original order relative to solid fills.
func (v *ClientView) ControlMarks() []Mark {
    if len(v.paths) == 0 {
        return v.Marks
    }

    clip := image.Rect(0, 0, v.Width, v.Height)
    out := make([]Mark, 0, len(v.Marks))
    first := 0

    for _, path := range v.paths {
        out = append(out, v.Marks[first:path.before]...)
        first = path.before

        bounds := path.bounds(96).Intersect(clip)

        if bounds.Empty() || bounds.Dx() > maxControlPixels / bounds.Dy() {
            continue
        }

        mask := image.NewRGBA(bounds)

        path.paint(mask, 96)

        for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
            for x := bounds.Min.X; x < bounds.Max.X; {
                if mask.RGBAAt(x, y).A < 64 {
                    x++

                    continue
                }

                left := x

                for x < bounds.Max.X && mask.RGBAAt(x, y).A >= 64 {
                    x++
                }

                out = append(out, Mark{X: left, Y: y, W: x - left, H: 1, RGB: path.rgb})
            }
        }
    }

    return append(out, v.Marks[first:]...)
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

// paint limits temporary coverage masks to the visible bounds of one outline.
func (path controlPath) paint(dst *image.RGBA, dpi int) {
    scale := float32(dpi) / 96
    bounds := path.bounds(dpi).Intersect(dst.Bounds())

    if bounds.Empty() {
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

// filledDisk selects the complete circular fill in a rounded control path.
const filledDisk = 3

// radio draws a recessed circular rim and an optional selection dot.
func (v *ClientView) radio(x, y, side, ink int, selected bool) {
    center := image.Pt(x + side / 2, y + side / 2)
    bounds := []image.Point{image.Pt(x, y), image.Pt(x + side, y + side)}

    v.paths = append(v.paths,
        controlPath{before: len(v.Marks), rgb: 0x808080, points: bounds, arc: 1},
        controlPath{before: len(v.Marks), rgb: 0xffffff, points: bounds, arc: 2},
    )

    if selected {
        v.paths = append(v.paths, controlPath{
            before: len(v.Marks),
            rgb:    ink,
            points: []image.Point{center.Sub(image.Pt(3, 3)), center.Add(image.Pt(3, 3))},
            arc:    filledDisk,
        })
    }
}

// roundButton traces two opposing half rings or one filled disk. Subpixel
// vertices keep the highlight continuous even at fractional host scales.
func (path controlPath) roundButton(pen *vector.Rasterizer, scale float32, origin image.Point) {
    const steps = 24

    a, b := path.points[0], path.points[1]
    cx := float32(a.X + b.X) * scale / 2 - float32(origin.X)
    cy := float32(a.Y + b.Y) * scale / 2 - float32(origin.Y)
    radius := float32(b.X - a.X) * scale / 2
    start, end := 0, steps

    switch path.arc {
        case 1:
            start, end = 9, 21

        case 2:
            start, end = 21, 33
    }

    for i := start; i <= end; i++ {
        y, x := math.Sincos(float64(i) * 2 * math.Pi / steps)
        dx, dy := float32(x) * radius, float32(y) * radius

        if i == start {
            pen.MoveTo(cx + dx, cy + dy)
        } else {
            pen.LineTo(cx + dx, cy + dy)
        }
    }

    if path.arc == filledDisk {
        return
    }

    for i := end; i >= start; i-- {
        y, x := math.Sincos(float64(i) * 2 * math.Pi / steps)

        pen.LineTo(cx + float32(x) * (radius - scale), cy + float32(y) * (radius - scale))
    }
}
