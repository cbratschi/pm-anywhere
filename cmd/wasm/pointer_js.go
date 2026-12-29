package main

import (
    "bytes"
    "encoding/base64"
    "image"
    "image/png"
    "strconv"
)

// pointerCache holds the last immutable guest cursor for repeated motion
// events. A resource identifier alone could refer to another guest image.
var pointerCache struct {
    pixels  *image.RGBA
    hotspot image.Point
    css     string
}

// cursorValue preserves the original PM pointer and its top-left hotspot
// without writing a guest resource to a host file. System shapes use CSS.
func cursorValue() string {
    pixels, hotspot := guest.PointerImage()

    if pixels == nil {
        return guest.SystemCursor()
    }

    if pointerCache.pixels == pixels && pointerCache.hotspot == hotspot {
        return pointerCache.css
    }

    var encoded bytes.Buffer

    if err := png.Encode(&encoded, pixels); err != nil {
        return ""
    }

    pointerCache.pixels = pixels
    pointerCache.hotspot = hotspot
    pointerCache.css = "url(\"data:image/png;base64," +
        base64.StdEncoding.EncodeToString(encoded.Bytes()) + "\") " +
        strconv.Itoa(hotspot.X) + " " + strconv.Itoa(hotspot.Y) + ", default"

    return pointerCache.css
}
