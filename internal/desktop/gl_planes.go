package desktop

import (
    "image"
    "os"
    "runtime"

    pm "pmanywhere/runtime"
)

// glPlanes keeps the original low-resolution guest raster and device-size
// glyph strips as independent native layers. No full-client CPU resampling.
type glPlanes struct {
    base   bitmapLayer
    text   []glTextPlane
    active bool
}

// glTextPlane caches the raster for one text strip and the key that identifies it.
type glTextPlane struct {
    key stripKey
    art *image.RGBA
}

// close detaches the native layers and releases the cached text strips.
func (p *glPlanes) close() {
    p.base.close()

    *p = glPlanes{}
}

// present draws the guest frame and its text at the requested client size.
// It returns false when the caller must use the Tk rendering path.
func (p *glPlanes) present(
    w *window,
    client *pm.ClientView,
    frame *image.RGBA,
    size image.Point,
) bool {
    const maxTextPlanes = 64 // Bound native layers independently of the glyph pixel budget.

    //enable native layers only for explicit tests and keep composite controls,
    //popup clients and all pointer events on the Tk path
    if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" ||
        os.Getenv("PMANYWHERE_GL_PLANES") != "1" ||
        len(client.Icons) != 0 || len(client.Runs) > maxTextPlanes || w.guest.Context != nil || w.guest.Modal() ||
        w.guest.DisplayDrawing() != nil {
        return false
    }

    if !p.base.present(frame, 0, 0, size.X, size.Y, false, true) {
        p.close()

        return false
    }

    n, budget := 0, pm.TextPixelBudget
    dpi := rasterDPI(w.dpi)

    for _, r := range client.Runs {
        run, ok := r.Strip(dpi, &budget)

        if !ok {
            continue
        }

        key, anchor := placeStrip(run, r.Left(), r.Y, w.dpi)

        if key.points.X <= 0 || key.points.Y <= 0 {
            continue
        }

        if n == len(p.text) {
            p.text = append(p.text, glTextPlane{})
        }

        plane := &p.text[n]

        changed := plane.key != key || plane.art == nil

        if changed {
            plane.key = key
            plane.art = key.raster(&w.painter)
        }

        if !p.base.overlay(n, plane.art, changed, anchor.X, anchor.Y, key.points.X, key.points.Y) {
            p.close()

            return false
        }

        n++
    }

    p.base.trimOverlays(n)

    clear(p.text[n:])

    p.text = p.text[:n]
    p.active = true

    return true
}
