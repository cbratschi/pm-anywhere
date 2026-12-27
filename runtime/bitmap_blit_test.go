package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestRetainedBitmap moves an ancestor under a suspended modal owner.
// A client height change also moves the image in top-left coordinates.
func TestRetainedBitmap(t *testing.T) {
    const (
        panel = 601
        child = 602
    )

    owner := newPresentation()
    m := &Machine{Presentation: newPresentation()}
    pixels := image.NewRGBA(image.Rect(0, 0, 5, 4))

    m.modal = &modalDialog{owner: owner, frame: 750}
    owner.bandTarget = child
    owner.parents[child] = panel
    owner.parents[panel] = owner.clientHWND
    owner.origins[child] = pair{11, 10}
    owner.origins[panel] = pair{-2, 6}
    owner.Drawing = &Drawing{
        Image: pixels,
        W:     5,
        H:     4,
    }

    m.placeChildDrawings()

    first := owner.Drawing

    if first.X != 9 || first.Y != 400 || first.Image != pixels {
        t.Fatal("incorrect position in the suspended client", first.X, first.Y)
    }

    owner.origins[panel] = pair{7, 2}
    owner.sizes[owner.clientHWND] = pair{700, 500}

    m.placeChildDrawings()

    moved := owner.Drawing

    if moved.X != 18 || moved.Y != 484 || moved.Image != pixels ||
        first.X != 9 || first.Y != 400 {
        t.Fatal("child movement changed retained pixels or earlier coordinates")
    }

    m.placeChildDrawings()

    if owner.Drawing != moved {
        t.Fatal("idle layout replaced the host snapshot")
    }

    owner.parents[panel] = child

    m.placeChildDrawings()

    if owner.Drawing != moved {
        t.Fatal("a cyclic chain displaced the image")
    }

    direct := &Drawing{Image: pixels, X: 1, Y: 3, W: 5, H: 4}
    owner.parents[panel] = owner.clientHWND

    owner.setClientDrawing(direct)
    m.placeChildDrawings()

    if owner.Drawing != direct || owner.bandTarget != 0 || owner.bandSurface != nil {
        t.Fatal("a child retained ownership of a direct client drawing")
    }
}

// TestBitmapResume draws a child in two bands across a host repaint.
// The second band must keep the first and leave the published image intact.
func TestBitmapResume(t *testing.T) {
    const child = 602

    m := newRasterMachine(t, 2, 2)
    source := image.NewRGBA(image.Rect(0, 0, 2, 1))
    target := params{child, 0, 0, rasterPage}

    m.parents[child] = m.clientHWND
    m.sizes[child] = pair{2, 2}
    m.manualFrame = true
    m.canOpenModal = true
    m.computing = true
    m.resume = func() (error, bool) {
        return nil, true
    }

    source.SetRGBA(0, 0, rasterColor(0xff0000))
    m.words(rasterPage, 0, 0)

    if m.blitChild(target, source) != 1 {
        t.Fatal("first bitmap band was rejected")
    }

    first := m.DisplayDrawing()

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    source.SetRGBA(0, 0, rasterColor(0x00ff00))
    m.words(rasterPage, 0, 1)

    if m.blitChild(target, source) != 1 {
        t.Fatal("second bitmap band was rejected")
    }

    last := m.DisplayDrawing()

    if first.Image == last.Image || packedRGB(first.Image.At(0, 0)) != 0 ||
        packedRGB(last.Image.At(0, 0)) != 0x00ff00 || packedRGB(last.Image.At(0, 1)) != 0xff0000 {
        t.Fatal("resuming a partial bitmap mutated the published image or lost a band")
    }
}

