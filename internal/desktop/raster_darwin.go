//go:build darwin && cgo

package desktop

/*
#include <stdint.h>
#include <stdlib.h>

double pmRasterScale(uintptr_t drawable);
uintptr_t pmNewRaster(const char *name, int width, int height);
void pmFinishRaster(uintptr_t handle);
int pmUploadRaster(uintptr_t handle, unsigned char *data, int width, int height, int stride);
void pmCloseRaster(uintptr_t handle);
*/
import "C"

import (
    "image"
    "math"
    "unsafe"
)

// rasterImage associates a persistent AppKit drawing handler with a Tk
// canvas image. The bounds are in points, while the source uses device pels.
type rasterImage struct {
    source  C.uintptr_t
    size    image.Point // Point dimensions of the Tk image.
    backing image.Point // Device pixels of the last successful AppKit upload.
    active  bool
}

// rasterCache keeps only the current frame's images in this Tcl interpreter.
type rasterCache map[string]rasterImage

// rasterDPI converts Tk points to physical pixels for the current screen.
func rasterDPI(dpi int) int {
    return rasterDPIFor(".", dpi)
}

// rasterDPIFor uses the backing density of the actual visible toplevel.
func rasterDPIFor(window string, dpi int) int {
    scale := float64(C.pmRasterScale(macDrawableFor(window)))

    if scale <= 1 || math.IsNaN(scale) || math.IsInf(scale, 0) {
        return max(logicalDPI, dpi)
    }

    return min(maxDPI, max(logicalDPI, int(math.Round(float64(dpi) * scale))))
}

// openRaster installs an unmodified, non-template canvas image. Tk versions
// without the Aqua nsimage type return a null handle for the photo fallback.
func openRaster(name string, size image.Point) C.uintptr_t {
    const registration = "PMAnywhere.CanvasUpload"

    key := C.CString(registration)

    defer C.free(unsafe.Pointer(key))

    source := C.pmNewRaster(key, C.int(size.X), C.int(size.Y))

    if source == 0 {
        return 0
    }

    _, err := evalWords(
        "image", "create", "nsimage", name,
        "-as", "name", "-source", registration,
        "-width", num(size.X), "-height", num(size.Y),
        "-radius", "0", "-ring", "0",
    )

    C.pmFinishRaster(source)

    if err != nil {
        C.pmCloseRaster(source)

        return 0
    }

    return source
}

// upload copies a contiguous PM image to AppKit and updates an existing
// source in place. A false return asks the caller to use a Tk photo.
func (cache *rasterCache) upload(name string, src *image.RGBA, size image.Point) bool {
    bounds := src.Bounds()

    if bounds.Empty() || size.X <= 0 || size.Y <= 0 || src.Stride * bounds.Dy() > len(src.Pix) {
        return false
    }

    if *cache == nil {
        *cache = make(rasterCache)
    }

    current := (*cache)[name]

    if current.size != size || current.source == 0 {
        cache.discard(name)

        current = rasterImage{source: openRaster(name, size), size: size}

        if current.source == 0 {
            return false
        }
    }

    copied := C.pmUploadRaster(
        current.source,
        (*C.uchar)(unsafe.Pointer(&src.Pix[0])),
        C.int(bounds.Dx()),
        C.int(bounds.Dy()),
        C.int(src.Stride),
    )

    if copied == 0 {
        C.pmCloseRaster(current.source)
        delete(*cache, name)

        return false
    }

    current.backing = bounds.Size()
    current.active = true
    (*cache)[name] = current

    return true
}

// backingSize reports the uploaded device dimensions or zero for a Tk photo.
func (cache rasterCache) backingSize(name string) image.Point {
    return cache[name].backing
}

// keep marks a reused, unchanged image as part of the current frame.
func (cache rasterCache) keep(name string) {
    if current, ok := cache[name]; ok {
        current.active = true
        cache[name] = current
    }
}

// discard releases an image before the same name is reused for a Tk photo.
func (cache rasterCache) discard(name string) {
    if image, ok := cache[name]; ok {
        C.pmCloseRaster(image.source)
        delete(cache, name)
    }
}

// finish releases backings whose canvas items were removed this frame.
func (cache *rasterCache) finish() {
    for name, current := range *cache {
        if !current.active {
            cache.discard(name)

            continue
        }

        current.active = false
        (*cache)[name] = current
    }
}

// close releases all remaining images before destroying this interpreter.
func (cache rasterCache) close() {
    for name := range cache {
        cache.discard(name)
    }
}
