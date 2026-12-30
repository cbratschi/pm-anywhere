//go:build !darwin || !cgo

package desktop

import "image"

// overlay reports that native text layers are unavailable on this build.
func (*bitmapLayer) overlay(int, *image.RGBA, bool, int, int, int, int) bool {
    return false
}

// trimOverlays does nothing because this build has no native text layers.
func (*bitmapLayer) trimOverlays(int) {}

// captureGLClient reports that native client capture is unavailable.
func captureGLClient(string) bool {
    return false
}
