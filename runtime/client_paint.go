package pm

import (
    "image"
    "image/draw"
    "iter"

    xdraw "golang.org/x/image/draw"

    "pmanywhere/internal/pmfont"
)

// PaintAtDPI replays the visible client into the supplied device bounds.
// A partial repaint retains the origin, clipping and letter spacing of the
// complete client. Scrollbar children cover the drawing beneath them.
func (v *ClientView) PaintAtDPI(screen *image.RGBA, dpi int) {
    dpi = min(maxControlDPI, max(logicalDPI, dpi))
    bounds := screen.Rect.Intersect(v.deviceClient(dpi))

    if bounds.Empty() {
        return
    }

    target := screen

    if bounds != screen.Rect {
        target = screen.SubImage(bounds).(*image.RGBA)
    }

    v.paintClient(target, dpi)

    if len(v.Outline) != 0 {
        for layer := range v.inverseLayers(dpi, bounds, target) {
            draw.Draw(target, layer.Rect, layer, layer.Rect.Min, draw.Over)
        }
    }

    v.paintScrollImages(target, dpi)
}

// deviceClient returns the physical extent of the logical drawing surface.
func (v *ClientView) deviceClient(dpi int) image.Rectangle {
    if v.Width <= 0 || v.Width > maxSurfaceAxis || v.Height <= 0 || v.Height > maxSurfaceAxis {
        return image.Rectangle{}
    }

    return image.Rect(0, 0, textPixel(v.Width, dpi), textPixel(v.Height, dpi))
}

// paintClient draws the same ordered GPI layers under a transient tracking
// border as in a saved window. Keep the full glyph and icon origins when
// a thin strip cuts through part of a word or a bitmap.
func (v *ClientView) paintClient(dst *image.RGBA, dpi int) {
    face := v.face

    if face == 0 {
        face = warpControlFace
    }

    fillRGBA(dst, dst.Rect, rasterColor(face))
    v.paintControls(dst, dpi)

    if picture := v.Picture; picture != nil && picture.Image != nil {
        bounds := scaledImage(picture.X, picture.Y, picture.W, picture.H, dpi)

        xdraw.ApproxBiLinear.Scale(dst, bounds, picture.Image, picture.Image.Bounds(), draw.Over, nil)
    }

    for _, icon := range v.Icons {
        bounds := scaledImage(icon.X, icon.Y, icon.W, icon.H, dpi)

        if !bounds.Overlaps(dst.Rect) || v.iconSource == nil && icon.artwork == nil {
            continue
        }

        if art := v.iconSource.PointerIcon(icon); art != nil {
            xdraw.ApproxBiLinear.Scale(dst, bounds, art, art.Bounds(), draw.Over, nil)
        }
    }

    var painter pmfont.Painter

    budget := TextPixelBudget

    for _, run := range v.Runs {
        strip, ok := run.Strip(dpi, &budget)

        if !ok {
            continue
        }

        bounds := scaledImage(run.Left(), run.Y, strip.Size.X, strip.Size.Y, dpi)

        if !bounds.Overlaps(dst.Rect) {
            continue
        }

        glyphs := strip.Draw(&painter)

        draw.Draw(dst, glyphs.Rect.Add(bounds.Min), glyphs, glyphs.Rect.Min, draw.Over)
    }
}

// scaledImage rounds the logical origin independently of the raster size.
// It preserves glyph advances and supports off-screen or negative origins.
func scaledImage(x, y, width, height, dpi int) image.Rectangle {
    origin := image.Pt(textPixel(x, dpi), textPixel(y, dpi))
    size := image.Pt(textPixel(width, dpi), textPixel(height, dpi))

    return image.Rectangle{Min: origin, Max: origin.Add(size)}
}

// InversionLayers yields device-aligned images of inverted client pixels.
// Both hosts place them at the returned absolute bounds. Untouched pixels
// stay transparent, including gaps between disjoint clipping rectangles.
func (v *ClientView) InversionLayers(dpi int) iter.Seq[*image.RGBA] {
    return v.inverseLayers(dpi, v.deviceClient(dpi), nil)
}

// inverseBands keeps a tracking rectangle proportional to its perimeter.
// Two separately rounded edges can share a device pixel. Give that pixel
// to the first edge, so a second band never samples an inverted source.
// More complex retained regions share a bounded replay of the whole area.
func (v *ClientView) inverseBands(dpi int, bounds image.Rectangle) iter.Seq[image.Rectangle] {
    const sides = 4 // One ordinary WinDrawBorder outline.

    return func(yield func(image.Rectangle) bool) {
        var parts []image.Rectangle

        if len(v.Outline) <= sides {
            for _, edge := range v.Outline {
                area := edge.deviceRect(dpi).Intersect(bounds)

                if area.Empty() {
                    continue
                }

                next, ok := subtractRegion([]image.Rectangle{area}, parts)

                if !ok || len(parts) + len(next) > sides {
                    parts = nil

                    break
                }

                parts = append(parts, next...)
            }
        }

        if len(parts) == 0 {
            parts = []image.Rectangle{bounds}
        }

        for _, rect := range parts {
            rows := maxControlPixels / rect.Dx()

            for start := rect.Min.Y; start < rect.Max.Y; start += rows {
                band := rect
                band.Min.Y = start
                band.Max.Y = min(rect.Max.Y, start + rows)

                if !yield(band) {
                    return
                }
            }
        }
    }
}

// inverseLayers uses the already painted client for snapshots and replays
// only the affected area for a host with separate text and bitmap layers.
// Read from an unmodified source so coincident device edges invert once.
func (v *ClientView) inverseLayers(dpi int, clip image.Rectangle, source *image.RGBA) iter.Seq[*image.RGBA] {
    return func(yield func(*image.RGBA) bool) {
        if len(v.Outline) == 0 || clip.Empty() || dpi < logicalDPI || dpi > maxControlDPI {
            return
        }

        var bounds image.Rectangle

        for _, edge := range v.Outline {
            bounds = bounds.Union(edge.deviceRect(dpi).Intersect(clip))
        }

        if bounds.Empty() || bounds.Dx() > maxSurfaceAxis || bounds.Dy() > maxSurfaceAxis ||
            bounds.Dx() > maxSurfacePixels / bounds.Dy() {
            return
        }

        for band := range v.inverseBands(dpi, bounds) {
            base := source

            if base == nil {
                base = image.NewRGBA(band)

                v.paintClient(base, dpi)
            }

            layer := image.NewRGBA(band)

            for _, edge := range v.Outline {
                area := band.Intersect(edge.deviceRect(dpi))

                for y := area.Min.Y; y < area.Max.Y; y++ {
                    for x := area.Min.X; x < area.Max.X; x++ {
                        pixel := base.RGBAAt(x, y)
                        pixel.R, pixel.G, pixel.B = pixel.A - pixel.R, pixel.A - pixel.G, pixel.A - pixel.B

                        layer.SetRGBA(x, y, pixel)
                    }
                }
            }

            if !yield(layer) {
                return
            }
        }
    }
}
