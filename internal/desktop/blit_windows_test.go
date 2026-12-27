package desktop

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "runtime"
    "testing"
)

// TestBitmapLayerTransfer exercises the Windows fallback used when Direct2D
// cannot present a preview. A private destination tests the actual scaled
// output without a desktop, a graphics device or an installed guest.
func TestBitmapLayerTransfer(t *testing.T) {
    const (
        width  = 714
        height = 468
    )

    runtime.LockOSThread()

    defer runtime.UnlockOSThread()

    dc, _, _ := memoryDC.Call(0)

    if dc == 0 {
        t.Fatal("could not create a compatible device context")
    }

    defer deleteMemoryDC.Call(dc)

    sample, pixels := newFrameBitmap(dc, width, height)

    if sample == 0 {
        t.Fatal("could not allocate the destination")
    }

    defer deleteFrameBitmap.Call(sample)

    old, _, _ := selectFrameBitmap.Call(dc, sample)

    if old == 0 || old == ^uintptr(0) {
        t.Fatal("could not select the destination")
    }

    defer selectFrameBitmap.Call(dc, old)

    layer := bitmapLayer{width: width, height: height}

    defer layer.close()

    bounds := image.Rect(13, 11, 13 + 476, 11 + 312)
    first := uintptr(0)

    for i := range 6 {
        top := color.RGBA{R: 17, G: byte(i + 1), B: 73, A: 255}
        source := image.NewRGBA(bounds)
        upper := bounds
        upper.Max.Y = bounds.Min.Y + bounds.Dy() / 2

        draw.Draw(source, upper, image.NewUniform(top), image.Point{}, draw.Src)

        if !layer.upload(source, true) {
            t.Fatal("could not upload a worker frame")
        }

        if i == 0 {
            first = layer.section
        }

        if first == 0 || layer.section != first {
            t.Fatal("equal source dimensions replaced the bitmap section")
        }

        layer.drawDIB(dc)
        flushFrame.Call()

        bottom := pixels[len(pixels) - 4:]

        if !bytes.Equal(pixels[:3], []byte{top.B, top.G, top.R}) ||
            !bytes.Equal(bottom[:3], []byte{255, 255, 255}) {
            t.Fatalf(
                "frame %d has stale or inverted pixels %v and %v",
                i,
                pixels[:3],
                bottom[:3],
            )
        }
    }

    layer.close()

    if layer.section != 0 || layer.bgra != nil || layer.source != nil {
        t.Fatal("closing the layer retained native pixels")
    }
}
