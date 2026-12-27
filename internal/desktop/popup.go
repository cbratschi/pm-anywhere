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
    marks         []pm.Mark
    runs          []pm.TextRun
    icons         []pm.IconRun
}

// paintPopup updates one guest menu in a single Tk photo transfer. Oversized
// windows use the normal clipped canvas operations to bound bitmap allocation.
func (w *window) paintPopup(depth int, name string, layer *pm.PopupView) bool {
    if len(w.popups) == depth {
        w.popups = append(w.popups, popupImage{})
    }

    cache := &w.popups[depth]
    width, height := pixels(layer.W, w.dpi), pixels(layer.H, w.dpi)

    if width < 1 || height < 1 || width * height > 4 << 20 {
        *cache = popupImage{}

        return false
    }

    if cache.width == width &&
        cache.height == height &&
        cache.dpi == w.dpi &&
        slices.Equal(cache.marks, layer.Marks) &&
        slices.Equal(cache.runs, layer.Runs) &&
        slices.Equal(cache.icons, layer.Icons) {
        return true
    }

    surface := image.NewRGBA(image.Rect(0, 0, width, height))
    view := pm.ClientView{
        Width:  layer.W,
        Height: layer.H,
        Marks:  layer.Marks,
        Runs:   layer.Runs,
    }

    view.PaintAtDPI(surface, w.dpi)

    for _, icon := range layer.Icons {
        art := w.guest.Image.PointerIcon(icon)
        dx, dy := pixels(icon.W, w.dpi), pixels(icon.H, w.dpi)

        if art == nil || dx <= 0 || dy <= 0 || dx > width || dy > height {
            continue
        }

        scaled := resample(art, dx, dy)
        origin := image.Pt(pixels(icon.X, w.dpi), pixels(icon.Y, w.dpi))
        area := image.Rectangle{Min: origin, Max: origin.Add(scaled.Bounds().Size())}

        draw.Draw(surface, area, scaled, scaled.Bounds().Min, draw.Over)
    }

    call("paintPopup", name, photo(surface))

    cache.width, cache.height, cache.dpi = width, height, w.dpi
    cache.marks = append(cache.marks[:0], layer.Marks...)
    cache.runs = append(cache.runs[:0], layer.Runs...)
    cache.icons = append(cache.icons[:0], layer.Icons...)

    return true
}
