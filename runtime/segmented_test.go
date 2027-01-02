package pm

import (
    "bytes"
    "slices"
    "testing"
)

// farStackOffset and farDataSelector locate the synthetic stack and the
// mapped data segment used by the packed Pascal call fixtures below.
const (
    farStackOffset  = 0x7000
    farDataSelector = 32
)

// farFixture builds a mapped guest stack and a 16-bit data selector. All
// calls exercise DosFlatToSel's actual return stub and Pascal stack reader.
type farFixture struct {
    m     *Machine
    stats *Observations
}

// newFarFixture installs every segmented ordinal in a synthetic LX image.
// The test stack uses the processor's initial SS without changing its GDT.
func newFarFixture(t *testing.T) farFixture {
    t.Helper()

    m := newAPIMachine(t)

    uc(memMap(m.handle, traps, tileBytes, trapPermissions))

    m.segments = map[int]int{rasterPage: farDataSelector, gdt: m.reg(ss)}

    m.set(sp, farStackOffset)

    for key := range segmented {
        m.Image.Imports = append(m.Image.Imports, key)
    }

    slices.Sort(m.Image.Imports)

    m.bindImports(m.Image.Imports)

    return farFixture{m: m, stats: m.ObserveImports()}
}

// call writes the raw stack words after the far return address. It also
// verifies that the generated stub pops the correct number of bytes.
func (f farFixture) call(t *testing.T, key string, words ...int) int {
    t.Helper()

    m := f.m
    index := slices.Index(m.Image.Imports, key)

    if index < 0 {
        t.Fatalf("unknown segmented import %s", key)
    }

    ptr := m.flatToSel(trapAddress(index))
    stub := m.segment(ptr >> wordBits) + (ptr & wordMask)
    //independent x86 fixture for INT FDh, XOR DX,DX and RETF with a byte count
    expected := []byte{0xcd, 0xfd, 0x31, 0xd2, 0xca, byte(wordBytes * len(words)), 0}

    if !bytes.Equal(m.read(stub, len(expected)), expected) {
        t.Fatalf("wrong Pascal cleanup for %s", key)
    }

    const arguments = gdt + farStackOffset + farReturnBytes

    for i, value := range words {
        m.putShort(arguments + wordBytes * i, value)
    }

    calls := f.stats.Imports[index].Calls
    code := m.termCall((stub - traps - farStubBase) / farStubBytes)
    entry := f.stats.Imports[index]

    if entry.Name == "" || entry.Calls != calls + 1 || m.LastAPI != entry.Name {
        t.Fatalf("unobserved segmented call %+v", entry)
    }

    return code
}

// success checks that a far API accepted the packed arguments.
func (f farFixture) success(t *testing.T, key string, args ...int) {
    t.Helper()

    if code := f.call(t, key, args...); code != rcOK {
        t.Fatalf("%s returned %d", key, code)
    }
}

// TestSegmentedFileMode passes both far pointers on the OS/2 1.x Pascal
// stack. Errors must leave the entire output untouched, including the
// word immediately following the caller's USHORT.
func TestSegmentedFileMode(t *testing.T) {
    const (
        ordinal  = "DOSCALLS.75"
        reserved = 0 // Both halves of the final ULONG are reserved.
        invalid  = 1 // A nonzero high word must also be rejected.
        output   = 0 // First word in the fixture's mapped data tile.
        name     = output + dwordBytes
        guard    = 0xace0 // Adjacent data owned by the caller.
        marker   = 0xdead // Detect writes on a failed query.
        expected = fileHidden | fileArchived
    )

    f := newFarFixture(t)
    m := f.m
    path := "C:\\FILE.TXT"

    if _, err := m.Drive.Put(path, []byte("data")); err != nil {
        t.Fatal(err)
    }

    m.Drive.metadata[path] = newFileMetadata(expected)

    m.putText(rasterPage + name, path, guestPathBytes)
    m.words(rasterPage + output, guard << wordBits | marker)

    rc := f.call(t, ordinal, reserved, invalid, output, farDataSelector, name, farDataSelector)

    if rc != rcInvalidParameter {
        t.Fatal("reserved ULONG", rc)
    }

    rc = f.call(t, ordinal, reserved, reserved, nullPointer, nullHandle, name, farDataSelector)

    if rc != rcInvalidAddress {
        t.Fatal("null output", rc)
    }

    if m.word(rasterPage + output) != guard << wordBits | marker {
        t.Fatal("a rejected query overwrote caller data")
    }

    f.success(t, ordinal, reserved, reserved, output, farDataSelector, name, farDataSelector)

    if got := m.word(rasterPage + output); got != guard << wordBits | expected {
        t.Fatalf("unexpected DosQFileMode result %#x", got)
    }
}

