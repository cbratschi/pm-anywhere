package pm

import (
    "image"
    "image/color"
    "testing"
)

// TestDiveIndexedBlit uses a synthetic four-color square. The first setup
// omits the clip list. A later setup flips only the bottom-left quadrant.
func TestDiveIndexedBlit(t *testing.T) {
    const (
        handleOut  = rasterPage
        imageOut   = handleOut + dwordBytes
        addressOut = imageOut + dwordBytes
        strideOut  = addressOut + dwordBytes
        linesOut   = strideOut + dwordBytes
        setup      = linesOut + dwordBytes
        clip       = setup + diveSetupBytes
        palette    = clip + rectBytes
        sourceEdge = 2              // Two top-down rows with a different color at each corner.
        targetEdge = 2 * sourceEdge // Nearest-neighbor doubling.
        rowBytes   = dwordBytes     // Automatic DWORD alignment pads each row.
        firstColor = 0              // Palette origin.
        colorCount = 4
        lastColor  = maxPaletteEntries - 1 // The requested range extends past this final entry.
        origin     = 0                     // Place both rectangles at the buffer origin.
        noDither   = 0
        oneRegion  = 1
    )

    m := newAPIMachine(t)

    if callOrdinal(t, m, "DIVE.2", handleOut, pmFalse) != rcOK {
        t.Fatal("DiveOpen failed")
    }

    handle := m.word(handleOut)

    if callOrdinal(
        t,
        m,
        "DIVE.12",
        handle,
        imageOut,
        diveLUT8,
        sourceEdge,
        sourceEdge,
        diveAutomaticStride,
        nullPointer,
    ) != rcOK {
        t.Fatal("could not allocate an indexed buffer")
    }

    id := m.word(imageOut)

    if callOrdinal(t, m, "DIVE.14", handle, id, addressOut, strideOut, linesOut) != rcOK ||
        m.word(strideOut) != rowBytes || m.word(linesOut) != sourceEdge ||
        callOrdinal(t, m, "DIVE.13", handle, id) != diveBufferBusy {
        t.Fatal("incorrect size, stride or access lock")
    }

    address := m.word(addressOut)

    //the palette flag byte must have no effect on color or opacity
    m.words(palette, 0x01ff0000, 0x0200ff00, 0x030000ff, 0x04ffffff)
    m.write(address, []byte{0, 1, 0, 0, 2, 3, 0, 0})

    if callOrdinal(t, m, "DIVE.15", handle, id) != rcOK ||
        callOrdinal(t, m, "DIVE.15", handle, id) != diveBufferIdle ||
        callOrdinal(t, m, "DIVE.10", handle, firstColor, colorCount, palette) != rcOK ||
        callOrdinal(t, m, "DIVE.10", handle, lastColor, colorCount, palette) != diveInvalidPalette {
        t.Fatal("invalid access or palette lifetime")
    }

    m.words(
        setup,
        diveTargetBytes, diveUpright,
        diveLUT8, sourceEdge, sourceEdge, origin, origin,
        noDither,
        diveScreenFormat, targetEdge, targetEdge, origin, origin,
        origin, origin, oneRegion, clip,
    )

    if callOrdinal(t, m, "DIVE.4", handle, setup) != rcOK ||
        callOrdinal(t, m, "DIVE.5", handle, id, diveScreenBuffer) != rcOK ||
        m.Drawing == nil || !m.Drawing.Opaque || !m.display.presented {
        t.Fatal("short blitter setup did not display the image")
    }

    old := m.Drawing.Image
    last := targetEdge - 1
    red := color.RGBA{R: byteMask, A: byteMask}
    green := color.RGBA{G: byteMask, A: byteMask}
    blue := color.RGBA{B: byteMask, A: byteMask}
    white := color.RGBA{R: byteMask, G: byteMask, B: byteMask, A: byteMask}

    if old.Bounds().Size() != image.Pt(targetEdge, targetEdge) ||
        old.At(0, 0) != red || old.At(1, 0) != red ||
        old.At(last - 1, 0) != green || old.At(last, 0) != green ||
        old.At(0, last) != blue || old.At(last, last) != white {
        t.Fatal("LUT8 scaling changed the layout or the RGB2 channel order")
    }

    //a single explicit visible rectangle can cover the entire doubled target
    m.putGPIRect(clip, old.Bounds())
    m.words(setup, diveSetupBytes, diveUpright)

    if callOrdinal(t, m, "DIVE.4", handle, setup) != rcOK ||
        callOrdinal(t, m, "DIVE.5", handle, id, diveScreenBuffer) != rcOK ||
        m.display.blitter.full || !m.Drawing.Opaque ||
        m.Drawing.Image.At(last, last) != white || m.Drawing.Image.At(0, last) != blue {
        t.Fatal("explicit coverage changed the doubled display")
    }

    m.putGPIRect(clip, image.Rect(0, 0, sourceEdge, sourceEdge))
    m.words(setup, diveSetupBytes, diveFlipX | diveFlipY)

    if callOrdinal(t, m, "DIVE.4", handle, setup) != rcOK {
        t.Fatal("full blitter setup failed")
    }

    m.putGPIRect(clip, image.Rectangle{})

    if callOrdinal(t, m, "DIVE.5", handle, id, diveScreenBuffer) != rcOK {
        t.Fatal("clipped blit failed")
    }

    updated := m.Drawing.Image

    if m.Drawing.Opaque || updated.At(0, last) != green || updated.At(last, last) != white ||
        updated.At(0, 0) != red || old.At(0, last) != blue {
        t.Fatal("clip, reflection or prior snapshot was lost")
    }

    //the unscaled path must also preserve palette order and the reserved byte in BGR4
    m.words(
        setup,
        diveTargetBytes, diveUpright,
        diveLUT8, sourceEdge, sourceEdge, origin, origin,
        noDither,
        diveScreenFormat, sourceEdge, sourceEdge, origin, origin,
    )

    if callOrdinal(t, m, "DIVE.4", handle, setup) != rcOK ||
        callOrdinal(t, m, "DIVE.5", handle, id, diveScreenBuffer) != rcOK {
        t.Fatal("unscaled blit failed")
    }

    direct := m.Drawing.Image
    width, height, _ := diveGeometry()
    firstPixel := diveBase + (height - sourceEdge) * width * divePixelBytes

    const (
        redBGR4  = 0x00ff0000 // Reserved byte cleared, blue in the low byte.
        blueBGR4 = 0x000000ff
    )

    if direct.Bounds().Size() != image.Pt(sourceEdge, sourceEdge) ||
        direct.At(0, 0) != red || direct.At(1, 0) != green ||
        direct.At(0, 1) != blue || direct.At(1, 1) != white ||
        m.word(firstPixel) != redBGR4 ||
        m.word(firstPixel + width * divePixelBytes) != blueBGR4 {
        t.Fatal("unscaled host and guest rows disagree")
    }

    if callOrdinal(t, m, "DIVE.4", handle, nullPointer) != rcOK ||
        callOrdinal(t, m, "DIVE.5", handle, id, diveScreenBuffer) != diveNotSetup ||
        callOrdinal(t, m, "DIVE.3", handle) != rcOK || m.alloc[address] != 0 || m.VideoInput() {
        t.Fatal("display close leaked a buffer or continued capturing input")
    }
}

