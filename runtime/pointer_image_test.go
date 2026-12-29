package pm

import (
    "bytes"
    "image"
    "image/color"
    "testing"
)

// requireOriginalPointer compares the guest's requested cursor with its
// embedded 32-pel pointer, including the screen-relative hotspot.
func requireOriginalPointer(t *testing.T, m *Machine, id, x, y, solid int) {
    t.Helper()

    const side = 32 // Full-size RT_POINTER entries in the guest fixtures.

    pixels, hotspot := m.PointerImage()

    if m.PointerHandle() != resourcePointerBase + id || m.SystemCursor() != "" ||
        m.PointerInversion() != nil || pixels == nil || pixels.Bounds().Size() != image.Pt(side, side) ||
        hotspot != image.Pt(x, y) {
        t.Fatalf("pointer %#x, hotspot %v, system cursor %q", m.PointerHandle(), hotspot, m.SystemCursor())
    }

    opaque := 0

    for row := range side {
        for column := range side {
            if pixels.RGBAAt(column, row).A == byteMask {
                opaque++
            }
        }
    }

    if opaque != solid {
        t.Fatalf("pointer %d has %d solid pels, want %d", id, opaque, solid)
    }

    original, _ := m.Image.colorIcon(id, true).(*image.RGBA)

    if original != nil && !bytes.Equal(original.Pix, pixels.Pix) {
        t.Fatalf("pointer %d changed the original palette or transparency", id)
    }
}

