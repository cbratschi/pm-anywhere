package pm

import (
    "image"
    "testing"
)

// bitmapTestInfo and adjacent guest buffers are disjoint and DWORD-aligned.
// Leave space for a complete 256-entry RGB2 table after the extended header.
const (
    bitmapTestInfo    = rasterPage
    bitmapTestPixels  = bitmapTestInfo + extendedHeaderBytes + (1 << bitmapIndexed) * dwordBytes
    bitmapTestOut     = bitmapTestPixels + apiSurfaceExtent * dwordBytes
    bitmapTestPoints  = bitmapTestOut + apiSurfaceExtent * dwordBytes
    bitmapTestInvalid = rasterPage + page // First unmapped byte beyond the private guest page.
    bitmapTestWidth   = 4                 // One complete DWORD in an 8-bit row.
    bitmapTestHeight  = 3                 // Distinguish bottom, middle and top rows.
    bitmapTestBlack   = 0x000000
    bitmapTestRed     = 0xff0000
    bitmapTestBlue    = 0x0000ff
    bitmapTestGreen   = 0x00ff00
)

// bitmapTestFormat writes a packed BITMAPINFOHEADER2 in the guest.
func bitmapTestFormat(m *Machine, width, height, depth int) {
    const onePlane = 1 // cPlanes for an uncompressed packed image.

    m.write(bitmapTestInfo, make([]byte, extendedHeaderBytes))
    m.words(bitmapTestInfo, extendedHeaderBytes, width, height, onePlane | depth << wordBits)
}

// bitmapTestSpace opens a real virtual memory DC, creates a matching PS
// and selects a small uninitialized bitmap through the public entry points.
func bitmapTestSpace(t *testing.T, m *Machine, depth int) (int, int) {
    t.Helper()

    const (
        anchor      = 1 // Synthetic HAB.
        createEmpty = 0 // No CBM_INIT.
        flags       = longFormat | pagePixels | associateDevice
    )

    dc := callOrdinal(t, m, "PMGPI.610", anchor, memoryDevice)
    h := callOrdinal(t, m, "PMGPI.369", anchor, dc, nullPointer, flags)

    bitmapTestFormat(m, bitmapTestWidth, bitmapTestHeight, depth)

    id := callOrdinal(t, m, "PMGPI.598", h, bitmapTestInfo, createEmpty)

    if dc == deviceError || h == nullHandle || id == nullHandle ||
        callOrdinal(t, m, "PMGPI.506", h, id) != nullHandle {
        t.Fatalf("creating %d-bit memory bitmap failed", depth)
    }

    return h, id
}

// TestBitmapDimensions verifies that 0.1 mm metadata belongs to the
// HBITMAP, survives selection changes, and cannot change its pixel extent.
func TestBitmapDimensions(t *testing.T) {
    const (
        widthMM10  = 2100 // Width and height of A4 in tenths of a millimeter.
        heightMM10 = 2970
        guard      = 0x563412ab
        truncated  = bitmapTestInvalid - dwordBytes
    )

    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapBGR)
    _, second := bitmapTestSpace(t, m, bitmapBGR)

    m.words(bitmapTestOut, guard, guard, guard)

    if callOrdinal(t, m, "PMGPI.426", id, bitmapTestOut) != pmTrue ||
        m.gpiPoint(bitmapTestOut) != (pair{}) || m.word(bitmapTestOut + pointBytes) != guard {
        t.Fatal("unset physical dimensions did not clear exactly one SIZEL")
    }

    m.words(bitmapTestPixels, widthMM10, heightMM10)

    if callOrdinal(t, m, "PMGPI.507", id, bitmapTestPixels) != pmTrue ||
        callOrdinal(t, m, "PMGPI.506", h, nullHandle) != id ||
        callOrdinal(t, m, "PMGPI.426", second, bitmapTestOut) != pmTrue ||
        m.gpiPoint(bitmapTestOut) != (pair{}) {
        t.Fatal("setting physical dimensions changed another bitmap")
    }

    m.words(truncated, guard)

    checkGPIError(t, m, m.gpiSetBitmapDimension(params{id, truncated}), pmFalse, pmerrParameterRange)
    checkGPIError(t, m, m.gpiQueryBitmapDimension(params{id, truncated}), pmFalse, pmerrParameterRange)

    if m.word(truncated) != guard || callOrdinal(t, m, "PMGPI.426", id, bitmapTestOut) != pmTrue ||
        m.gpiPoint(bitmapTestOut) != (pair{widthMM10, heightMM10}) ||
        m.bitmaps[id].Bounds().Size() != image.Pt(bitmapTestWidth, bitmapTestHeight) {
        t.Fatal("failed access changed pixels, dimensions or guest output")
    }

    if callOrdinal(t, m, "PMGPI.371", id) != pmTrue || len(m.bitmapSizes) != 0 {
        t.Fatal("deleted bitmap retained physical dimensions")
    }

    checkGPIError(t, m, m.gpiQueryBitmapDimension(params{id, bitmapTestOut}), pmFalse, pmerrInvHBitmap)
    checkGPIError(t, m, m.gpiSetBitmapDimension(params{id, bitmapTestOut}), pmFalse, pmerrInvHBitmap)
}

// TestBitmapNearestColor distinguishes physical RGB from the PS's logical
// table and checks both reset and nonreset colors on a monochrome device.
func TestBitmapNearestColor(t *testing.T) {
    const (
        sample     = 0x314159
        nearRed    = 0xfe0101
        offWhite   = 0xfffffe
        highBit    = 1 << bitmapBGR // The first bit outside a packed RGB value.
        badOption  = 1              // All option bits are reserved.
        roundedRGB = 0x31425a       // Nearest expanded RGB555 channels for sample.
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    if callOrdinal(t, m, "PMGPI.469", h, noColorOptions, sample) != sample ||
        callOrdinal(t, m, "PMGPI.439", h, noColorOptions, nearRed) != clrRed {
        t.Fatal("logical color index and physical RGB queries were conflated")
    }

    mono, _ := bitmapTestSpace(t, m, bitmapMono)
    vga, _ := bitmapTestSpace(t, m, bitmapVGA)
    high, _ := bitmapTestSpace(t, m, bitmapRGB555)

    if callOrdinal(t, m, "PMGPI.469", mono, noColorOptions, rgbMask) != rgbMask ||
        callOrdinal(t, m, "PMGPI.469", mono, noColorOptions, offWhite) != bitmapTestBlack ||
        callOrdinal(t, m, "PMGPI.469", vga, noColorOptions, nearRed) != bitmapTestRed ||
        callOrdinal(t, m, "PMGPI.469", high, noColorOptions, sample) != roundedRGB {
        t.Fatal("physical color did not respect the selected device depth")
    }

    checkGPIError(t, m, m.gpiQueryNearestColor(params{nullHandle}), gpiAltError, pmerrInvHPS)
    checkGPIError(t, m, m.gpiQueryNearestColor(params{h, badOption}), gpiAltError, pmerrInvColorOptions)
    checkGPIError(t, m, m.gpiQueryNearestColor(params{h, noColorOptions, highBit}), gpiAltError, pmerrInvRGBColor)
}
