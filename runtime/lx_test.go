package pm

import (
    "bytes"
    "testing"
)

// TestMalformedImages ensures truncated input is reported at the public API.
func TestMalformedImages(t *testing.T) {
    for _, data := range [][]byte{nil, []byte("MZ"), []byte("LX"), make([]byte, 160)} {
        if _, err := Load(data); err == nil {
            t.Fatalf("accepted %d bytes", len(data))
        }
    }
}

// TestPackedPage mixes a literal, an overlapping copy and a repeated byte.
func TestPackedPage(t *testing.T) {
    dst := make([]byte, page)

    expand(dst, []byte{8, 'A', 'B', 0x26, 0, 0, 3, '!', 0, 0}, 5)

    if !bytes.Equal(dst[:9], []byte("ABABAB!!!")) {
        t.Fatalf("expanded to %q", dst[:9])
    }
}

// TestSeparatedMenuRecords ensures the record size uses the starting position.
func TestSeparatedMenuRecords(t *testing.T) {
    raw := []byte{18, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 0, 0, 9, 0, 'A', 0}
    r := reader{data: append([]byte{0}, raw...), p: 1}
    items := parseMenu(&r, 0)

    if len(items) != 1 || items[0].Label != "A" || items[0].ID != 9 || r.p != 19 {
        t.Fatal(items, r.p)
    }
}

// TestIteratedPage mixes two literal runs and checks the implicit zero tail.
func TestIteratedPage(t *testing.T) {
    dst := make([]byte, page)

    expand(dst, []byte{3, 0, 2, 0, 'A', 'B', 2, 0, 1, 0, '!', 0, 0}, 1)

    if string(dst[:9]) != "ABABAB!!\x00" {
        t.Fatalf("iterated data %q", dst[:9])
    }

    for _, bad := range [][]byte{{1, 0, 3, 0, 'A'}, {255, 255, 1, 0, 'A'}, {1, 0, 0, 0}} {
        var err error

        func() {
            defer fault(&err)

            expand(dst, bad, 1)
        }()

        if err == nil {
            t.Fatalf("accepted %x", bad)
        }
    }
}

// TestBiasedInternalFixup reproduces the direct flat fixup shape in the
// original Watcom ILU DLL. Reject unrelated positive/segmented offsets.
func TestBiasedInternalFixup(t *testing.T) {
    const (
        targetObject     = 1
        base             = 5 * tileBytes
        encodedBias      = 0xffffe2f4
        biasedTarget     = base - 7436
        wideOffset       = 0x10
        invalidUnderflow = 0xfff00000
    )

    im := &Image{objects: []object{{addr: base, data: make([]byte, page)}}}
    actualBase, adjusted := im.internalFixupBase(targetObject, encodedBias, lxOffset32, wideOffset)

    if actualBase + adjusted != biasedTarget {
        t.Fatal("wrong signed guest relocation target", actualBase + adjusted)
    }

    for _, entry := range []struct{ offset, mode, flags int }{
        {page + 1, lxOffset32, wideOffset},
        {encodedBias, lxPointer32, wideOffset},
        {invalidUnderflow, lxOffset32, wideOffset},
    } {
        var err error

        func() {
            defer fault(&err)

            im.internalFixupBase(targetObject, entry.offset, entry.mode, entry.flags)
        }()

        if err == nil {
            t.Fatal("invalid offset accepted", entry)
        }
    }
}