// TestDiveScaledBuffer checks a fractional enlargement, repeated rows and
// both image orientations. Off-screen transfers must preserve row padding
// and leave the previous client picture untouched.
func TestDiveScaledBuffer(t *testing.T) {
    const (
        handleOut   = rasterPage
        sourceOut   = handleOut + dwordBytes
        targetOut   = sourceOut + dwordBytes
        source      = targetOut + dwordBytes
        sourceWidth = 3 // Three different columns on each of two rows.
        sourceRows  = 2
        targetWidth = 5 // A fractional stretch, including an unmatched last column.
        targetRows  = 3
        target      = source + sourceWidth * sourceRows * divePixelBytes
        stride      = (targetWidth + 1) * divePixelBytes // A trailing DWORD of padding.
        marker      = 0xfefefefe
        ignoredFlag = 0xff000000 // BGR4 high bytes are reserved.
        origin      = 0          // Source and destination start at the buffer origin.
    )

    m := newAPIMachine(t)

    if m.diveOpen(params{handleOut, pmFalse}) != rcOK {
        t.Fatal("DiveOpen failed")
    }

    handle := m.word(handleOut)
    input := params{handle, sourceOut, diveBGR4, sourceWidth, sourceRows, diveAutomaticStride, source}
    output := params{handle, targetOut, diveBGR4, targetWidth, targetRows, stride, target}

    if m.diveAllocImageBuffer(input) != rcOK || m.diveAllocImageBuffer(output) != rcOK {
        t.Fatal("could not associate off-screen buffers")
    }

    //fixture colors identify both the source column and the row
    m.words(source, ignoredFlag | 1, 2, 3, 4, 5, 6)

    for row := range targetRows {
        m.words(target + row * stride + targetWidth * divePixelBytes, marker)
    }

    m.display.blitter = diveBlitter{
        input:  diveBGR4,
        output: diveBGR4,
        source: image.Rect(origin, origin, sourceWidth, sourceRows),
        target: image.Rect(origin, origin, targetWidth, targetRows),
    }

    original := m.Drawing
    expected := map[int][]int{
        diveUpright:           {1, 1, 2, 2, 3, marker, 1, 1, 2, 2, 3, marker, 4, 4, 5, 5, 6, marker},
        diveFlipX | diveFlipY: {6, 6, 5, 5, 4, marker, 6, 6, 5, 5, 4, marker, 3, 3, 2, 2, 1, marker},
    }

    for invert, colors := range expected {
        m.display.blitter.invert = invert

        if m.diveBlitImage(params{handle, m.word(sourceOut), m.word(targetOut)}) != rcOK ||
            m.Drawing != original || m.display.presented {
            t.Fatal("off-screen transfer changed the client")
        }

        for i, want := range colors {
            if got := m.word(target + i * divePixelBytes); got != want {
                t.Fatalf("reflection %#x, pixel %d = %#x, want %#x", invert, i, got, want)
            }
        }
    }
}

