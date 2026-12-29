package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestBitmapUpload places two bottom-up rows into a three-row bitmap.
// The last request extends past the top and consumes only one remaining row.
func TestBitmapUpload(t *testing.T) {
    const (
        middle = 1 // The first row above the untouched bottom row.
        rows   = 2
        stride = bitmapTestWidth * dwordBytes // Four BGRX pels have no extra padding.
        top    = bitmapTestHeight - 1
    )

    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapBGR)

    bitmapTestFormat(m, bitmapTestWidth, rows, bitmapBGRX)
    m.words(bitmapTestPixels,
        bitmapTestRed, bitmapTestGreen, bitmapTestBlue, rgbMask,
        bitmapTestGreen, bitmapTestBlue, rgbMask, bitmapTestRed,
    )

    if got := callOrdinal(t, m, "PMGPI.602", h, middle, rows, bitmapTestPixels, bitmapTestInfo); got != rows {
        t.Fatalf("set %d rows, want %d, PM error %#x", got, rows, m.takePMError(false))
    }

    if packedRGB(m.bitmaps[id].At(0, 0)) != bitmapTestGreen ||
        packedRGB(m.bitmaps[id].At(0, 1)) != bitmapTestRed ||
        packedRGB(m.bitmaps[id].At(0, 2)) != bitmapTestBlack {
        t.Fatal("the scan origin or source format conversion is wrong")
    }

    //only the first input row fits both the guest page and the output bitmap
    lastRow := bitmapTestInvalid - stride

    m.write(lastRow, m.read(bitmapTestPixels, stride))

    if got := callOrdinal(t, m, "PMGPI.602", h, top, rows, lastRow, bitmapTestInfo); got != rows - 1 {
        t.Fatalf("set %d rows at the top edge", got)
    }

    bitmapTestFormat(m, bitmapTestWidth, bitmapTestHeight, bitmapBGRX)

    if got := callOrdinal(t, m, "PMGPI.599", h, firstScan, bitmapTestHeight, bitmapTestOut, bitmapTestInfo); got != bitmapTestHeight {
        t.Fatalf("read %d bitmap rows", got)
    }

    want := append(make([]byte, stride), bytes.Repeat(m.read(bitmapTestPixels, stride), rows)...)

    if !bytes.Equal(m.read(bitmapTestOut, len(want)), want) {
        t.Fatal("partial replacement changed a neighboring row")
    }
}

// TestBitmapUploadIndexed checks a four-bit palette, high-nibble-first
// ordering and DWORD padding. A changed source palette maps to existing
// destination colors on a partial upload.
func TestBitmapUploadIndexed(t *testing.T) {
    const (
        usedAt  = bitmapTestInfo + 32 // BITMAPINFOHEADER2.cclrUsed.
        palette = bitmapTestInfo + extendedHeaderBytes
        colors  = 2 // Two RGB2 entries in the transfer.
        oneRow  = 1
        stride  = dwordBytes // Two packed bytes plus two padding bytes.
    )

    m := newAPIMachine(t)
    h, _ := bitmapTestSpace(t, m, bitmapVGA)
    data := []byte{0x10, 0x01, 0, 0, 0x11, 0x00, 0, 0, 0x01, 0x10, 0, 0}

    m.words(usedAt, colors)
    m.words(palette, bitmapTestRed, bitmapTestBlue)
    m.write(bitmapTestPixels, data)

    if callOrdinal(t, m, "PMGPI.602", h, firstScan, bitmapTestHeight, bitmapTestPixels, bitmapTestInfo) != bitmapTestHeight {
        t.Fatal("indexed upload failed")
    }

    m.words(palette, bitmapTestBlue, bitmapTestRed)

    if callOrdinal(t, m, "PMGPI.602", h, firstScan, oneRow, bitmapTestPixels, bitmapTestInfo) != oneRow ||
        callOrdinal(t, m, "PMGPI.599", h, firstScan, bitmapTestHeight, bitmapTestOut, bitmapTestInfo) != bitmapTestHeight {
        t.Fatal("indexed replacement or readback failed")
    }

    copy(data[:stride], []byte{0x01, 0x10, 0, 0})

    if !bytes.Equal(m.read(bitmapTestOut, len(data)), data) ||
        m.word(palette) != bitmapTestRed || m.word(palette + dwordBytes) != bitmapTestBlue {
        t.Fatal("indexed scan data or palette did not survive a partial replacement")
    }
}

// bitmapDrawArgs supplies a two-by-two BGR source and a four-by-two
// inclusive target. The right and upper edges of the source are exclusive.
func bitmapDrawArgs(m *Machine, h int) params {
    const (
        side        = 2
        screenRight = bitmapTestWidth - 1
        screenTop   = side - 1
    )

    bitmapTestFormat(m, side, side, bitmapBGR)
    m.words(bitmapTestPoints, 0, 0, screenRight, screenTop, 0, 0, side, side)

    //bottom row red/blue, top row green/white, with padding to each DWORD
    m.write(bitmapTestPixels, []byte{
        0, 0, 255, 255, 0, 0, 0, 0,
        0, 255, 0, 255, 255, 255, 0, 0,
    })

    return params{h, bitmapTestPixels, bitmapTestInfo, bitmapPointCount, bitmapTestPoints, ropSourceCopy, bboIgnore}
}

