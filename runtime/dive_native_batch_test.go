package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestDiveNativeBatchParity checks the entire guest framebuffer (including
// untouched bytes) and independent host RGBA snapshot against the reference.
// Crops, padded input rows, scaled reflections and partial clips are included.
func TestDiveNativeBatchParity(t *testing.T) {
    const (
        handleOut = rasterPage
        imageOut  = handleOut + dwordBytes
        srcWidth  = 7 // Automatic stride includes one padding byte per row.
        srcHeight = 5
        guard     = 0x5a // Distinguishes untouched screen bytes from transferred pixels.
    )

    m := newAPIMachine(t)

    t.Setenv("PMANYWHERE_DIVE_BATCH", "1")

    if !nativeDiveBatchEnabled() {
        t.Skip("native indexed batch unavailable")
    }

    if m.diveOpen(params{handleOut, pmFalse, nullPointer}) != rcOK {
        t.Fatal("DiveOpen failed")
    }

    handle := m.word(handleOut)

    if m.diveAllocImageBuffer(params{handle, imageOut, diveLUT8, srcWidth, srcHeight, diveAutomaticStride, nullPointer}) != rcOK {
        t.Fatal("indexed input allocation failed")
    }

    id := m.word(imageOut)
    input := m.display.buffer(id)
    pixels := make([]byte, input.stride * srcHeight)

    //distinct bytes including row padding expose crop and stride errors
    for i := range pixels {
        pixels[i] = byte(i)
    }

    for i := range m.display.source {
        m.display.source[i] = uint32(i * 0x010203) & rgbMask // Synthetic palette ramp.
    }

    m.write(input.address, pixels)

    width, height, screenBytes := diveGeometry()
    seed := bytes.Repeat([]byte{guard}, screenBytes)
    crop := image.Rect(1, 1, 5, 4) // Four by three interior source pixels.
    offset := image.Pt(7, 11)
    cases := []struct {
        name        string
        target      image.Rectangle
        screen      image.Point
        invert      int
        visible     []image.Rectangle
        full, batch bool
    }{
        {"contiguous", image.Rect(3, 4, 7, 7), offset, diveUpright, nil, true, true},
        {"double", image.Rect(3, 4, 11, 10), offset, diveUpright, []image.Rectangle{image.Rect(3, 4, 11, 10)}, false, true},
        {"fractional-reflect", image.Rect(3, 4, 10, 9), offset, diveFlipX | diveFlipY, nil, true, true},
        {"vertical-reflect", image.Rect(3, 4, 7, 10), offset, diveFlipY, nil, true, true},
        {"screen-clipped", image.Rect(-2, -1, 5, 7), image.Pt(-1, -1), diveFlipX, nil, true, true},
        {"partial", image.Rect(3, 4, 11, 10), offset, diveFlipY,
            []image.Rectangle{image.Rect(3, 4, 6, 7), image.Rect(7, 8, 11, 10)}, false, false},
    }

    for _, tc := range cases {
        t.Run(tc.name, func(t *testing.T) {
            bounds := image.Rect(0, 0, width, height).Sub(tc.screen).Intersect(tc.target)
            previous := image.NewRGBA(image.Rectangle{Max: bounds.Size()})

            for i := range previous.Pix {
                previous.Pix[i] = guard
            }

            prior := &Drawing{Image: previous}
            blitter := diveBlitter{
                input:   diveLUT8,
                output:  diveBGR4,
                source:  crop,
                target:  tc.target,
                screen:  tc.screen,
                invert:  tc.invert,
                full:    tc.full,
                visible: tc.visible,
            }

            run := func(mode string) ([]byte, *image.RGBA) {
                t.Helper()
                t.Setenv("PMANYWHERE_DIVE_BATCH", mode)
                m.write(diveBase, seed)

                m.Drawing = prior
                m.display.blitter = blitter

                if rc := m.diveBlitImage(params{handle, id, diveScreenBuffer}); rc != rcOK {
                    t.Fatalf("indexed blit %#x", rc)
                }

                return m.read(diveBase, screenBytes), m.Drawing.Image.(*image.RGBA)
            }

            before := m.display.indexedBatches
            guest, frame := run("0")
            nativeGuest, nativeFrame := run("1")

            if !bytes.Equal(guest, nativeGuest) || frame.Bounds() != nativeFrame.Bounds() ||
                !bytes.Equal(frame.Pix, nativeFrame.Pix) {
                t.Fatal("guest framebuffer or host RGBA snapshot changed")
            }

            count := m.display.indexedBatches - before

            if tc.batch && count != 1 || !tc.batch && count != 0 {
                t.Fatalf("unexpected native batch count %d (eligible %t)", count, tc.batch)
            }
        })
    }
}
