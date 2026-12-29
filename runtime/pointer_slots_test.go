package pm

import (
    "strconv"
    "testing"
)

// pointerStackCall round-trips the guest stack and EAX through Unicorn.
// HPOINTER is an opaque 32-bit value even on a 64-bit host.
func pointerStackCall(t *testing.T, m *Machine, api string, args ...int) int {
    t.Helper()

    const (
        returnSlot = 1
        stack      = rasterPage + page - (maxArgumentWords + returnSlot) * dwordBytes
    )

    spec := exports.resolve(api)

    if spec == nil || len(args) > maxArgumentWords {
        t.Fatal("invalid pointer API fixture", api)
    }

    m.set(sp, stack)
    m.words(stack + dwordBytes, args...)
    m.set(ax, spec.call(m, m.arguments()))

    return m.reg(ax)
}

// TestPointerSlots checks both sides of the sign bit and the final private
// pointer slot with distinct system, custom and resource handle families.
func TestPointerSlots(t *testing.T) {
    const (
        firstHigh    = 1 << (byteBits - 1)
        last         = maxWindowPointers - 1
        maskHeightAt = 2 * dwordBytes // BITMAPINFOHEADER2.cy
        highBit      = uint32(1) << (dwordBits - 1)
        info         = rasterPage
        header       = info + pointerInfoBytes
    )

    m := modulePointerMachine(t)
    handles := make([]int, maxWindowPointers)

    for slot := range handles {
        h := pointerStackCall(t, m, "PMWIN.780", hwndDesktop, firstDLLHandle, moduleResourceID)

        if h == nullHandle || slot > 0 && h == handles[slot - 1] {
            t.Fatalf("duplicate or missing pointer at slot %d", slot)
        }

        handles[slot] = h
    }

    if pointerStackCall(t, m, "PMWIN.780", hwndDesktop, firstDLLHandle, moduleResourceID) != nullHandle {
        t.Fatal("full pointer table accepted another load")
    }

    for _, slot := range []int{firstHigh - 1, firstHigh, last} {
        h := handles[slot]

        t.Logf("Go int %d bits, slot %d, guest HPOINTER %#08x", strconv.IntSize, slot, uint32(h))

        if (uint32(h) & highBit != 0) != (slot >= firstHigh) ||
            pointerStackCall(t, m, "PMWIN.822", h, info) != pmTrue ||
            m.word(info + pointerHotX * dwordBytes) != moduleHotX {
            t.Fatalf("lost pointer identity in slot %d", slot)
        }

        mask := m.word(info + pointerMask * dwordBytes)
        plane := m.word(info + pointerColor * dwordBytes)

        m.words(header, extendedHeaderBytes)

        if pointerStackCall(t, m, "PMGPI.601", mask, header) != pmTrue ||
            m.word(header + maskHeightAt) != maskHalves * pointerSide ||
            pointerStackCall(t, m, "PMGPI.601", plane, header) != pmTrue ||
            m.word(header + maskHeightAt) != pointerSide {
            t.Fatal("a high HPOINTER was confused with a system bitmap")
        }

        clone := pointerStackCall(t, m, "PMWIN.942", hwndDesktop, info)

        if clone == nullHandle || clone == h || pointerStackCall(t, m, "PMWIN.727", clone) != pmTrue ||
            pointerStackCall(t, m, "PMWIN.866", hwndDesktop, h) != pmTrue ||
            pointerStackCall(t, m, "PMWIN.821", hwndDesktop) != h || m.SystemCursor() != "" {
            t.Fatal("custom or system pointer aliased a resource copy")
        }

        if pixels, _ := m.PointerImage(); pixels == nil || packedRGB(pixels.At(0, 0)) != moduleDLLColor {
            t.Fatal("active pointer lost its resource module")
        }

        if pointerStackCall(t, m, "PMWIN.911", m.frameHWND, wmSetIcon, h) != pmTrue ||
            pointerStackCall(t, m, "PMWIN.911", m.frameHWND, wmQueryIcon) != h {
            t.Fatal("WM_QUERYICON did not return all 32 handle bits")
        }
    }

    if pointerStackCall(t, m, "PMWIN.911", m.frameHWND, wmSetIcon, nullHandle) != pmTrue ||
        pointerStackCall(t, m, "PMWIN.911", m.frameHWND, wmQueryIcon) != nullHandle ||
        pointerStackCall(t, m, "PMWIN.727", handles[last]) != pmTrue ||
        m.PointerHandle() != nullHandle || !isModuleIcon(t, m, handles[firstHigh]) ||
        pointerStackCall(t, m, "PMWIN.727", systemPointerBase + sptrArrow) != pmFalse {
        t.Fatal("releasing the final slot invalidated an unrelated pointer")
    }
}

// TestPointerSignedFrame simulates a signed 32-bit MRESULT promoted to
// the host's int. The sign bit is part of the HPOINTER, not an error flag.
func TestPointerSignedFrame(t *testing.T) {
    const firstHigh = 1 << (byteBits - 1)

    m := modulePointerMachine(t)

    var h int

    for range firstHigh + 1 {
        h = callOrdinal(t, m, "PMWIN.780", hwndDesktop, firstDLLHandle, moduleResourceID)
    }

    signed := int(int32(h))

    m.frameIconMessage(m.frameHWND, wmSetIcon, signed)

    result := m.frameIconMessage(m.frameHWND, wmQueryIcon, unusedParam)
    icon := m.Image.Icon(m.FrameIconID())

    if uint32(result) != uint32(h) || icon == nil || packedRGB(icon.At(0, 0)) != moduleDLLColor {
        t.Fatalf("signed handle %#08x returned as %#08x or changed modules", uint32(h), uint32(result))
    }
}
