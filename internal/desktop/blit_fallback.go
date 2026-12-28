//go:build !windows && (!darwin || !cgo)

package desktop

import "image"

// bitmapLayer leaves rendering to the portable Tk photo path.
type bitmapLayer struct{}

// present returns false to select the portable renderer.
func (*bitmapLayer) present(image.Image, int, int, int, int, bool, bool) bool {
    return false
}

// close has no native resources to release.
func (*bitmapLayer) close() {}