// TestBitmapRoundTrip creates a two-row memory bitmap at every advertised
// depth. The output must preserve color indices, row order and buffer guards.
func TestBitmapRoundTrip(t *testing.T) {
    const (
        header   = rasterPage
        input    = rasterPage + 1536
        output   = rasterPage + 2048
        paramsAt = rasterPage + 3072
        ps       = 607
    )

    cases := []struct {
        depth  int
        pixels []byte
    }{{
        depth:  1,
        pixels: []byte{0xa0, 0, 0, 0, 0x40, 0, 0, 0},
    }, {
        depth:  4,
        pixels: []byte{0x10, 0x10, 0, 0, 0x01, 0, 0, 0},
    }, {
        depth:  8,
        pixels: []byte{1, 0, 1, 0, 0, 1, 0, 0},
    }, {
        depth:  16,
        pixels: []byte{0, 124, 224, 3, 31, 0, 0, 0, 31, 0, 0, 124, 31, 0, 0, 0},
    }, {
        depth: 24,
        pixels: []byte{
            7, 8, 9, 10, 11, 12, 13, 14, 15, 0, 0, 0,
            21, 22, 23, 24, 25, 26, 27, 28, 29, 0, 0, 0,
        },
    }, {
        depth: 32,
        pixels: []byte{
            7, 8, 9, 0, 10, 11, 12, 0, 13, 14, 15, 0,
            21, 22, 23, 0, 24, 25, 26, 0, 27, 28, 29, 0,
        },
    }}

    m := newAPIMachine(t)

    for _, tc := range cases {
        m.words(header, 64, 3, 2, 1 | tc.depth << 16, 0)
        m.words(header + 32, 2)
        m.words(header + 64, 0x102030, 0x4070a0, 0x12345678)
        m.write(input, tc.pixels)
        m.words(output + len(tc.pixels), 0x01234567)

        id := callOrdinal(t, m, "PMGPI.598", ps, header, 4, input, header)

        if id <= 0 || callOrdinal(t, m, "PMGPI.506", ps, id) != 0 {
            t.Fatalf("failed to select %d-bit bitmap", tc.depth)
        }

        m.words(paramsAt, 64)

        if callOrdinal(t, m, "PMGPI.601", id, paramsAt) != 1 ||
            m.word(paramsAt + 12) >> 16 != tc.depth ||
            callOrdinal(t, m, "PMGPI.573", id, paramsAt) != 1 ||
            m.word(paramsAt + 8) >> 16 != tc.depth {
            t.Fatalf("guest lost the %d-bit bitmap format", tc.depth)
        }

        m.words(header + 64, 0, 0)

        if callOrdinal(t, m, "PMGPI.599", ps, 0, 2, output, header) != 2 ||
            !bytes.Equal(m.read(output, len(tc.pixels)), tc.pixels) ||
            m.word(output + len(tc.pixels)) != 0x01234567 {
            t.Fatalf("%d-bit bitmap round trip changed pixels or exceeded the output buffer", tc.depth)
        }

        if tc.depth <= 8 && (m.word(header + 64) != 0x102030 ||
            m.word(header + 68) != 0x4070a0 ||
            m.word(header + 72) != 0x12345678) {
            t.Fatalf("%d-bit bitmap ignored the requested palette length", tc.depth)
        }

        callOrdinal(t, m, "PMGPI.506", ps, 0)
        callOrdinal(t, m, "PMGPI.371", id)
    }
}

