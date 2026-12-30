//go:build darwin && cgo

package desktop

/*
#cgo LDFLAGS: -framework QuartzCore -framework CoreGraphics
#include <stdint.h>
#include <stdlib.h>

uintptr_t pmPresentVideo(uintptr_t drawable, uintptr_t view, unsigned char *pixels,
    int width, int height, int stride, int left, int top, int clipWidth, int clipHeight,
    int x, int y, int targetWidth, int targetHeight);
void pmCloseVideo(uintptr_t view);
int pmPresentVideoOverlay(uintptr_t view, unsigned index, unsigned char *pixels,
    int width, int height, int stride, int x, int y, int targetWidth, int targetHeight);
void pmTrimVideoOverlays(uintptr_t view, unsigned count);
int pmCaptureClient(uintptr_t drawable, int left, int top, int width, int height, const char *path);
*/
import "C"

import (
    "image"
    "unsafe"
)

// noVideoView is the null AppKit handle returned when a layer cannot be installed.
const noVideoView = 0

// bitmapLayer keeps one noninteractive Core Animation surface per active
// DIVE client. AppKit owns a copy of each uploaded frame. Tk still manages
// the window, receives all input, and clips the surrounding PM controls.
type bitmapLayer struct {
    view   C.uintptr_t
    source *image.RGBA
}

// present uploads a new DIVE frame at source resolution and positions it in
// the mapped Tk client. Other drawings and unmapped windows use the photo path.
func (b *bitmapLayer) present(im image.Image, x, y, w, h int, worker, video bool) bool {
    const canvas = ".paper.view"

    frame, ok := im.(*image.RGBA)

    if !video || worker || !ok || frame.Bounds().Empty() ||
        frame.Stride * frame.Rect.Dy() > len(frame.Pix) || call("winfo", "ismapped", canvas) != "1" {
        b.close()

        return false
    }

    left := number(call("winfo", "rootx", canvas)) - number(call("winfo", "rootx", "."))
    top := number(call("winfo", "rooty", canvas)) - number(call("winfo", "rooty", "."))
    width := number(call("winfo", "width", canvas))
    height := number(call("winfo", "height", canvas))

    var pixels *C.uchar

    if frame != b.source {
        pixels = (*C.uchar)(unsafe.Pointer(&frame.Pix[0]))
    }

    view := C.pmPresentVideo(
        macDrawable(),
        b.view,
        pixels,
        C.int(frame.Rect.Dx()),
        C.int(frame.Rect.Dy()),
        C.int(frame.Stride),
        C.int(left),
        C.int(top),
        C.int(width),
        C.int(height),
        C.int(x),
        C.int(y),
        C.int(w),
        C.int(h),
    )

    if view == noVideoView {
        b.close()

        return false
    }

    b.view = view
    b.source = frame

    return true
}

// overlay updates a device-resolution transparent strip without replacing
// the underlying guest bitmap or creating another native view.
func (b *bitmapLayer) overlay(index int, frame *image.RGBA, changed bool, x, y, w, h int) bool {
    if b.view == noVideoView || frame == nil || frame.Bounds().Empty() ||
        frame.Stride * frame.Rect.Dy() > len(frame.Pix) {
        return false
    }

    var pixels *C.uchar

    if changed {
        pixels = (*C.uchar)(unsafe.Pointer(&frame.Pix[0]))
    }

    const overlayFailed = 0 // pmPresentVideoOverlay returns zero when it cannot update the layer.

    return C.pmPresentVideoOverlay(
        b.view,
        C.uint(index),
        pixels,
        C.int(frame.Rect.Dx()),
        C.int(frame.Rect.Dy()),
        C.int(frame.Stride),
        C.int(x),
        C.int(y),
        C.int(w),
        C.int(h),
    ) != overlayFailed
}

// trimOverlays removes text layers beyond count and keeps the base image intact.
func (b *bitmapLayer) trimOverlays(count int) {
    C.pmTrimVideoOverlays(b.view, C.uint(count))
}

// close detaches the video plane before the underlying window is destroyed.
func (b *bitmapLayer) close() {
    if b.view != noVideoView {
        C.pmCloseVideo(b.view)

        *b = bitmapLayer{}
    }
}

// captureGLClient is a diagnostic for the native test window only.
func captureGLClient(path string) bool {
    const canvas = ".paper.view"

    left := number(call("winfo", "rootx", canvas)) - number(call("winfo", "rootx", "."))
    top := number(call("winfo", "rooty", canvas)) - number(call("winfo", "rooty", "."))
    width := number(call("winfo", "width", canvas))
    height := number(call("winfo", "height", canvas))
    name := C.CString(path)

    defer C.free(unsafe.Pointer(name))

    return C.pmCaptureClient(macDrawable(), C.int(left), C.int(top), C.int(width), C.int(height), name) != 0
}
