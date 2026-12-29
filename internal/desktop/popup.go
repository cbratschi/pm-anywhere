package desktop

import (
    "image"
    "image/draw"
    "slices"

    pm "pmanywhere/runtime"
)

// popupImage identifies the pixels installed on a retained menu canvas.
// Position, focus and timer changes leave its pixels intact.
type popupImage struct {
    width, height int
    dpi           int
    size          image.Point // Logical host size, independent of Retina backing.
    marks         []pm.Mark
    runs          []pm.TextRun
    icons         []pm.IconRun
}

// paintPopup paints one guest desktop child at the display's backing
// resolution. Oversized layers use the regular clipped drawing path.
func (w *window) paintPopup(depth int, name string, layer *pm.PopupView) bool {
    if len(w.popups) == depth {
        w.popups = append(w.popups, popupImage{})
    }

    const maxPopupPixels = 4 << 20 // Bound an RGBA backing store to 16 MiB per layer.

    cache := &w.popups[depth]
    dpi := rasterDPI(w.dpi)
    size := image.Pt(pixels(layer.W, w.dpi), pixels(layer.H, w.dpi))
    width, height := pixels(layer.W, dpi), pixels(layer.H, dpi)

    if width < 1 || height < 1 || width > maxPopupPixels / height || size.X <= 0 || size.Y <= 0 {
        *cache = popupImage{}

        return false
    }

    raster := "popupRaster" + name

    if cache.width == width &&
        cache.height == height &&
        cache.size == size &&
        cache.dpi == dpi &&
        slices.Equal(cache.marks, layer.Marks) &&
        slices.Equal(cache.runs, layer.Runs) &&
        slices.Equal(cache.icons, layer.Icons) {
        w.rasters.keep(raster)

        return true
    }

    surface := image.NewRGBA(image.Rect(0, 0, width, height))
    view := pm.ClientView{
        Width:  layer.W,
        Height: layer.H,
        Marks:  layer.Marks,
        Runs:   layer.Runs,
    }

    view.PaintAtDPI(surface, dpi)

    for _, icon := range layer.Icons {
        art := w.guest.Image.PointerIcon(icon)
        dx, dy := pixels(icon.W, dpi), pixels(icon.H, dpi)

        if art == nil || dx <= 0 || dy <= 0 || dx > width || dy > height {
            continue
        }

        scaled := resample(art, dx, dy)
        origin := image.Pt(pixels(icon.X, dpi), pixels(icon.Y, dpi))
        area := image.Rectangle{Min: origin, Max: origin.Add(scaled.Bounds().Size())}

        draw.Draw(surface, area, scaled, scaled.Bounds().Min, draw.Over)
    }

    if w.rasters.upload(raster, surface, size) {
        call("showPopupImage", name, raster)
    } else {
        call("paintPopup", name, photo(resample(surface, size.X, size.Y)))
    }

    cache.width, cache.height, cache.dpi = width, height, dpi
    cache.size = size
    cache.marks = append(cache.marks[:0], layer.Marks...)
    cache.runs = append(cache.runs[:0], layer.Runs...)
    cache.icons = append(cache.icons[:0], layer.Icons...)

    return true
}
