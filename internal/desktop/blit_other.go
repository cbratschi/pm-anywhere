//go:build !windows

package desktop

import "image"

// frameImage returns nil so the portable renderer paints a suspended client.
func frameImage(remaining int) *image.RGBA {
    return nil
}

// bitmapLayer leaves rendering to Tk's portable image path on non-Windows hosts.
type bitmapLayer struct{}

// present returns false to select the portable renderer.
func (*bitmapLayer) present(image.Image, int, int, int, int, bool) bool {
    return false
}

// close has no native resources to release.
func (*bitmapLayer) close() {}