// TestSegmentedInfo checks the two Pascal output selectors, their field
// order, stable aliases and validation before writing either result.
func TestSegmentedInfo(t *testing.T) {
    const (
        globalOut  = 0 // Offset of the first selector in the fixture's data tile.
        localOut   = globalOut + wordBytes
        threadID   = 7      // Deliberately distinct from PID and priority.
        priorityAt = 4      // LINFOSEG.prtyCurrent in the packed OS/2 ABI.
        threadAt   = 6      // LINFOSEG.tidCurrent.
        marker     = 0xace0 // Detect a partial write on a rejected call.
    )

    f := newFarFixture(t)
    m := f.m

    m.words(tib + tib2Offset, threadID, normalPriority)
    m.putShort(rasterPage + globalOut, marker)

    rc := f.call(t, "DOSCALLS.8", nullPointer, nullHandle, globalOut, farDataSelector)

    if rc != rcInvalidAddress || m.word(rasterPage) & wordMask != marker {
        t.Fatal("invalid local output changed the global selector", rc)
    }

    f.success(t, "DOSCALLS.8", localOut, farDataSelector, globalOut, farDataSelector)

    selectors := m.word(rasterPage)
    local := m.segment(selectors >> wordBits)

    if m.segment(selectors & wordMask) != gis || m.word(local) & wordMask != m.word(pib) ||
        m.word(local + priorityAt) & wordMask != normalPriority ||
        m.word(local + threadAt) & wordMask != threadID {
        t.Fatal("unexpected information segments", selectors)
    }

    f.success(t, "DOSCALLS.8", localOut, farDataSelector, globalOut, farDataSelector)

    if m.word(rasterPage) != selectors {
        t.Fatal("information selectors changed on a repeated query")
    }
}

// TestExtendedKeyStatus distinguishes scan-only keys from ordinary
// characters and empty nonblocking keyboard packets.
func TestExtendedKeyStatus(t *testing.T) {
    const (
        up       = 0x4800 // Arrow Up, scan code 48h and no character byte.
        plain    = 0x1e61 // Lowercase a and its scan code.
        status   = 2      // KBDKEYINFO.fbStatus.
        final    = 0x40   // KBDTRF_FINAL_CHAR_IN.
        extended = 0x02   // KBDTRF_EXTENDED_CODE.
        empty    = 0      // No pending input.
    )

    if keyInfo(up)[status] != final | extended ||
        keyInfo(plain)[status] != final || keyInfo(noQueuedKey)[status] != empty {
        t.Fatal("unexpected keyboard status")
    }
}

