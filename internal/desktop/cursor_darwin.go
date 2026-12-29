//go:build darwin && cgo

package desktop

/*
#include <stdbool.h>
#include <stdint.h>

uintptr_t pmNewCursor(unsigned char *pixels, int width, int height, int stride, int x, int y);
void pmSelectCursor(uintptr_t handle, bool active);
void pmFreeCursor(uintptr_t handle);
*/
import "C"

import (
    "image"
    "unsafe"
)

// macPointer owns the retained NSCursor on the Tk UI thread.
type macPointer C.uintptr_t

// newPointer copies the guest image into an AppKit cursor. Unlike a named
// Tk cursor, NSCursor accepts a hotspot away from the center of the image.
func newPointer(pixels *image.RGBA, hotspot image.Point) nativePointer {
    size := pixels.Bounds().Size()
    handle := C.pmNewCursor(
        (*C.uchar)(unsafe.Pointer(&pixels.Pix[0])),
        C.int(size.X),
        C.int(size.Y),
        C.int(pixels.Stride),
        C.int(hotspot.X),
        C.int(hotspot.Y),
    )

    if handle == 0 {
        return nil
    }

    return macPointer(handle)
}

// selectCursor applies the image while the mouse is inside this PM client.
func (p macPointer) selectCursor(active bool) {
    C.pmSelectCursor(C.uintptr_t(p), C.bool(active))
}

// release drops the AppKit reference and restores the underlying cursor
// if it has not already been changed by another Tk window.
func (p macPointer) release() {
    C.pmFreeCursor(C.uintptr_t(p))
}
