//go:build !darwin || !arm64 || !cgo

package pm

import "image/color"

// glMetalAvailable reports that this host has no compiled Metal backend.
func glMetalAvailable() bool {
    return false
}

// glMetalDraw leaves the framebuffer untouched on an unsupported platform.
func glMetalDraw(int, int, color.NRGBA, float64, []glGPUVertex, []glGPUBatch, []byte, []float32) bool {
    return false
}
