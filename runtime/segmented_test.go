package pm

import (
    "bytes"
    "slices"
    "testing"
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

    uc(memMap(m.handle, traps, 65536, 5))

    m.segments = map[int]int{rasterPage: 32, gdt: m.reg(ss)}

    m.set(sp, 0x7000)

    for key := range segmented {
        m.Image.Imports = append(m.Image.Imports, key)
    }

    slices.Sort(m.Image.Imports)

    m.imports = slices.Clone(m.Image.Imports)
    m.handlers = make([]importHandler, len(m.imports))

    return farFixture{m: m, stats: m.ObserveImports()}
}

// call writes the raw stack words after the far return address. It also
// verifies that the generated stub pops the correct number of bytes.
func (f farFixture) call(t *testing.T, key string, words ...int) int {
    t.Helper()

    m := f.m
    index := slices.Index(m.imports, key)

    if index < 0 {
        t.Fatalf("unknown segmented import %s", key)
    }

    ptr := m.flatToSel(traps + 2 * (index + 1))
    stub := m.segment(ptr >> 16) + (ptr & 65535)
    expected := []byte{0xcd, 0xfd, 0x31, 0xd2, 0xca, byte(2 * len(words)), 0}

    if !bytes.Equal(m.read(stub, 7), expected) {
        t.Fatalf("wrong Pascal cleanup for %s", key)
    }

    for i, value := range words {
        m.putShort(gdt + 0x7004 + 2 * i, value)
    }

    calls := f.stats.Imports[index].Calls
    code := m.termCall((stub - traps - 0xfc00) / 8)
    entry := f.stats.Imports[index]

    if entry.Name == "" || entry.Calls != calls + 1 || m.LastAPI != entry.Name {
        t.Fatalf("unobserved segmented call %+v", entry)
    }

    return code
}

// success checks that a far API accepted the packed arguments.
func (f farFixture) success(t *testing.T, key string, args ...int) {
    t.Helper()

    if code := f.call(t, key, args...); code != 0 {
        t.Fatalf("%s returned %d", key, code)
    }
}