// TestBitmapDrawBits checks stretching, inclusive edges, field clipping
// and source-independent ROPs without synthesizing a guest bitmap handle.
func TestBitmapDrawBits(t *testing.T) {
    const (
        field  = bitmapTestPoints + bitmapPointCount * pointBytes
        invert = 0x55 // ROP_DSTINVERT needs neither source bits nor a pattern.
    )

    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapBGR)
    args := bitmapDrawArgs(m, h)
    want := [][]int{
        {bitmapTestBlack, bitmapTestGreen, rgbMask, bitmapTestBlack},
        {bitmapTestBlack, bitmapTestRed, bitmapTestBlue, bitmapTestBlack},
    }

    m.words(field, 1, 0, 2, 1)

    if callOrdinal(t, m, "PMGPI.526", h, field) != pmTrue ||
        callOrdinal(t, m, "PMGPI.603", args[:]...) != pmTrue || len(m.bitmaps) != 1 {
        t.Fatalf("clipped draw failed with %#x", m.takePMError(false))
    }

    for y, row := range want {
        for x, rgb := range row {
            if got := packedRGB(m.bitmaps[id].At(x, y + 1)); got != rgb {
                t.Fatalf("device row %d, column %d, got %#x, want %#x", y, x, got, rgb)
            }
        }
    }

    args[1], args[2], args[5] = nullPointer, nullPointer, invert

    if m.gpiDrawBits(args) != pmTrue || packedRGB(m.bitmaps[id].At(1, 2)) != rgbMask ^ bitmapTestRed {
        t.Fatal("source-independent destination inversion failed")
    }
}

// TestBitmapDrawRetention checks that the retained source is isolated from
// later guest edits and that deleting the segment restores its storage quota.
func TestBitmapDrawRetention(t *testing.T) {
    const segment = 52 // Arbitrary nonzero segment identifier.

    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapBGR)
    args := bitmapDrawArgs(m, h)
    original := m.pictureBudget

    if callOrdinal(t, m, "PMGPI.522", h, retainOnly) != pmTrue ||
        callOrdinal(t, m, "PMGPI.408", h, segment) != pmTrue ||
        m.gpiDrawBits(args) != pmTrue ||
        callOrdinal(t, m, "PMGPI.361", h) != pmTrue ||
        packedRGB(m.bitmaps[id].At(0, 2)) != bitmapTestBlack {
        t.Fatal("retained-only transfer painted the target immediately")
    }

    m.write(bitmapTestPixels, make([]byte, bitmapTestWidth * dwordBytes))
    m.words(bitmapTestPoints, 0, 0, 0, 0)

    if callOrdinal(t, m, "PMGPI.383", h, segment) != pmTrue ||
        packedRGB(m.bitmaps[id].At(0, 2)) != bitmapTestRed ||
        callOrdinal(t, m, "PMGPI.376", h, segment) != pmTrue ||
        m.pictureBudget != original {
        t.Fatal("retained transfer lost its source pixels or leaked quota")
    }
}

// TestBitmapUploadInvalid checks stale handles, byte alignment, bad row
// limits, truncated tables, invalid rectangles and unchanged output on error.
func TestBitmapUploadInvalid(t *testing.T) {
    const (
        negative   = -1 // Signed LONG below the permitted range.
        badStyle   = 3  // BBO_OR, BBO_AND and BBO_IGNORE are mutually exclusive.
        truncated  = bitmapTestInvalid - dwordBytes
        invalidROP = byteMask + 1
    )

    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapBGR)
    before := image.NewRGBA(m.bitmaps[id].Bounds())

    copy(before.Pix, m.bitmaps[id].(*image.RGBA).Pix)

    upload := params{h, firstScan, bitmapTestHeight, bitmapTestPixels, bitmapTestInfo}
    bad := upload
    bad[1] = negative

    checkGPIError(t, m, m.gpiSetBitmapBits(bad), gpiAltError, pmerrInvScanStart)

    bad = upload
    bad[2] = negative

    checkGPIError(t, m, m.gpiSetBitmapBits(bad), gpiAltError, pmerrInvLengthOrCount)

    bad = upload

    bad[3]++

    checkGPIError(t, m, m.gpiSetBitmapBits(bad), gpiAltError, pmerrParameterRange)

    bad[3] = truncated

    checkGPIError(t, m, m.gpiSetBitmapBits(bad), gpiAltError, pmerrParameterRange)

    m.words(truncated, extendedHeaderBytes)

    bad = upload
    bad[4] = truncated

    checkGPIError(t, m, m.gpiSetBitmapBits(bad), gpiAltError, pmerrInvInfoTable)
    checkGPIError(t, m, m.gpiSetBitmapBits(params{m.clientHWND}), gpiAltError, pmerrIncorrectDCType)

    args := bitmapDrawArgs(m, h)
    bad = args

    bad[3]--

    checkGPIError(t, m, m.gpiDrawBits(bad), pmFalse, pmerrInvLengthOrCount)

    bad = args
    bad[5] = invalidROP

    checkGPIError(t, m, m.gpiDrawBits(bad), pmFalse, pmerrInvBitBltMix)

    bad = args
    bad[6] = badStyle

    checkGPIError(t, m, m.gpiDrawBits(bad), pmFalse, pmerrInvBitBltStyle)

    m.words(bitmapTestPoints, 2, 1, 1, 0)

    checkGPIError(t, m, m.gpiDrawBits(args), pmFalse, pmerrInvRect)

    if !bytes.Equal(m.bitmaps[id].(*image.RGBA).Pix, before.Pix) {
        t.Fatal("a failed upload changed target pixels")
    }

    m.gpiSetBitmap(params{h, nullHandle})

    checkGPIError(t, m, m.gpiSetBitmapBits(upload), gpiAltError, pmerrNoBitmapSelected)
}
