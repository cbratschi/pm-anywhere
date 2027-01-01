package pm

import (
    "image"
    "image/color"
    "image/draw"
    "math"
)

// buttonBitmapKey distinguishes identically numbered resources in the same
// presentation, including a client and a dialog loaded from a separate DLL.
type buttonBitmapKey struct {
    source *Image
    id     int
}

// buttonBitmapCache shares decoded immutable surfaces within one presentation.
type buttonBitmapCache map[buttonBitmapKey]*image.RGBA

// buttonBitmap resolves the currently requested bitmap from the module that
// created the control, including after a later WinSetWindowText call.
func (p *Presentation) buttonBitmap(h, id int) *image.RGBA {
    if c := p.controls[h]; c != nil {
        return p.buttonImages[buttonBitmapKey{c.bitmapSource, id}]
    }

    return nil
}

// loadButtonBitmap retains the BS_BITMAP resource for a push button.
// The bounded table belongs to the presentation so a suspended guest can
// still supply immutable images to the host. A BS_USERBUTTON can use this
// fallback when an owner has painted only its background.
func (p *Presentation) loadButtonBitmap(h int, im *Image) {
    c := p.controls[h]

    if c == nil || c.Class != wcButton {
        return
    }

    if c.bitmapSource == nil {
        c.bitmapSource = im
    }

    if c.bitmapSource == nil || !c.pushButton() || c.Style & bsBitmap == 0 {
        return
    }

    var button Button

    button.setCaption(c.Style, p.titles[h])

    p.controlBitmap(c.bitmapSource, button.Resource)
}

// controlBitmap decodes RT_BITMAP once per module and resource ID for
// SS_BITMAP and BS_BITMAP. Both controls share the presentation budget.
func (p *Presentation) controlBitmap(module *Image, resource int) *image.RGBA {
    key := buttonBitmapKey{module, resource}

    if module == nil || key.id == nullHandle || p.buttonImages[key] != nil || len(p.buttonImages) >= maxBitmaps {
        return p.buttonImages[key]
    }

    source := key.source.ButtonIcon(key.id)

    if source == nil {
        return nil
    }

    bounds := source.Bounds()
    pixels := bounds.Dx() * bounds.Dy()

    for _, bitmap := range p.buttonImages {
        pixels += bitmap.Rect.Dx() * bitmap.Rect.Dy()
    }

    if pixels > maxPicturePixels {
        return nil
    }

    bitmap, ok := source.(*image.RGBA)

    if !ok {
        bitmap = image.NewRGBA(bounds)

        draw.Draw(bitmap, bounds, source, bounds.Min, draw.Src)
    }

    if p.buttonImages == nil {
        p.buttonImages = make(buttonBitmapCache)
    }

    p.buttonImages[key] = bitmap

    return bitmap
}

// DisabledButtonIcon applies the shared grayscale and opacity treatment
// to a fallback resource without changing its original mask. BN_PAINT
// surfaces already reflect the owner's response to BDS_DISABLED.
func DisabledButtonIcon(src image.Image) image.Image {
    const (
        opacity = 45 // Percent of the original alpha used by both adapters.
        whole   = 100
    )

    if src == nil {
        return nil
    }

    bounds := src.Bounds()
    dst := image.NewNRGBA(bounds)

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        for x := bounds.Min.X; x < bounds.Max.X; x++ {
            pixel := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
            alpha := uint8(int(pixel.A) * opacity / whole)
            pixel.A = math.MaxUint8
            gray := color.GrayModel.Convert(pixel).(color.Gray).Y

            dst.SetNRGBA(x, y, color.NRGBA{R: gray, G: gray, B: gray, A: alpha})
        }
    }

    return dst
}

// drawButtonBitmap centers the resource above the optional BS_TEXT line
// and returns the line's undepressed top. The bitmap can cover the last
// bevel pel. Clip to this inner edge before scaling, never to a neighbor.
func (p *Presentation) drawButtonBitmap(
    v *ClientView,
    c dialogItem,
    bitmap *image.RGBA,
    y, textHeight int,
    pressed bool,
) int {
    inset := pushButtonRim + pushButtonBevel

    if c.Style & bsNoBorder != 0 {
        inset = 0
    }

    size := bitmap.Rect.Size()
    top := y + (c.H - size.Y - textHeight) / 2
    origin := image.Pt(c.X + (c.W - size.X) / 2, top)

    if pressed {
        origin.X++
        origin.Y++
    }

    inner := image.Rect(c.X, y, c.X + c.W, y + c.H).Inset(inset)
    area := image.Rectangle{Min: origin, Max: origin.Add(size)}.Intersect(inner)

    if !area.Empty() {
        source := area.Sub(origin).Add(bitmap.Rect.Min)
        pixels := bitmap.SubImage(source).(*image.RGBA)

        if p.windowDisabled(c.Handle) {
            face := p.buttonMiddle(c.Handle)
            pixels = image.NewRGBA(source)

            fillRGBA(pixels, source, rasterColor(face))
            draw.Draw(pixels, source, DisabledButtonIcon(bitmap), source.Min, draw.Over)
        }

        v.Marks = append(v.Marks, Mark{
            X:      area.Min.X,
            Y:      area.Min.Y,
            W:      area.Dx(),
            H:      area.Dy(),
            pixels: pixels,
        })
    }

    return top + size.Y
}
