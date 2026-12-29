package pmfont

import (
    "encoding/binary"
    "testing"
)

// TestBitmapColumns exercises a synthetic nine-pixel cell, including its
// second column of bytes. No glyph data comes from a real font.
func TestBitmapColumns(t *testing.T) {
    const start = 216 + 256 * 6

    b := make([]byte, start + 28 + 8)
    word := func(pos, n int) { binary.LittleEndian.PutUint16(b[pos:], uint16(n)) }
    long := func(pos, n int) { binary.LittleEndian.PutUint32(b[pos:], uint32(n)) }

    long(0, 0xfffffffe)
    long(4, 20)
    copy(b[8:], "OS/2 FONT")
    long(20, 1)
    long(24, 168)
    copy(b[60:], "WarpSans")

    for j, n := range map[int]int{
        1:  850,
        2:  12,
        4:  12,
        5:  2,
        10: 9,
        11: 9,
        13: 14,
        17: 5,
        19: 96,
        20: 96,
        22: 255,
        25: 90,
        41: 2,
    } {
        word(92 + j * 2, n)
    }

    long(188, 2)
    long(192, len(b) - 216)
    word(196, 0x42)
    word(198, 0x81)
    word(200, 6)
    word(204, 14)
    word(214, 12)

    for c := range 256 {
        long(216 + c * 6, start)
        word(220 + c * 6, 9)
    }

    b[start + 1], b[start + 15] = 0x80, 0xff

    long(len(b) - 8, 0xffffffff)
    long(len(b) - 4, 8)

    s, err := decodeFOCA(b, 0)

    if err != nil {
        t.Fatal(err)
    }

    if s.Rows['A'][1] != 0x8080 || s.Rows['A'][0] != 0 {
        t.Fatal("incorrect bitmap columns or padding")
    }

    copy(b[60:92], "Demo Font")

    if err := Install(b); err != nil {
        t.Fatal(err)
    }

    defer Install(nil)

    if m := Default.Metrics(); m.Source != "Demo Font" || m.Width("A") != 9 {
        t.Fatal("custom OS/2 bitmap font")
    }

    const (
        familyOffset = 28        // FOCAMETRICS.szFamilyname.
        faceOffset   = 60        // FOCAMETRICS.szFacename.
        encoded      = "Gr\x81n" // CP850 spelling of the synthetic font family.
    )

    copy(b[familyOffset:], encoded)
    copy(b[faceOffset:], encoded + " Fett")

    if err := Install(b); err != nil {
        t.Fatal(err)
    }

    face := ScreenFaces()[0]

    if face.Family() != "Grün" || face.Name != "Grün Fett" || face.IsOutline() {
        t.Fatal("the CP850 bitmap family or face was decoded incorrectly")
    }

    for _, bad := range [][]byte{nil, b[:216], b[:len(b) - 1]} {
        if _, err := decodeFOCA(bad, 0); err == nil {
            t.Fatal("accepted truncated bitmap")
        }
    }

    long(216, len(b) - 2)

    if _, err := decodeFOCA(b, 0); err == nil {
        t.Fatal("accepted invalid glyph offset")
    }
}