// TestBitmapTransfers copies a guest image into a memory PS and composes
// a small, masked icon in a child window using the two PM rectangle rules.
func TestBitmapTransfers(t *testing.T) {
    const (
        ptr    = rasterPage
        source = 600
        memory = 601
        target = 602
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.sizes[target] = pair{2, 1}
    src := image.NewRGBA(image.Rect(0, 0, 2, 2))

    src.SetRGBA(0, 0, rasterColor(0xffffff))
    src.SetRGBA(1, 0, rasterColor(0))
    src.SetRGBA(0, 1, rasterColor(0))
    src.SetRGBA(1, 1, rasterColor(0x0070c0))

    m.bitmaps[source] = src
    m.bitmaps[603] = image.NewRGBA(src.Rect)

    callOrdinal(t, m, "PMGPI.506", memory, 603)
    m.words(ptr, 0, 0, 1, 1, 0, 0, 2, 2)

    if callOrdinal(t, m, "PMGPI.557", memory, source, 4, ptr, 0xcc, 2) != 1 ||
        !bytes.Equal(m.bitmaps[603].(*image.RGBA).Pix, src.Pix) {
        t.Fatal("world-coordinate copy omitted an edge")
    }

    m.rectMark(target, 0, 0, 2, 1, 0xa0b0c0)
    m.words(ptr, 0, 0, 2, 1, 0, 1, 2, 2)

    if callOrdinal(t, m, "PMGPI.355", target, memory, 4, ptr, 0x88, 2) != 1 {
        t.Fatal("mask copy failed")
    }

    m.words(ptr + 16, 0, 0, 2, 1)

    if callOrdinal(t, m, "PMGPI.355", target, memory, 4, ptr, 0xee, 2) != 1 ||
        m.markColor(target, 0, 0) != 0xa0b0c0 || m.markColor(target, 1, 0) != 0x0070c0 {
        t.Fatal("masked composition lost the background or the original foreground")
    }

    m.words(ptr, 0, 0, 1, 1, 0, 0, 2, 2)

    if callOrdinal(t, m, "PMGPI.355", memory, memory, 4, ptr, 0xcc, 0) != 1 ||
        packedRGB(m.bitmaps[603].At(0, 1)) != 0xffffff {
        t.Fatal("overlapping BBO_OR copy used the overwritten source")
    }

    m.words(ptr, 0, 0, 0x7fffffff, 1)

    if callOrdinal(t, m, "PMGPI.557", memory, source, 4, ptr, 0xcc, 2) != 0 {
        t.Fatal("accepted an unbounded destination extent")
    }
}

// TestBitmapPattern uses one local bitmap ID for GpiBox and a two-point
// ROP_PATINVERT. Neither operation should consume an implicit source.
func TestBitmapPattern(t *testing.T) {
    const (
        ptr    = rasterPage
        h      = 610
        target = 611
        tile   = 612
    )

    m := newAPIMachine(t)
    dst := image.NewRGBA(image.Rect(0, 0, 5, 3))
    src := image.NewRGBA(image.Rect(0, 0, 2, 2))

    src.SetRGBA(0, 0, rasterColor(0xff0000))
    src.SetRGBA(1, 0, rasterColor(0x00ff00))
    src.SetRGBA(0, 1, rasterColor(0x0000ff))
    src.SetRGBA(1, 1, rasterColor(0x808080))

    m.bitmaps[target] = dst
    m.bitmaps[tile] = src

    callOrdinal(t, m, "PMGPI.506", h, target)
    m.words(ptr, 1, 1)

    if callOrdinal(t, m, "PMGPI.508", h, tile, 12) != 1 ||
        callOrdinal(t, m, "PMGPI.508", h, tile, 13) != 0 ||
        callOrdinal(t, m, "PMGPI.543", h, 12) != 1 ||
        callOrdinal(t, m, "PMGPI.542", h, ptr) != 1 {
        t.Fatal("could not select a unique local bitmap pattern")
    }

    m.words(ptr, 4, 2)

    if callOrdinal(t, m, "PMGPI.356", h, 1, ptr, 0, 0) != 1 ||
        packedRGB(dst.At(0, 2)) != 0x00ff00 ||
        packedRGB(dst.At(1, 1)) != 0x0000ff ||
        packedRGB(dst.At(3, 0)) != 0xff0000 ||
        packedRGB(dst.At(4, 1)) != 0x808080 {
        t.Fatal("pattern phase or GPI orientation is incorrect")
    }

    m.words(ptr, 0, 0, 2, 2)

    if callOrdinal(t, m, "PMGPI.355", h, 0, 2, ptr, 0xcc, 0) != 0 ||
        callOrdinal(t, m, "PMGPI.355", h, 0, 2, ptr, 0x5a, 0) != 1 ||
        packedRGB(dst.At(0, 2)) != 0 ||
        packedRGB(dst.At(1, 1)) != 0 ||
        packedRGB(dst.At(4, 1)) != 0x808080 {
        t.Fatal("pattern inversion did not honor the two-point target")
    }

    if callOrdinal(t, m, "PMGPI.371", tile) != 0 ||
        callOrdinal(t, m, "PMGPI.378", h, 12) != 1 ||
        callOrdinal(t, m, "PMGPI.543", h, 12) != 0 ||
        callOrdinal(t, m, "PMGPI.371", tile) != 1 {
        t.Fatal("bitmap tag lifetime does not match the local set ID")
    }
}

// TestTreeBitmapMetrics checks that the two GPI queries describe the same
// monochrome cell even when the caller reuses an extended header buffer.
func TestTreeBitmapMetrics(t *testing.T) {
    const header = rasterPage

    m := newRasterMachine(t, 32, 32)

    for _, id := range []int{18, 19} {
        bitmap := m.winGetSysBitmap(params{1, id})
        request := params{bitmap, header}

        m.words(header, 64, 0, 0, 0)

        if m.gpiQueryBitmapParameters(request) != 1 ||
            m.word(header) != 12 || m.word(header + 4) != 16 | 16 << 16 ||
            m.word(header + 8) != 1 | 1 << 16 {
            t.Fatalf("invalid core header for tree bitmap %d", id)
        }

        m.words(header, 64, 0, 0, 0)

        if m.gpiQueryBitmapInfoHeader(request) != 1 ||
            m.word(header) != 64 || m.word(header + 4) != 16 ||
            m.word(header + 8) != 16 || m.word(header + 12) != 1 | 1 << 16 {
            t.Fatalf("invalid extended header for tree bitmap %d", id)
        }
    }
}

// TestTreeBitmapColors clips the central seven pixels of a sign and doubles
// them on a memory surface. Switching the colors must also repaint the gaps.
func TestTreeBitmapColors(t *testing.T) {
    const (
        source = rasterPage
        dest   = source + 16
        green  = 0x00ff00
        red    = 0xff0000
    )

    m := newRasterMachine(t, 20, 20)
    request := params{m.clientHWND, treePlus, source, dest, 4, 2, 4}

    m.putGPIRect(source, image.Rect(6, 3, 13, 10))
    m.putGPIRect(dest, image.Rect(2, 4, 16, 18))

    if m.winDrawBitmap(request) != pmTrue {
        t.Fatal("unable to draw tree plus")
    }

    pixels := m.surface.image

    if packedRGB(pixels.At(8, 2)) != green || packedRGB(pixels.At(15, 9)) != green ||
        packedRGB(pixels.At(7, 7)) != red || pixels.RGBAAt(16, 9).A != 0 {
        t.Fatal("source crop, stretch or foreground color changed")
    }

    const invertBitmap = 0x0001 // DBM_INVERT swaps the foreground and background.

    request[1] = treeMinus
    request[6] |= invertBitmap

    if m.winDrawBitmap(request) != pmTrue || packedRGB(pixels.At(9, 8)) != red ||
        packedRGB(pixels.At(8, 2)) != green || packedRGB(pixels.At(7, 7)) != green {
        t.Fatal("inverted minus left stale pixels")
    }
}