// TestSegmentedVideo covers text, attributes, scrolling, saved popup
// contents, cursor state, display queries and redirected stream output.
func TestSegmentedVideo(t *testing.T) {
    f := newFarFixture(t)
    m := f.m

    m.putShort(rasterPage, 34)
    f.success(t, "VIOCALLS.21", 0, 0, farDataSelector)

    if m.word(rasterPage + 4) != 80 | 25 << 16 {
        t.Fatal("unexpected VIO mode")
    }

    f.success(t, "VIOCALLS.22", 0, 0, farDataSelector)
    f.success(t, "VIOCALLS.31", 0, 44, farDataSelector, 40, farDataSelector)

    if m.word(rasterPage + 40) != m.tilePointer(video) || m.word(rasterPage + 44) != textBytes {
        t.Fatal("VioGetBuf returned the wrong tile")
    }

    m.putShort(rasterPage + 48, 32)
    f.success(t, "VIOCALLS.46", 0, 48, farDataSelector, 0)

    if m.word(rasterPage + 54) != 256 * 1024 {
        t.Fatal("wrong adapter memory size")
    }

    m.putShort(rasterPage + 80, 14)
    f.success(t, "VIOCALLS.29", 0, 80, farDataSelector)

    if m.word(rasterPage + 84) != 8 | 16 << 16 || m.word(rasterPage + 92) != 4096 {
        t.Fatal("missing glyph dimensions")
    }

    f.success(t, "VIOCALLS.15", 0, 12, 3)
    f.success(t, "VIOCALLS.9", 0, 96, farDataSelector, 98, farDataSelector)

    if m.word(rasterPage + 96) != 12 | 3 << 16 || f.call(t, "VIOCALLS.15", 0, 80, 1) != rcVIOCol {
        t.Fatal("cursor position or bounds check")
    }

    m.words(rasterPage + 100, 14 | 15 << 16, 1 | 0xffff << 16)
    f.success(t, "VIOCALLS.32", 0, 100, farDataSelector)
    f.success(t, "VIOCALLS.27", 0, 108, farDataSelector)

    if !m.console.hidden || m.word(rasterPage + 112) != 1 | 0xffff << 16 {
        t.Fatal("cursor type did not round trip")
    }

    m.write(rasterPage + 128, []byte("abc"))
    m.write(rasterPage + 132, []byte{0x17, 0x70, ' ', 7})
    f.success(t, "VIOCALLS.48", 0, 132, farDataSelector, 0, 1, 3, 128, farDataSelector)
    f.success(t, "VIOCALLS.26", 0, 1, 1, 2, 133, farDataSelector)
    f.success(t, "VIOCALLS.7", 0, 134, farDataSelector, 1, 79, 24, 0, 0)
    f.success(t, "VIOCALLS.43", 0, 6, 0)

    m.putShort(rasterPage + 142, 6)
    f.success(t, "VIOCALLS.24", 0, 0, 0, 142, farDataSelector, 144, farDataSelector)

    want := []byte{'a', 0x17, 'b', 0x70, 'c', 0x70}

    if got := m.read(rasterPage + 144, 6); !bytes.Equal(got, want) {
        t.Fatalf("text cells %x", got)
    }

    f.success(t, "VIOCALLS.11", 0, 152, farDataSelector)
    f.success(t, "VIOCALLS.19", 0, 3, 128, farDataSelector)

    if m.Console() != "abcabc" || m.read(video + 1, 1)[0] != 7 {
        t.Fatalf("redirected output %q", m.Console())
    }

    f.success(t, "VIOCALLS.1", 0)

    if !bytes.Equal(m.read(video, 6), want) || f.call(t, "VIOCALLS.1", 0) != 405 {
        t.Fatal("VioEndPopUp did not restore the display")
    }
}

