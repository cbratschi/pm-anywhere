//go:build !darwin || !cgo

package desktop

import "image"

// newPointer selects the portable Tk path for a custom guest pointer.
func newPointer(*image.RGBA, image.Point) nativePointer {
    return nil
}
