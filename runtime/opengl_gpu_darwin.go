//go:build darwin && arm64 && cgo

package pm

/*
#cgo LDFLAGS: -framework Metal -framework Foundation
#include "opengl_gpu_darwin.h"
*/
import "C"

import (
    "image/color"
    "unsafe"
)

// glMetalAvailable checks the native device and pipeline, not just whether
// the framework was linked. The driver remains optional.
func glMetalAvailable() bool {
    return C.pmGLMetalAvailable() != 0
}

// glMetalDraw submits one bounded frame in the native GPU renderer. The call
// copies all input data before submitting and returns the completed colors.
func glMetalDraw(
    width, height int,
    clear color.NRGBA,
    clearDepth float64,
    vertices []glGPUVertex,
    batches []glGPUBatch,
    rgba []byte,
) bool {
    if width <= 0 || height <= 0 || len(vertices) == 0 || len(batches) == 0 ||
        len(rgba) != width * height * rgbaPixelBytes {
        return false
    }

    channels := [4]uint8{clear.R, clear.G, clear.B, clear.A}

    return C.pmGLMetalDraw(
        C.int(width),
        C.int(height),
        (*C.uint8_t)(unsafe.Pointer(&channels[0])),
        C.double(clearDepth),
        (*C.PMGLVertex)(unsafe.Pointer(&vertices[0])),
        C.uint(len(vertices)),
        (*C.PMGLBatch)(unsafe.Pointer(&batches[0])),
        C.uint(len(batches)),
        (*C.uint8_t)(unsafe.Pointer(&rgba[0])),
    ) != 0
}
