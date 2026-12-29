package desktop

import "image"

// clientCursor retains only the last immutable guest selection for a Tk
// interpreter. The hotspot and image use the same top-left coordinates.
type clientCursor struct {
    pixels  *image.RGBA
    hotspot image.Point
    native  nativePointer
}

// prepare selects the guest's own colors and hotspot. Hosts without a
// native color cursor use a transparent canvas item over the PM surface.
func (c *clientCursor) prepare(pixels *image.RGBA, hotspot image.Point) string {
    if c.pixels != pixels || c.hotspot != hotspot {
        c.close()

        c.pixels = pixels
        c.hotspot = hotspot
        c.native = newPointer(pixels, hotspot)

        if c.native == nil {
            call("image", "create", "photo", "pmPointer", "-data", photo(pixels), "-format", "png")
        }
    }

    if c.native != nil {
        return "native"
    }

    return "bitmap"
}

// show updates the hardware cursor only when the managed surface owns it.
func (c *clientCursor) show(active bool) {
    if c.native != nil {
        c.native.selectCursor(active)
    }
}

// close releases native resources before the interpreter switches sessions.
// Tk owns the portable photo and reuses its name on the next selection.
func (c *clientCursor) close() {
    if c.native != nil {
        c.native.release()
    }

    *c = clientCursor{}
}

// nativePointer owns a system cursor which can track the mouse outside
// the painted bounds. Tk continues to dispatch every input event.
type nativePointer interface {
    selectCursor(active bool)
    release()
}
