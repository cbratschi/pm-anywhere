package main

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "syscall/js"
    "testing"
)

// TestPackedPixels checks that full-width crops expose only their visible
// rows and can be uploaded without allocating a second Go image.
func TestPackedPixels(t *testing.T) {
    bounds := image.Rect(5, 2, 8, 6)
    crop := image.Rect(5, 3, 8, 5)
    rgba := image.NewRGBA(bounds)
    nrgba := image.NewNRGBA(bounds)

    draw.Draw(rgba, bounds, image.White, image.Point{}, draw.Src)
    nrgba.SetNRGBA(5, 3, color.NRGBA{R: 7, G: 35, B: 22, A: 0})

    packed := rgba.SubImage(crop).(*image.RGBA)
    straight := nrgba.SubImage(crop).(*image.NRGBA)

    opaquePixels := straightPixels(packed)
    alphaPixels := straightPixels(straight)

    if len(opaquePixels) != 24 || len(alphaPixels) != 24 ||
        cap(opaquePixels) != 24 || cap(alphaPixels) != 24 {
        t.Fatalf(
            "unexpected crop sizes %d/%d and %d/%d",
            len(opaquePixels),
            cap(opaquePixels),
            len(alphaPixels),
            cap(alphaPixels),
        )
    }

    if &opaquePixels[0] != &packed.Pix[0] || &alphaPixels[0] != &straight.Pix[0] {
        t.Fatal("packed upload copied the source")
    }

    if !bytes.Equal(alphaPixels[:4], []byte{7, 35, 22, 0}) {
        t.Fatalf("transparent source pixel changed to %v", alphaPixels[:4])
    }
}

// TestConvertedPixels compares padded rows, premultiplied alpha and other
// color models with the standard library's straight-alpha conversion.
func TestConvertedPixels(t *testing.T) {
    bounds := image.Rect(2, 3, 6, 6)
    crop := image.Rect(3, 4, 5, 6)
    rgba := image.NewRGBA(bounds)
    nrgba := image.NewNRGBA(bounds)
    gray := image.NewGray(bounds)

    draw.Draw(rgba, bounds, image.White, image.Point{}, draw.Src)
    rgba.SetRGBA(4, 5, color.RGBA{R: 37, A: 255})
    draw.Draw(nrgba, bounds, image.Black, image.Point{}, draw.Src)
    nrgba.SetNRGBA(4, 5, color.NRGBA{B: 45, A: 83})
    gray.SetGray(2, 3, color.Gray{Y: 51})

    alpha := image.NewRGBA(bounds)

    draw.Draw(alpha, bounds, rgba, bounds.Min, draw.Src)
    alpha.SetRGBA(5, 5, color.RGBA{G: 64, A: 128})

    for _, src := range []image.Image{rgba.SubImage(crop), nrgba.SubImage(crop), alpha, gray} {
        want := image.NewNRGBA(image.Rectangle{Max: src.Bounds().Size()})

        draw.Draw(want, want.Bounds(), src, src.Bounds().Min, draw.Src)

        got := straightPixels(src)

        if !bytes.Equal(got, want.Pix) {
            t.Fatalf("%T at %v produced %v, want %v", src, src.Bounds(), got, want.Pix)
        }
    }
}

// TestBrowserUpload verifies that the browser keeps its own copy after
// the guest replaces a frame and that the dimensions exclude hidden rows.
func TestBrowserUpload(t *testing.T) {
    frame := image.NewRGBA(image.Rect(3, 4, 5, 7))

    draw.Draw(frame, frame.Bounds(), image.White, image.Point{}, draw.Src)

    uploaded := pixels(frame.SubImage(image.Rect(3, 4, 5, 5)))

    clear(frame.Pix)

    if uploaded["width"] != 2 || uploaded["height"] != 1 {
        t.Fatalf("unexpected dimensions %v × %v", uploaded["width"], uploaded["height"])
    }

    data := uploaded["data"].(js.Value)
    got := make([]byte, data.Length())

    js.CopyBytesToGo(got, data)

    if !bytes.Equal(got, bytes.Repeat([]byte{255}, 8)) {
        t.Fatalf("browser retained %v, want two opaque white pixels", got)
    }
}