// TestSegmentedInput verifies peek versus consumption, the keyboard mode,
// and the independent mouse queue, mask and pointer state.
func TestSegmentedInput(t *testing.T) {
    f := newFarFixture(t)
    m := f.m

    m.putShort(rasterPage, 10)
    f.success(t, "KBDCALLS.10", 0, 0, farDataSelector)
    m.putShort(rasterPage + 2, 6)
    f.success(t, "KBDCALLS.11", 0, 0, farDataSelector)
    m.putShort(rasterPage + 2, 0)
    f.success(t, "KBDCALLS.10", 0, 0, farDataSelector)

    if m.word(rasterPage) != 10 | 6 << 16 {
        t.Fatal("lost keyboard mode")
    }

    m.console.key = 0x1e61

    f.success(t, "KBDCALLS.22", 0, 16, farDataSelector)
    f.success(t, "KBDCALLS.4", 0, 1, 32, farDataSelector)

    if m.console.key != 0 ||
        m.word(rasterPage + 16) != 0x401e61 ||
        m.word(rasterPage + 32) != 0x401e61 {
        t.Fatal("peek changed the pending key")
    }

    f.success(t, "MOUCALLS.17", 48, farDataSelector, 0, 0)
    f.success(t, "MOUCALLS.8", 1, 50, farDataSelector)
    m.putShort(rasterPage + 52, 5)
    f.success(t, "MOUCALLS.16", 1, 52, farDataSelector)
    f.success(t, "MOUCALLS.15", 1, 54, farDataSelector)

    if m.word(rasterPage + 48) != 1 | 3 << 16 || m.word(rasterPage + 52) != 5 | 5 << 16 {
        t.Fatal("wrong mouse handle, buttons or event mask")
    }

    f.success(t, "MOUCALLS.18", 1, 56, farDataSelector)

    if !m.console.mouseHidden {
        t.Fatal("MouRemovePtr left the pointer visible")
    }

    f.success(t, "MOUCALLS.26", 1)

    m.console.queued = true
    m.console.mouse = [10]byte{4, 0, 1, 0, 0, 0, 8, 0, 23, 0}

    f.success(t, "MOUCALLS.13", 1, 64, farDataSelector)
    f.success(t, "MOUCALLS.19", 1, 68, farDataSelector)
    f.success(t, "MOUCALLS.20", 1, 72, farDataSelector, 80, farDataSelector)

    if m.console.mouseHidden || m.console.queued || m.word(rasterPage + 64) != 1 | 1 << 16 ||
        m.word(rasterPage + 68) != 8 | 23 << 16 || m.word(rasterPage + 86) != 8 | 23 << 16 ||
        f.call(t, "MOUCALLS.20", 1, 72, farDataSelector, 80, farDataSelector) != rcMouseNoData {
        t.Fatal("mouse position or queue state")
    }

    f.success(t, "MOUCALLS.9", 1)

    if f.call(t, "MOUCALLS.8", 1, 50, farDataSelector) == 0 {
        t.Fatal("closed mouse accepted a request")
    }
}

// TestSegmentedMonitor checks guest-local delivery, retry and close.
// All offsets are relative to farDataSelector in the scratch page.
func TestSegmentedMonitor(t *testing.T) {
    const (
        device          = "KBD$"
        name            = 0   // Start of the device string.
        handle          = 16  // DosMonOpen writes its HMONITOR here.
        length          = 32  // DosMonRead updates the caller's packet length.
        packet          = 48  // The packet starts with a USHORT before the key data.
        input           = 128 // First registered buffer, after the packet.
        bufferBytes     = 128 // Separate input and output buffers of equal size.
        output          = input + bufferBytes
        currentDevice   = 0  // Current keyboard device.
        defaultPosition = 0  // Default registration position in the monitor chain.
        expectedBytes   = 14 // Ten key bytes plus a leading and a trailing USHORT.
    )

    f := newFarFixture(t)
    m := f.m

    m.putText(rasterPage + name, device, handle - name)
    m.putShort(rasterPage + input, bufferBytes)
    m.putShort(rasterPage + output, bufferBytes)

    f.success(t, "MONCALLS.4", handle, farDataSelector, name, farDataSelector)
    f.success(
        t,
        "MONCALLS.5",
        currentDevice,
        defaultPosition,
        output,
        farDataSelector,
        input,
        farDataSelector,
        monitorHandle,
    )

    //retry with the same pointers so the length returned by the guest API is reused
    readPacket := func() int {
        t.Helper()

        return f.call(
            t,
            "MONCALLS.2",
            length,
            farDataSelector,
            packet,
            farDataSelector,
            monitorNoWait,
            input,
            farDataSelector,
        )
    }

    if readPacket() != rcMonitorEmpty {
        t.Fatal("unexpected monitor input")
    }

    //KBDKEYINFO for an uppercase A, scan code 0x1e, final character flag set
    m.console.monitor.notifyMonitor(device, []byte{65, 30, 64, 0, 0, 0, 0, 0, 0, 0})

    if readPacket() != rcMonitorDataTooLarge || m.word(rasterPage + length) != expectedBytes {
        t.Fatal("short monitor buffer lost the packet")
    }

    if code := readPacket(); code != rcOK {
        t.Fatalf("monitor retry returned %d", code)
    }

    if m.word(rasterPage + packet + wordBytes) != 0x401e41 {
        t.Fatal("wrong monitor data")
    }

    f.success(t, "MONCALLS.3", monitorHandle)
}
