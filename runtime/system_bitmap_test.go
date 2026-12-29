package pm

import "testing"

// TestBitmapSystemLifetime obtains two distinct system copies across a
// frame switch. Header queries and deletion use the public PM ordinals.
func TestBitmapSystemLifetime(t *testing.T) {
    const (
        onePlane     = 1 // BITMAPINFOHEADER.cPlanes.
        atlasColumns = 4 // Four states and three rows of 13-pel indicators.
        atlasRows    = 3
        cell         = 13
    )

    cases := []struct {
        index, width, height, depth int
    }{
        {sbmpTreePlus, treeBitmapSize, treeBitmapSize, bitmapMono},
        {sbmpTreeMinus, treeBitmapSize, treeBitmapSize, bitmapMono},
        {sbmpComboDown, comboCell, comboCell, bitmapMono},
        {sbmpCheckBoxes, atlasColumns * cell, atlasRows * cell, bitmapVGA},
    }

    for _, tc := range cases {
        m := newAPIMachine(t)
        first := callOrdinal(t, m, "PMWIN.760", hwndDesktop, tc.index)

        m.pushFrame()

        second := callOrdinal(t, m, "PMWIN.760", hwndDesktop, tc.index)

        if first == nullHandle || second == nullHandle || first == second {
            t.Fatalf("SBMP %d returned %#x and %#x", tc.index, first, second)
        }

        m.words(bitmapTestInfo, extendedHeaderBytes)

        if callOrdinal(t, m, "PMGPI.601", first, bitmapTestInfo) != pmTrue ||
            m.word(bitmapTestInfo + dwordBytes) != tc.width ||
            m.word(bitmapTestInfo + 2 * dwordBytes) != tc.height ||
            m.word(bitmapTestInfo + 3 * dwordBytes) != onePlane | tc.depth << wordBits {
            t.Fatalf("SBMP %d lost its extended header", tc.index)
        }

        if callOrdinal(t, m, "PMGPI.371", first) != pmTrue {
            t.Fatal("could not delete a suspended frame's system copy")
        }

        checkGPIError(t, m, callOrdinal(t, m, "PMGPI.371", first), pmFalse, pmerrInvHBitmap)
        checkGPIError(t, m, callOrdinal(t, m, "PMGPI.573", first, bitmapTestInfo), pmFalse, pmerrInvHBitmap)

        if callOrdinal(t, m, "PMGPI.573", second, bitmapTestInfo) != pmTrue ||
            m.word(bitmapTestInfo) != coreHeaderBytes ||
            m.word(bitmapTestInfo + dwordBytes) != tc.width | tc.height << wordBits ||
            m.word(bitmapTestInfo + 2 * dwordBytes) != onePlane | tc.depth << wordBits ||
            callOrdinal(t, m, "PMGPI.371", second) != pmTrue {
            t.Fatalf("SBMP %d lost its second copy", tc.index)
        }
    }
}

// TestBitmapSystemRetained reserves a system copy in an application's
// private PS while a hidden dialog awaits another WinProcessDlg call.
func TestBitmapSystemRetained(t *testing.T) {
    const flags = longFormat | pagePixels | associateDevice

    m, args := templateMachine(t, initReply)
    owner := m.Presentation
    root := callOrdinal(t, m, createDialogAPI, args[:createArgs]...)
    dc := callOrdinal(t, m, "PMGPI.610", pmAnchor, memoryDevice)
    ps := callOrdinal(t, m, "PMGPI.369", pmAnchor, dc, nullPointer, flags)
    bitmap := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpTreePlus)

    m.yieldUI = func(error) bool {
        t.Fatal("the closed template asked for more input")

        return false
    }

    if root == nullHandle || dc == deviceError || ps == nullHandle || bitmap == nullHandle ||
        callOrdinal(t, m, "PMGPI.506", ps, bitmap) != nullHandle ||
        callOrdinal(t, m, processDialogAPI, root) != initReply || m.Presentation != owner {
        t.Fatal("could not dismiss the dialog while keeping its memory PS")
    }

    other := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpTreePlus)

    if other == nullHandle || other == bitmap || callOrdinal(t, m, "PMGPI.371", other) != pmTrue {
        t.Fatal("the active owner did not receive an independent system bitmap")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.371", bitmap), pmFalse, pmerrBitmapIsSelected)

    if callOrdinal(t, m, "PMGPI.506", ps, nullHandle) != bitmap ||
        callOrdinal(t, m, "PMGPI.371", bitmap) != pmTrue ||
        callOrdinal(t, m, "PMWIN.728", root) != pmTrue || m.Presentation != owner {
        t.Fatal("releasing a hidden dialog's bitmap changed the active frame")
    }
}

// drawSystemCopy places the complete bitmap in the client at an OS/2
// POINTL, with normal foreground and background colors.
func drawSystemCopy(t *testing.T, m *Machine, bitmap, at int) int {
    t.Helper()

    const normal = 0 // DBM_NORMAL.

    return callOrdinal(t, m, "PMWIN.730", m.clientHWND, bitmap, nullPointer, at, clrBlack, clrWhite, normal)
}

