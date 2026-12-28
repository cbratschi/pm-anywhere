package pm

import (
    "bytes"
    "testing"
)

// TestScreenFonts builds a resource-only LX with the first font straddling
// a page boundary. The fixture contains no OS/2 system binaries.
func TestScreenFonts(t *testing.T) {
    b := make([]byte, 3 * page)
    put := func(off, n int) { le.PutUint32(b[off:], uint32(n)) }
    word := func(off, n int) { le.PutUint16(b[off:], uint16(n)) }

    put(0, 0x584c)
    put(20, 2)
    put(40, page)
    put(64, 192)
    put(68, 1)
    put(72, 216)
    put(80, 232)
    put(84, 4)
    put(128, page)
    put(192, 2 * page)
    put(204, 1)
    put(208, 2)

    for i := range 2 {
        put(216 + i * 8, i * page)
        word(220 + i * 8, page)
    }

    for i := range 4 {
        p := 232 + i * 14

        word(p, 1000)
        word(p + 2, 300 + i)
        put(p + 4, 2)
        word(p + 8, 1)
        put(p + 10, page - 1 + i * 2)
    }

    copy(b[2 * page - 1:], "aabbccdd")

    res, err := ScreenFonts(b)

    if err != nil {
        t.Fatal(err)
    }

    for i, r := range res {
        if !bytes.Equal(r, bytes.Repeat([]byte{'a' + byte(i)}, 2)) {
            t.Fatal(i, r)
        }
    }

    for _, invalid := range [][]byte{nil, b[:132], b[:2 * page]} {
        if _, err := ScreenFonts(invalid); err == nil {
            t.Fatal("accepted truncated resource")
        }
    }

    word(248, 300)

    if _, err := ScreenFonts(b); err == nil {
        t.Fatal("accepted duplicate resource")
    }
}