// TestPointerLinks verifies that a guest can reuse the same custom pointer
// on a toolbar and a document without a text color or window class hint.
func TestPointerLinks(t *testing.T) {
    const (
        width     = 740 // Keep the stock help layout at the test client size.
        height    = 408
        linkID    = 100 // Original CP resource used by the registration link.
        hotspotX  = 12
        hotspotY  = 9
        solidPels = 202
        insideX   = 2 // Move inside the first letter.
        insideY   = 3
        captionX  = 10 // Address label above the client.
        captionY  = -11
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    if err := m.EnterAddress("about:help"); err != nil {
        t.Fatal(err)
    }

    line := browserLine(t, m, "Registration")

    for _, point := range []image.Point{image.Pt(line.Left() + insideX, line.Y + insideY), image.Pt(captionX, captionY)} {
        if _, err := m.MovePointer(point.X, point.Y); err != nil {
            t.Fatal(err)
        }

        requireOriginalPointer(t, m, linkID, hotspotX, hotspotY, solidPels)
    }

    button := browserButton(t, m, browserHomeID)

    if err := m.ToolbarPointer(button, "enter", insideX, insideY); err != nil ||
        m.PointerHandle() == resourcePointerBase + linkID {
        t.Fatalf("link cursor remained over an unrelated toolbar control: %v", err)
    }
}

// TestPointerSystem distinguishes explicitly assigned SPTR_ARROW from an
// inherited cursor and verifies the predefined PMWIN.H shape mappings.
func TestPointerSystem(t *testing.T) {
    m := newAPIMachine(t)
    shapes := map[int]string{
        sptrArrow:    "default",
        sptrText:     "text",
        sptrWait:     "wait",
        sptrMove:     "move",
        sptrSize:     "move",
        sptrSizeNWSE: "nwse-resize",
        sptrSizeNESW: "nesw-resize",
        sptrSizeWE:   "ew-resize",
        sptrSizeNS:   "ns-resize",
        sptrIllegal:  "not-allowed",
    }

    if m.PointerHandle() != nullHandle || m.SystemCursor() != "" {
        t.Fatal("inherited cursor was replaced without a PM request")
    }

    for id, name := range shapes {
        handle := callOrdinal(t, m, "PMWIN.828", hwndDesktop, id, pmFalse)

        callOrdinal(t, m, "PMWIN.866", hwndDesktop, handle)

        pixels, _ := m.PointerImage()

        if m.PointerHandle() != handle || m.SystemCursor() != name || pixels != nil || m.PointerInversion() != nil {
            t.Fatalf("SPTR %d returned %q, want %q", id, m.SystemCursor(), name)
        }
    }
}

// TestPointerBitmap uses a GPI mask with black, white, transparent and
// inverse pels in that order. It then combines the mask with a color image
// and releases both source bitmaps before selecting the created pointers.
func TestPointerBitmap(t *testing.T) {
    const (
        initialize = 0x0004 // CBM_INIT
        maskRows   = 2 * bitmapTestHeight
        hotX       = 1
        hotY       = 0 // Lower-left origin in POINTERINFO.
        screenY    = bitmapTestHeight - 1
        inverseX   = 3 // Rightmost pel of the four-pel truth table.
        inverseY   = 0 // Top row in host coordinates.
    )

    m := newAPIMachine(t)
    h, _ := bitmapTestSpace(t, m, bitmapBGR)

    bitmapTestFormat(m, bitmapTestWidth, maskRows, maskDepth)
    m.words(bitmapTestInfo + extendedHeaderBytes, bitmapTestBlack, rgbMask)

    //bottom-up XOR rows followed by bottom-up AND rows
    m.words(bitmapTestPixels, 0, 0, 0x50, 0xf0, 0xf0, 0x30)

    mask := callOrdinal(t, m, "PMGPI.598", h, bitmapTestInfo, initialize, bitmapTestPixels, bitmapTestInfo)
    mono := callOrdinal(t, m, "PMWIN.717", hwndDesktop, mask, pmTrue, hotX, hotY)

    bitmapTestFormat(m, bitmapTestWidth, bitmapTestHeight, bitmapBGRX)

    for row := range bitmapTestHeight {
        m.words(
            bitmapTestPixels + row * bitmapTestWidth * dwordBytes,
            bitmapTestRed,
            bitmapTestBlue,
            bitmapTestGreen,
            bitmapTestGreen,
        )
    }

    colors := callOrdinal(t, m, "PMGPI.598", h, bitmapTestInfo, initialize, bitmapTestPixels, bitmapTestInfo)

    m.words(bitmapTestOut, pmTrue, hotX, hotY, mask, colors, nullHandle, nullHandle)

    custom := callOrdinal(t, m, "PMWIN.942", hwndDesktop, bitmapTestOut)

    if mono == nullHandle || custom == nullHandle || mono == custom {
        t.Fatalf("creating pointers failed with mask %d, colors %d", mask, colors)
    }

    if callOrdinal(t, m, "PMWIN.717", hwndDesktop, nullHandle, pmTrue, hotX, hotY) != nullHandle ||
        callOrdinal(t, m, "PMWIN.942", hwndDesktop, bitmapTestInvalid) != nullHandle {
        t.Fatal("an invalid mask or POINTERINFO created a pointer")
    }

    m.words(bitmapTestOut + pointerColor * dwordBytes, mask)

    if callOrdinal(t, m, "PMWIN.942", hwndDesktop, bitmapTestOut) != nullHandle {
        t.Fatal("accepted a color bitmap with the full mask height")
    }

    if callOrdinal(t, m, "PMGPI.371", mask) != pmTrue || callOrdinal(t, m, "PMGPI.371", colors) != pmTrue {
        t.Fatal("source bitmaps were retained by the pointer")
    }

    for _, handle := range []int{mono, custom} {
        callOrdinal(t, m, "PMWIN.866", hwndDesktop, handle)

        pixels, hotspot := m.PointerImage()
        inverse := m.PointerInversion()
        first, second := bitmapTestBlack, rgbMask

        if handle == custom {
            first, second = bitmapTestRed, bitmapTestBlue
        }

        if pixels == nil || hotspot != image.Pt(hotX, screenY) || inverse == nil ||
            inverse.AlphaAt(inverseX, inverseY).A != byteMask ||
            packedRGB(pixels.At(0, 0)) != first || packedRGB(pixels.At(1, 0)) != second ||
            pixels.RGBAAt(2, 0) != (color.RGBA{}) || pixels.RGBAAt(3, 0) != (color.RGBA{}) {
            t.Fatalf("pointer %d lost mask or hotspot information", handle)
        }

        if callOrdinal(t, m, "PMWIN.822", handle, bitmapTestOut) != pmTrue ||
            m.word(bitmapTestOut + pointerHotY * dwordBytes) != hotY ||
            m.word(bitmapTestOut + pointerMask * dwordBytes) != mask {
            t.Fatalf("pointer %d lost its original POINTERINFO", handle)
        }

        if callOrdinal(t, m, "PMWIN.727", handle) != pmTrue || m.PointerHandle() != nullHandle {
            t.Fatal("destroying a selected pointer did not clear it")
        }
    }
}

// TestPointerArray checks the packed BITMAPARRAYFILEHEADER and absolute
// pixel offset independently from the caller-supplied GPI bitmap path.
func TestPointerArray(t *testing.T) {
    const (
        id           = 0x9123 // Synthetic high resource ID.
        width        = 4
        maskHeight   = 8
        bottomX      = 1 // The resource and POINTERINFO use PM coordinates.
        bottomY      = 2
        topY         = 1
        maskWidthAt  = dwordBytes     // BITMAPINFOHEADER2.cx
        maskHeightAt = 2 * dwordBytes // BITMAPINFOHEADER2.cy
        lastByte     = 1              // Truncate the final padded mask row.
    )

    //the top row exercises the four AND and XOR combinations
    file := []byte{
        'B', 'A', 40, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        'P', 'T', 26, 0, 0, 0, 1, 0, 2, 0, 46, 0, 0, 0,
        12, 0, 0, 0, 4, 0, 8, 0, 1, 0, 1, 0,
        0, 0, 0, 255, 255, 255,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x50, 0, 0, 0,
        0xf0, 0, 0, 0, 0xf0, 0, 0, 0, 0xf0, 0, 0, 0, 0x30, 0, 0, 0,
    }
    m := newAPIMachine(t)
    m.Image.resources = map[resourceID][]byte{{rtPointer, id}: file}
    handle := callOrdinal(t, m, "PMWIN.780", hwndDesktop, nullHandle, id)

    if handle == nullHandle || callOrdinal(t, m, "PMWIN.822", handle, bitmapTestOut) != pmTrue ||
        m.word(bitmapTestOut + pointerHotX * dwordBytes) != bottomX ||
        m.word(bitmapTestOut + pointerHotY * dwordBytes) != bottomY ||
        m.word(bitmapTestOut + pointerColor * dwordBytes) != nullHandle {
        t.Fatal("pointer array header displaced the selected entry's hotspot or mask")
    }

    mask := m.word(bitmapTestOut + pointerMask * dwordBytes)

    m.words(bitmapTestInfo, extendedHeaderBytes)

    if callOrdinal(t, m, "PMGPI.601", mask, bitmapTestInfo) != pmTrue ||
        m.word(bitmapTestInfo + maskWidthAt) != width || m.word(bitmapTestInfo + maskHeightAt) != maskHeight {
        t.Fatal("mask dimensions were read from the array header")
    }

    copyHandle := callOrdinal(t, m, "PMWIN.942", hwndDesktop, bitmapTestOut)

    for _, h := range []int{handle, copyHandle} {
        callOrdinal(t, m, "PMWIN.866", hwndDesktop, h)

        pixels, hotspot := m.PointerImage()
        inverse := m.PointerInversion()

        if pixels == nil || hotspot != image.Pt(bottomX, topY) || inverse == nil ||
            inverse.AlphaAt(3, 0).A != byteMask || pixels.RGBAAt(0, 0).A != byteMask ||
            packedRGB(pixels.At(1, 0)) != rgbMask || pixels.RGBAAt(2, 0).A != 0 {
            t.Fatalf("incorrect top row or hotspot in array pointer %d", h)
        }
    }

    if readPointerPlane(file[:len(file) - lastByte]).side != 0 {
        t.Fatal("accepted a truncated pointer mask")
    }
}