// TestBitmapSystemWrite uses GpiSetPel to modify one copy's blank corner.
// The other copy keeps its original pixels and only the modified handle
// is selected into the memory DC.
func TestBitmapSystemWrite(t *testing.T) {
    const corner = 0 // Bottom-left pel outside each glyph.

    for _, id := range []int{sbmpTreePlus, sbmpTreeMinus, sbmpComboDown} {
        m := newAPIMachine(t)
        ps, prior := bitmapTestSpace(t, m, bitmapBGR)
        a := callOrdinal(t, m, "PMWIN.760", hwndDesktop, id)
        b := callOrdinal(t, m, "PMWIN.760", hwndDesktop, id)

        if a == b || m.bitmaps[a] == nil || m.bitmaps[b] == nil ||
            callOrdinal(t, m, "PMGPI.506", ps, a) != prior {
            t.Fatalf("SBMP %d is missing independent raster storage", id)
        }

        checkGPIError(t, m, callOrdinal(t, m, "PMGPI.371", a), pmFalse, pmerrBitmapIsSelected)
        m.words(bitmapTestOut, corner, corner)

        if callOrdinal(t, m, "PMGPI.517", ps, clrBlack) != pmTrue ||
            callOrdinal(t, m, "PMGPI.544", ps, bitmapTestOut) != pmTrue ||
            callOrdinal(t, m, "PMGPI.506", ps, prior) != a {
            t.Fatal("could not draw on a system bitmap")
        }

        row := m.bitmaps[a].Bounds().Max.Y - 1

        if packedRGB(m.bitmaps[a].At(corner, row)) != pmColor(clrBlack) ||
            packedRGB(m.bitmaps[b].At(corner, row)) != pmColor(clrWhite) {
            t.Fatalf("SBMP %d did not isolate a write", id)
        }

        if drawSystemCopy(t, m, a, bitmapTestOut) != pmTrue ||
            m.Drawing == nil || packedRGB(m.Drawing.Image.At(corner, row)) != pmColor(clrBlack) {
            t.Fatalf("SBMP %d drew the original artwork over a changed pixel", id)
        }

        if callOrdinal(t, m, "PMGPI.371", a) != pmTrue || callOrdinal(t, m, "PMGPI.371", b) != pmTrue {
            t.Fatal("released bitmaps remained reserved")
        }

        checkGPIError(t, m, callOrdinal(t, m, "PMGPI.506", ps, a), gpiAltError, pmerrInvHBitmap)
    }
}

// TestBitmapSystemDrawing verifies the retained triangle at the real
// WinDrawBitmap boundary before and after its source handle is deleted.
func TestBitmapSystemDrawing(t *testing.T) {
    const (
        inset = comboCell / 2 // Blank margin on each side of the cell.
        side  = comboCell + 2 * inset
    )

    m := newRasterMachine(t, side, side)
    h := m.clientHWND
    bitmap := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpComboDown)
    glyph := systemArrow(side / 2, side / 2, true, false, false)

    m.words(rasterPage, inset, inset)

    if drawSystemCopy(t, m, bitmap, rasterPage) != pmTrue ||
        callOrdinal(t, m, "PMGPI.371", bitmap) != pmTrue ||
        drawSystemCopy(t, m, bitmap, rasterPage) != pmFalse ||
        len(m.marks[h]) != 1 || m.marks[h][0] != glyph {
        t.Fatal("the control lost its scalable arrow or reused a deleted bitmap")
    }
}

// TestBitmapSystemPool keeps one copy live while the remaining system
// bitmap slots are filled, released and reused across repeated paints.
func TestBitmapSystemPool(t *testing.T) {
    m := newAPIMachine(t)
    serial := m.serial

    checkGPIError(t, m, callOrdinal(t, m, "PMWIN.760", hwndObject, sbmpTreePlus), nullHandle, pmerrInvalidHWND)

    live := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpTreePlus)
    copies := make(map[int]bool)

    for range maxBitmaps - 1 {
        id := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpTreeMinus)

        if id == live || id == nullHandle || copies[id] {
            t.Fatalf("early system bitmap reuse at %#x", id)
        }

        copies[id] = true
    }

    if callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpTreePlus) != nullHandle {
        t.Fatal("exceeded the resident bitmap limit")
    }

    for id := range copies {
        if callOrdinal(t, m, "PMGPI.371", id) != pmTrue {
            t.Fatalf("could not delete system bitmap %#x", id)
        }
    }

    for range maxBitmaps {
        id := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpTreeMinus)

        if id == nullHandle || id == live || callOrdinal(t, m, "PMGPI.371", id) != pmTrue {
            t.Fatal("repeated painting displaced an unrelated copy")
        }
    }

    if m.serial != serial || callOrdinal(t, m, "PMGPI.371", live) != pmTrue {
        t.Fatal("system bitmap allocation consumed window handles or lost a live copy")
    }
}
