package pm

import (
    "image"
    "image/draw"
)

// scrollChild captures a laid-out WC_SCROLLBAR before its host DPI is known.
// Horizontal and vertical instances use the same vertical paint coordinates.
type scrollChild struct {
    bar        verticalBar
    face       int
    horizontal bool
    box        ControlBox        // Full PM rectangle, independent of clipping.
    visible    []image.Rectangle // Exposed pieces in client pels. Nil means the whole bar.
}

// ScrollImage pairs the physical raster of a child bar with its logical
// bounds. The image origin is local, even for a nested or scrolled child.
type ScrollImage struct {
    ControlBox
    Image *image.RGBA
}

// addScroll retains the same bounds for painting, dragging and repeating.
func (v *ClientView) addScroll(target scrollTarget, face int) {
    v.addScrollChild(scrollChild{
        box:        target.bounds,
        bar:        target.bar,
        face:       face,
        horizontal: target.message == wmHScroll,
    })
}

// addScrollChild projects the hit area of a child without changing its
// original slider range, grab offset or device-pixel paint origin.
func (v *ClientView) addScrollChild(child scrollChild) {
    if child.visible == nil {
        v.ScrollControls = append(v.ScrollControls, child.box)
    } else {
        if len(child.visible) == 0 {
            return
        }

        for _, part := range child.visible {
            v.ScrollControls = append(v.ScrollControls, child.box.withBounds(part))
        }
    }

    v.ScrollDelay = max(v.ScrollDelay, child.bar.delay)
    v.scrollChildren = append(v.scrollChildren, child)
}

// ScrollImages rasterizes the visible child and lower frame scrollbars
// separately from the document, above text and icons. The aggregate pixel
// budget bounds allocation even when many guest windows overlap.
func (v *ClientView) ScrollImages(dpi int) []ScrollImage {
    if dpi < logicalDPI || dpi > maxControlDPI {
        return nil
    }

    var layers []ScrollImage

    budget := maxControlPixels

    for _, child := range v.scrollChildren {
        box := child.box

        if box.X >= v.Width || box.Y >= v.Height || box.X + box.W <= 0 || box.Y + box.H <= 0 {
            continue
        }

        layer := child.image(dpi, budget)

        if layer == nil {
            continue
        }

        budget -= layer.Rect.Dx() * layer.Rect.Dy()

        if child.visible != nil {
            layer = child.clipImage(layer, dpi)
        }

        layers = append(layers, ScrollImage{ControlBox: box, Image: layer})
    }

    return layers
}

// clipImage keeps the same device pixels as an unobscured bar. Expose
// only the fragments inside the client clip, preserving both arrow tips.
func (child scrollChild) clipImage(src *image.RGBA, dpi int) *image.RGBA {
    layer := image.NewRGBA(src.Bounds())
    origin := image.Pt(textPixel(child.box.X, dpi), textPixel(child.box.Y, dpi))

    for _, part := range child.visible {
        area := image.Rect(
            textPixel(part.Min.X, dpi), textPixel(part.Min.Y, dpi),
            textPixel(part.Max.X, dpi), textPixel(part.Max.Y, dpi),
        ).Sub(origin)

        draw.Draw(layer, area, src, area.Min, draw.Src)
    }

    return layer
}

// image reuses the frame painter and projects horizontal bars by exchanging
// device axes. This preserves the exact arrow coverage and grip pitch.
func (child scrollChild) image(dpi, budget int) *image.RGBA {
    bar := child.bar
    width := (bar.width * dpi + logicalDPI / 2) / logicalDPI
    height := (bar.height * dpi + logicalDPI / 2) / logicalDPI

    if width <= 0 || height <= 0 || width > budget / height {
        return nil
    }

    v := ClientView{Width: bar.width, Height: bar.height}
    layer := image.NewRGBA(image.Rect(0, 0, width, height))

    v.drawFrameBar(bar, child.face)
    v.paintControls(layer, dpi)

    if !child.horizontal {
        return layer
    }

    horizontal := image.NewRGBA(image.Rect(0, 0, height, width))

    for y := range height {
        for x := range width {
            horizontal.SetRGBA(y, x, layer.RGBAAt(x, y))
        }
    }

    return horizontal
}

// paintScrollImages places the same child rasters on a retained client or a
// headless screenshot as on an interactive frame.
func (v *ClientView) paintScrollImages(dst *image.RGBA, dpi int) {
    for _, child := range v.ScrollImages(dpi) {
        x := (child.X * dpi + logicalDPI / 2) / logicalDPI
        y := (child.Y * dpi + logicalDPI / 2) / logicalDPI
        bounds := child.Image.Bounds().Add(image.Pt(x, y))

        draw.Draw(dst, bounds, child.Image, image.Point{}, draw.Over)
    }
}
