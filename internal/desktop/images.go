package desktop

import (
    "bytes"
    "encoding/base64"
    "image"
    "image/color"
    "image/png"
    "math"

    "golang.org/x/image/draw"

    pm "pmanywhere/runtime"
)

// putOpaquePicture copies an opaque RGBA image to the selected Tk photo
// synchronously. A missing native bridge or a failed upload uses the portable
// encoder. Only the desktop thread installs and invokes the function.
var putOpaquePicture func(*image.RGBA) bool

// surface keeps the last bitmap in Tk. Moving it or repainting the same
// destination never requires re-encoding its pixels.
type surface struct {
    layer         bitmapLayer
    video         bool // Permit a dedicated client layer during live DIVE playback.
    source        image.Image
    width, height int
    workerSize    image.Point // Requested temporary client dimensions in physical pixels.
}

// fitDisplay keeps an unscaled frame when it fits and preserves the guest
// aspect ratio when a smaller host client must show the entire display.
func fitDisplay(width, height, availableWidth, availableHeight int) (int, int) {
    if width <= availableWidth && height <= availableHeight {
        return width, height
    }

    if width * availableHeight >= height * availableWidth {
        return availableWidth, max(1, height * availableWidth / width)
    }

    return max(1, width * availableHeight / height), availableHeight
}

// render replaces the cached Tk photo only when its pixels or size change.
// Changing just the guest origin moves the existing canvas item. A worker
// temporarily requests enough room for its display and restores the owner.
func (s *surface) render(d *pm.Drawing, dpi int, worker bool) {
    if !worker && s.workerSize != (image.Point{}) {
        call("workerDisplay", "0", "0")

        s.workerSize = image.Point{}
    }

    if d == nil {
        s.layer.close()

        if s.source != nil {
            call("clearPicture")

            s.source = nil
        }

        return
    }

    width, height := pixels(d.W, dpi), pixels(d.H, dpi)

    if width * height > 24000000 {
        panic("scaled image exceeds the display buffer limit")
    }

    if worker {
        size := image.Pt(width, height)

        if s.workerSize != size {
            call("workerDisplay", num(width), num(height))

            s.workerSize = size
        }

        width, height = fitDisplay(
            width,
            height,
            max(1, number(call("winfo", "width", ".paper.view"))),
            max(1, number(call("winfo", "height", ".paper.view"))),
        )
    }

    if s.layer.present(
        d.Image,
        pixels(d.X, dpi),
        pixels(d.Y, dpi),
        width,
        height,
        worker,
        s.video,
    ) {
        if s.video && s.source != nil {
            call("clearPicture")

            s.source = nil
        }

        return
    }

    if d.Image != s.source || width != s.width || height != s.height {
        im := resample(d.Image, width, height)

        rgba, ok := im.(*image.RGBA)

        if putOpaquePicture == nil || !ok || !rgba.Opaque() || !putOpaquePicture(rgba) {
            call("setPicture", photo(im))
        }

        s.source, s.width, s.height = d.Image, width, height
    }

    call("positionPicture", num(pixels(d.X, dpi)), num(pixels(d.Y, dpi)))
}

// resample uses a smooth filter for fractional DPI changes. Keep original
// pixels at 100 percent and leave text rendering to the native font engine.
func resample(source image.Image, width, height int) image.Image {
    if source.Bounds().Size() == image.Pt(width, height) {
        return source
    }

    scaled := image.NewRGBA(image.Rect(0, 0, width, height))

    draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), source, source.Bounds(), draw.Src, nil)

    return scaled
}

// photo encodes an image as a literal PNG payload for the in-process Tk bridge.
func photo(im image.Image) string {
    return base64.StdEncoding.EncodeToString(pngData(im))
}

// pngData encodes a host image once for Tk and AppKit. No image yields no data.
func pngData(im image.Image) []byte {
    if im == nil {
        return nil
    }

    var buf bytes.Buffer

    encoder := png.Encoder{CompressionLevel: png.BestSpeed}

    if err := encoder.Encode(&buf, im); err != nil {
        panic(err)
    }

    return buf.Bytes()
}

// disabledIcon uses the web toolbar's grayscale and reduced opacity for
// unavailable commands. Keep the original resource and its mask intact.
func disabledIcon(src image.Image) image.Image {
    const (
        opacity = 45 // Percent of the original alpha.
        whole   = 100
    )

    bounds := src.Bounds()
    dst := image.NewNRGBA(bounds)

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        for x := bounds.Min.X; x < bounds.Max.X; x++ {
            pixel := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
            alpha := uint8(int(pixel.A) * opacity / whole)

            pixel.A = math.MaxUint8
            gray := color.GrayModel.Convert(pixel).(color.Gray).Y

            dst.SetNRGBA(x, y, color.NRGBA{R: gray, G: gray, B: gray, A: alpha})
        }
    }

    return dst
}

// buttonImage scales the same decoded resource used in the browser.
func buttonImage(im image.Image, dpi int) string {
    if im == nil {
        return ""
    }

    size := im.Bounds().Size()

    return photo(resample(im, pixels(size.X, dpi), pixels(size.Y, dpi)))
}
