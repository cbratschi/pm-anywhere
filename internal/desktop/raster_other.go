//go:build !darwin || !cgo

package desktop

import "image"

// rasterCache has no native backing when Tk reports device pixels directly.
type rasterCache struct{}

// rasterDPI renders at least one device pixel per PM pel. A desktop
// surface larger than the work area is reduced during the final copy.
func rasterDPI(dpi int) int {
    return max(logicalDPI, dpi)
}

// rasterDPIFor needs no separate backing scale on a pixel-based Tk host.
func rasterDPIFor(window string, dpi int) int {
    return rasterDPI(dpi)
}

// upload selects the portable photo path.
func (*rasterCache) upload(string, *image.RGBA, image.Point) bool {
    return false
}

// backingSize returns zero because the Tk photo holds the device pixels.
func (rasterCache) backingSize(string) image.Point {
    return image.Point{}
}

// keep leaves a reusable Tk photo unchanged.
func (rasterCache) keep(string) {}

// discard is a no-op for a Tk-managed image.
func (rasterCache) discard(string) {}

// finish leaves Tk in charge of the current frame.
func (rasterCache) finish() {}

// close has no AppKit resources to release.
func (rasterCache) close() {}