// TestSegmentedVideo covers text, attributes, scrolling, saved popup
// contents, cursor state, display queries and redirected stream output.
func TestSegmentedVideo(t *testing.T) {
    f := newFarFixture(t)
    m := f.m

    m.putShort(rasterPage, 34)
    f.success(t, "VIOCALLS.21", 0, 0, 32)

    if m.word(rasterPage + 4) != 80 | 25 << 16 {
        t.Fatal("unexpected VIO mode")
    }

    f.success(t, "VIOCALLS.22", 0, 0, 32)
    f.success(t, "VIOCALLS.31", 0, 44, 32, 40, 32)

    if m.word(rasterPage + 40) != m.tilePointer(video) || m.word(rasterPage + 44) != textBytes {
        t.Fatal("VioGetBuf returned the wrong tile")
    }

    m.putShort(rasterPage + 48, 32)
    f.success(t, "VIOCALLS.46", 0, 48, 32, 0)

    if m.word(rasterPage + 54) != 256 * 1024 {
        t.Fatal("wrong adapter memory size")
    }

    m.putShort(rasterPage + 80, 14)
    f.success(t, "VIOCALLS.29", 0, 80, 32)

    if m.word(rasterPage + 84) != 8 | 16 << 16 || m.word(rasterPage + 92) != 4096 {
        t.Fatal("missing glyph dimensions")
    }

    f.success(t, "VIOCALLS.15", 0, 12, 3)
    f.success(t, "VIOCALLS.9", 0, 96, 32, 98, 32)

    if m.word(rasterPage + 96) != 12 | 3 << 16 || f.call(t, "VIOCALLS.15", 0, 80, 1) != 359 {
        t.Fatal("cursor position or bounds check")
    }

    m.words(rasterPage + 100, 14 | 15 << 16, 1 | 0xffff << 16)
    f.success(t, "VIOCALLS.32", 0, 100, 32)
    f.success(t, "VIOCALLS.27", 0, 108, 32)

    if !m.console.hidden || m.word(rasterPage + 112) != 1 | 0xffff << 16 {
        t.Fatal("cursor type did not round trip")
    }

    m.write(rasterPage + 128, []byte("abc"))
    m.write(rasterPage + 132, []byte{0x17, 0x70, ' ', 7})
    f.success(t, "VIOCALLS.48", 0, 132, 32, 0, 1, 3, 128, 32)
    f.success(t, "VIOCALLS.26", 0, 1, 1, 2, 133, 32)
    f.success(t, "VIOCALLS.7", 0, 134, 32, 1, 79, 24, 0, 0)
    f.success(t, "VIOCALLS.43", 0, 6, 0)

    m.putShort(rasterPage + 142, 6)
    f.success(t, "VIOCALLS.24", 0, 0, 0, 142, 32, 144, 32)

    want := []byte{'a', 0x17, 'b', 0x70, 'c', 0x70}

    if got := m.read(rasterPage + 144, 6); !bytes.Equal(got, want) {
        t.Fatalf("text cells %x", got)
    }

    f.success(t, "VIOCALLS.11", 0, 152, 32)
    f.success(t, "VIOCALLS.19", 0, 3, 128, 32)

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
    f.success(t, "KBDCALLS.10", 0, 0, 32)
    m.putShort(rasterPage + 2, 6)
    f.success(t, "KBDCALLS.11", 0, 0, 32)
    m.putShort(rasterPage + 2, 0)
    f.success(t, "KBDCALLS.10", 0, 0, 32)

    if m.word(rasterPage) != 10 | 6 << 16 {
        t.Fatal("lost keyboard mode")
    }

    m.console.key = 0x1e61

    f.success(t, "KBDCALLS.22", 0, 16, 32)
    f.success(t, "KBDCALLS.4", 0, 1, 32, 32)

    if m.console.key != 0 ||
        m.word(rasterPage + 16) != 0x401e61 ||
        m.word(rasterPage + 32) != 0x401e61 {
        t.Fatal("peek changed the pending key")
    }

    f.success(t, "MOUCALLS.17", 48, 32, 0, 0)
    f.success(t, "MOUCALLS.8", 1, 50, 32)
    m.putShort(rasterPage + 52, 5)
    f.success(t, "MOUCALLS.16", 1, 52, 32)
    f.success(t, "MOUCALLS.15", 1, 54, 32)

    if m.word(rasterPage + 48) != 1 | 3 << 16 || m.word(rasterPage + 52) != 5 | 5 << 16 {
        t.Fatal("wrong mouse handle, buttons or event mask")
    }

    f.success(t, "MOUCALLS.18", 1, 56, 32)

    if !m.console.mouseHidden {
        t.Fatal("MouRemovePtr left the pointer visible")
    }

    f.success(t, "MOUCALLS.26", 1)

    m.console.queued = true
    m.console.mouse = [10]byte{4, 0, 1, 0, 0, 0, 8, 0, 23, 0}

    f.success(t, "MOUCALLS.13", 1, 64, 32)
    f.success(t, "MOUCALLS.19", 1, 68, 32)
    f.success(t, "MOUCALLS.20", 1, 72, 32, 80, 32)

    if m.console.mouseHidden || m.console.queued || m.word(rasterPage + 64) != 1 | 1 << 16 ||
        m.word(rasterPage + 68) != 8 | 23 << 16 || m.word(rasterPage + 86) != 8 | 23 << 16 ||
        f.call(t, "MOUCALLS.20", 1, 72, 32, 80, 32) != 393 {
        t.Fatal("mouse position or queue state")
    }

    f.success(t, "MOUCALLS.9", 1)

    if f.call(t, "MOUCALLS.8", 1, 50, 32) == 0 {
        t.Fatal("closed mouse accepted a request")
    }
}

// TestSegmentedMonitor checks guest-local delivery, retry and close.
func TestSegmentedMonitor(t *testing.T) {
    f := newFarFixture(t)
    m := f.m

    m.putText(rasterPage, "KBD$", 16)
    m.putShort(rasterPage + 128, 128)
    m.putShort(rasterPage + 256, 128)

    f.success(t, "MONCALLS.4", 16, 32, 0, 32)
    f.success(t, "MONCALLS.5", 0, 0, 256, 32, 128, 32, 1)

    if f.call(t, "MONCALLS.2", 32, 32, 48, 32, 1, 128, 32) != 383 {
        t.Fatal("unexpected monitor input")
    }

    m.console.monitor.notifyMonitor("KBD$", []byte{65, 30, 64, 0, 0, 0, 0, 0, 0, 0})

    if f.call(t, "MONCALLS.2", 32, 32, 48, 32, 1, 128, 32) != 384 ||
        m.word(rasterPage + 32) != 14 {
        t.Fatal("short monitor buffer lost the packet")
    }

    f.success(t, "MONCALLS.2", 32, 32, 48, 32, 1, 128, 32)

    if m.word(rasterPage + 50) != 0x401e41 {
        t.Fatal("wrong monitor data")
    }

    f.success(t, "MONCALLS.3", 1)
}