// TestDiveBufferAssociation verifies ownership of a caller-provided image
// when reassociating its number, rejecting a short stride and freeing it.
func TestDiveBufferAssociation(t *testing.T) {
    const (
        handleOut = rasterPage
        idOut     = handleOut + dwordBytes
        pixels    = idOut + dwordBytes
        width     = 3 // Odd-width rows exercise the minimum explicit stride.
        height    = 1 // A single row.
        second    = pixels + width * height
        sample    = 0x01020304 // Caller-owned data beyond the first association.
    )

    m := newAPIMachine(t)

    if callOrdinal(t, m, "DIVE.2", handleOut, pmFalse) != rcOK {
        t.Fatal("DiveOpen failed")
    }

    handle := m.word(handleOut)
    args := params{handle, idOut, diveLUT8, width, height, width, pixels}

    m.words(second, sample)

    if m.diveAllocImageBuffer(args) != rcOK {
        t.Fatal("initial association failed")
    }

    id := m.word(idOut)
    replacement := params{handle, idOut, diveLUT8, width, height, width, second}
    invalid := params{handle, idOut, diveLUT8, width, height, width - 1, second}

    if m.diveAllocImageBuffer(invalid) != diveInvalidStride ||
        m.display.images[id].address != pixels ||
        m.diveAllocImageBuffer(replacement) != rcOK || m.word(idOut) != id ||
        m.display.images[id].address != second || m.display.images[id].owned ||
        callOrdinal(t, m, "DIVE.13", handle, id) != rcOK || m.word(second) != sample {
        t.Fatal("buffer association lost the caller's address or contents")
    }
}

// BenchmarkDiveIndexedBlit measures palette expansion, guest framebuffer
// writes and immutable display snapshots. A synthetic VGA gradient exercises
// every palette entry at the original size and with both dimensions doubled.
func BenchmarkDiveIndexedBlit(b *testing.B) {
    const (
        original = 1
        doubled  = 2
    )

    cases := []struct {
        name    string
        scale   int
        release bool
    }{{
        name:  "original",
        scale: original,
    }, {
        name:  "doubled",
        scale: doubled,
    }, {
        name:    "upload-original",
        scale:   original,
        release: true,
    }, {
        name:    "upload-doubled",
        scale:   doubled,
        release: true,
    }}

    for _, tc := range cases {
        b.Run(tc.name, func(b *testing.B) {
            benchmarkDiveScale(b, tc.scale, tc.release)
        })
    }
}

