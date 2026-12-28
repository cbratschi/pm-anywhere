package ipf

import (
    "bytes"
    "image"
    "testing"
)

// sampleBook builds a tiny HSP file using independent tables. The second
// heading is hidden but remains accessible by ID, name and local link.
func sampleBook() []byte {
    data := make([]byte, 320)

    copy(data, "HSP")

    data[3], data[4], data[6], data[7] = 16, 155, 2, 2

    le.PutUint16(data[8:], 2)
    le.PutUint32(data[10:], 160)
    le.PutUint32(data[14:], 17)
    le.PutUint32(data[18:], 180)
    le.PutUint16(data[22:], 1)
    le.PutUint32(data[24:], 188)
    le.PutUint16(data[28:], 1)
    le.PutUint32(data[30:], 192)
    le.PutUint16(data[62:], 1)
    le.PutUint32(data[64:], 196)
    le.PutUint32(data[68:], 18)
    le.PutUint16(data[72:], 4)
    le.PutUint32(data[74:], 200)
    le.PutUint32(data[78:], 260)
    copy(data[107:], "Sample")

    copy(data[160:], "\x09\x01\x01\x00\x00Home\x08\x42\x01\x00\x00Two")
    le.PutUint32(data[180:], 160)
    le.PutUint32(data[184:], 169)
    le.PutUint16(data[188:], 42)
    le.PutUint16(data[190:], 1)
    le.PutUint16(data[192:], 3)
    le.PutUint16(data[194:], 1)
    le.PutUint32(data[196:], 228)
    copy(data[200:], "\x06Hello\x06world\x02!\x04TWO")

    //local words refer to the shared vocabulary in a different order
    copy(data[218:], []byte{1, 0, 0, 0, 2, 0})
    le.PutUint32(data[229:], 218)

    data[233] = 3

    stream := []byte{1, 255, 4, 5, 1, 0, 252, 0, 252, 255, 2, 8, 2}

    le.PutUint16(data[234:], uint16(len(stream)))
    copy(data[236:], stream)

    //two bottom-up monochrome rows padded to four bytes each
    copy(data[260:], "bM")
    le.PutUint32(data[274:], 12)
    le.PutUint16(data[278:], 2)
    le.PutUint16(data[280:], 2)
    le.PutUint16(data[282:], 1)
    le.PutUint16(data[284:], 1)
    copy(data[289:], []byte{0, 0, 255})
    le.PutUint32(data[292:], 13)
    le.PutUint16(data[296:], 8)
    le.PutUint16(data[298:], 9)

    data[301], data[305] = 0x40, 0x80

    return data
}

// TestBook checks local links, spacing around punctuation and hidden panels.
func TestBook(t *testing.T) {
    book, err := Open(sampleBook())

    if err != nil {
        t.Fatal(err)
    }

    if book.Title != "Sample" || len(book.Topics) != 2 || book.First() != 0 ||
        book.Topics[0].Title != "Home" || !book.Topics[1].Hidden {
        t.Fatalf("unexpected contents %+v", book.Topics)
    }

    if id, ok := book.Panel(42); !ok || id != 1 {
        t.Fatal("missing numeric panel")
    }

    if id, ok := book.NamedPanel("two"); !ok || id != 1 {
        t.Fatal("missing named panel")
    }

    spans, err := book.Article(0)

    if err != nil || len(spans) != 3 {
        t.Fatalf("unexpected article %v, %v", spans, err)
    }

    if spans[0].Text != "Hello" || spans[0].Space || spans[0].Link != -1 ||
        spans[1].Text != "world" || !spans[1].Space || spans[1].Link != 1 ||
        spans[2].Text != "!" || spans[2].Space || spans[2].Link != -1 {
        t.Fatalf("unexpected text or link boundaries %+v", spans)
    }
}

// TestPicture checks the color table, padded rows and the pixel limit.
func TestPicture(t *testing.T) {
    book, err := Open(sampleBook())

    if err != nil {
        t.Fatal(err)
    }

    bitmap, err := book.Picture(260, 4)

    if err != nil || bitmap.Bounds().Size() != image.Pt(2, 2) {
        t.Fatalf("unexpected help picture, %v", err)
    }

    red, green, blue, alpha := bitmap.At(0, 0).RGBA()

    if red != 65535 || green != 0 || blue != 0 || alpha != 65535 ||
        !bytes.Equal(bitmap.Pix, []byte{1, 0, 0, 1}) {
        t.Fatal("the picture lost its row order or palette")
    }

    if _, err := book.Picture(260, 3); err == nil {
        t.Fatal("picture exceeded the permitted pixel count")
    }
}

// TestPictureBlocks limits decompression work before reading the first block.
func TestPictureBlocks(t *testing.T) {
    data := []byte{1, 0}

    for range 513 {
        data = append(data, 2, 0, 0, 1)
    }

    if readBlocks(data, make([]byte, 513)) {
        t.Fatal("accepted too many one-byte blocks")
    }
}

// TestDamagedBook rejects invalid file offsets, vocabulary references,
// truncated escape records and invalid block lengths without a host panic.
func TestDamagedBook(t *testing.T) {
    offsets := []int{
        0, 5, 6, 13, 17, 21, 27, 33, 67, 71, 77,
        160, 163, 180, 190, 192, 200,
    }

    for _, at := range offsets {
        data := sampleBook()
        data[at] = 255

        if _, err := Open(data); err == nil {
            t.Errorf("accepted corrupt header or table at %d", at)
        }
    }

    for _, at := range []int{196, 218, 232, 233, 235, 238, 240} {
        data := sampleBook()
        data[at] = 255

        book, err := Open(data)

        if err != nil {
            t.Fatal(err)
        }

        if _, err := book.Article(0); err == nil {
            t.Errorf("accepted corrupt text at %d", at)
        }
    }

    for _, at := range []int{260, 274, 278, 282, 284, 292, 298, 300} {
        data := sampleBook()
        data[at] = 255

        book, err := Open(data)

        if err != nil {
            t.Fatal(err)
        }

        if _, err := book.Picture(260, 4); err == nil {
            t.Errorf("accepted corrupt bitmap at %d", at)
        }
    }
}

// FuzzBook exercises the public file and panel decoders with bounded output.
func FuzzBook(f *testing.F) {
    f.Add(sampleBook())
    f.Add([]byte("HSP"))

    f.Fuzz(func(t *testing.T, data []byte) {
        book, err := Open(data)

        if err != nil {
            return
        }

        _, _ = book.Article(book.First())
        _, _ = book.Picture(book.images, 4096)
    })
}