// benchmarkDiveScale measures one indexed VGA blit at the given integer
// scale. A synchronous display can release its source after each upload.
func benchmarkDiveScale(b *testing.B, scale int, release bool) {
    const (
        width     = 320 // Standard low-resolution VGA mode, in pixels.
        height    = 200
        handleOut = rasterPage
        imageOut  = handleOut + dwordBytes
    )

    m := newAPIMachine(b)

    if m.diveOpen(params{handleOut, pmFalse, nullPointer}) != rcOK {
        b.Fatal("DiveOpen failed")
    }

    handle := m.word(handleOut)
    request := params{handle, imageOut, diveLUT8, width, height, diveAutomaticStride, nullPointer}

    if m.diveAllocImageBuffer(request) != rcOK {
        b.Fatal("could not allocate a VGA buffer")
    }

    id := m.word(imageOut)
    pixels := make([]byte, width * height)

    for i := range pixels {
        pixels[i] = byte(i)
    }

    m.write(m.display.buffer(id).address, pixels)

    //WinQueryVisibleRegion commonly supplies one rectangle for the whole frame
    target := image.Rect(0, 0, width * scale, height * scale)
    m.display.blitter = diveBlitter{
        input:   diveLUT8,
        output:  diveBGR4,
        source:  image.Rect(0, 0, width, height),
        target:  target,
        visible: []image.Rectangle{target},
    }

    //prepare the current and previous frames before timing steady-state blits
    const warmupFrames = 2

    for range warmupFrames {
        if rc := m.diveBlitImage(params{handle, id, diveScreenBuffer}); rc != rcOK {
            b.Fatalf("warmup DiveBlitImage returned %#x", rc)
        }

        if release {
            m.ReleaseVideoFrame(m.Drawing)
        }
    }

    b.ReportAllocs()

    for b.Loop() {
        if rc := m.diveBlitImage(params{handle, id, diveScreenBuffer}); rc != rcOK {
            b.Fatalf("DiveBlitImage returned %#x", rc)
        }

        if release {
            m.ReleaseVideoFrame(m.Drawing)
        }
    }
}

// TestDiveRGB4 checks both directions of color conversion, the screen's
// fixed byte order and the two distinct reflection axes.
func TestDiveRGB4(t *testing.T) {
    const (
        edge        = clientDiveEdge
        origin      = clientDiveOrigin
        last        = edge - 1
        noDither    = 0 // Direct-color transfer.
        flipRows    = 1 // SETUP_BLITTER.fInvert horizontal axis.
        flipColumns = 2 // SETUP_BLITTER.fInvert vertical axis.
        source      = clientDiveRegion + rectBytes
        redRGB      = 0xea0000ff // Nonzero reserved bytes must not leak to the target.
        greenRGB    = 0xeb00ff00
        blueRGB     = 0xecff0000
        whiteRGB    = 0xedffffff
        blueBGR     = 0x000000ff
    )

    m := newAPIMachine(t)
    buffers := openClientImages(t, m)

    m.words(clientDiveImage, nullHandle)
    m.words(source, redRGB, greenRGB, blueRGB, whiteRGB)

    if callOrdinal(
        t,
        m,
        "DIVE.12",
        buffers.handle,
        clientDiveImage,
        diveRGB4,
        edge,
        edge,
        diveAutomaticStride,
        source,
    ) != rcOK {
        t.Fatal("RGB4 source was not accepted")
    }

    rgb := m.word(clientDiveImage)

    setup := func(input, output, invert int) {
        t.Helper()

        m.words(
            clientDiveSetup,
            diveTargetBytes, invert,
            input, edge, edge, origin, origin, noDither,
            output, edge, edge, origin, origin,
        )

        if m.diveSetupBlitter(params{buffers.handle, clientDiveSetup}) != rcOK {
            t.Fatal("RGB4 configuration failed")
        }
    }

    red := color.RGBA{R: byteMask, A: byteMask}
    green := color.RGBA{G: byteMask, A: byteMask}
    blue := color.RGBA{B: byteMask, A: byteMask}

    setup(diveRGB4, diveRGB4, flipRows)

    if m.diveBlitImage(params{buffers.handle, rgb, diveScreenBuffer}) != rcOK ||
        m.Drawing == nil || m.Drawing.Image.At(origin, origin) != blue ||
        m.Drawing.Image.At(origin, last) != red || m.Drawing.Image.At(last, last) != green {
        t.Fatal("RGB4 screen conversion lost row order or color channels")
    }

    setup(diveRGB4, diveBGR4, flipRows)

    if m.diveBlitImage(params{buffers.handle, rgb, buffers.from}) != rcOK ||
        m.word(m.display.images[buffers.from].address) != blueBGR {
        t.Fatal("RGB4 to BGR4 did not preserve blue or clear the reserved byte")
    }

    setup(diveBGR4, diveRGB4, flipColumns)

    bottomLeft := source + edge * divePixelBytes

    if m.diveBlitImage(params{buffers.handle, buffers.from, rgb}) != rcOK ||
        m.word(bottomLeft) != greenRGB & rgbMask || m.word(bottomLeft + divePixelBytes) != redRGB & rgbMask {
        t.Fatal("BGR4 to RGB4 did not reflect the columns")
    }
}
