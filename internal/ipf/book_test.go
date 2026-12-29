package ipf

import (
    "bytes"
    "image"
    "slices"
    "strings"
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

// TestExtendedTopics checks optional IPFC panel fields, the authored width
// and search exclusions. The packed flags select position, dimensions,
// viewport, style, no-search, control group, window group and parent.
func TestExtendedTopics(t *testing.T) {
    const (
        tocStart      = 10 // HSP absolute TOC record area and byte length.
        tocSize       = 14
        tocIndex      = 180 // Absolute offsets of both records in sampleBook.
        offsetBytes   = 4
        cellStart     = 21 // Header, 16-bit flags and all five optional fields.
        expectedWidth = 30 // Percent, from the horizontal PageSize field.
    )

    first := []byte{
        27, 0x21, 1, 0x5f, 0x0c,
        0x44, 1, 0, 4, 0,
        0x11, 30, 0, 100, 0,
        0x08, 0x67, 1, 0, 2, 0,
        0, 0, 'H', 'o', 'm', 'e',
    }
    second := []byte("\x08\x42\x01\x00\x00Two")
    data := sampleBook()
    start := len(data)

    le.PutUint32(data[tocStart:], uint32(start))
    le.PutUint32(data[tocSize:], uint32(len(first) + len(second)))
    le.PutUint32(data[tocIndex:], uint32(start))
    le.PutUint32(data[tocIndex + offsetBytes:], uint32(start + len(first)))

    data = append(data, first...)
    data = append(data, second...)

    book, err := Open(data)

    if err != nil || book.Topics[0].Title != "Home" || book.Topics[0].WidthPercent != expectedWidth {
        t.Fatalf("lost the extended TOC record: %v", err)
    }

    if spans, err := book.Article(0); err != nil || len(spans) == 0 || spans[0].Text != "Hello" {
        t.Fatalf("incorrect cell offset after panel attributes: %v", err)
    }

    if hits, complete := book.Search("Hello"); !complete || !slices.Equal(hits, []int{1}) {
        t.Fatalf("search exclusion leaked to another topic: %v", hits)
    }

    for size := 0; size <= cellStart; size++ {
        data[start] = byte(size)

        if _, err := Open(data); err == nil {
            t.Fatalf("accepted %d bytes of the extended record", size)
        }
    }
}

// TestAutomaticPanels checks a split link and a dependent link followed
// by an ordinary dictionary word. Neither link changes the word's style.
func TestAutomaticPanels(t *testing.T) {
    const (
        streamLength = 234 // Cell text length in sampleBook, followed by byte codes.
        stream       = 236
        spanCount    = 3 // Two automatic targets and one unlinked word.
        noLink       = -1
    )

    data := sampleBook()
    raw := []byte{0xff, 6, 5, 1, 0, 0xc0, 0, 0xff, 6, 5, 0, 0, 0x44, 2, 1}

    le.PutUint16(data[streamLength:], uint16(len(raw)))
    copy(data[stream:], raw)

    book, err := Open(data)

    if err != nil {
        t.Fatal(err)
    }

    parts, err := book.Article(0)

    if err != nil || len(parts) != spanCount ||
        !parts[0].Automatic || !parts[0].Split || parts[0].Link != 1 ||
        !parts[1].Automatic || parts[1].Split || parts[1].Link != 0 ||
        parts[2].Text != "Hello" || parts[2].Link != noLink {
        t.Fatalf("incorrect local panel links: %+v, %v", parts, err)
    }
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

// TestKeywordIndex checks a two-level index with a hidden target and makes
// sure a malformed optional index leaves the rest of the manual readable.
func TestKeywordIndex(t *testing.T) {
    const (
        countOffset = 34 // nindex, indexstart and indexlen in the HSP header.
        startOffset = 36
        sizeOffset  = 40
        count       = 2 // One primary and one secondary keyword.
        first       = 0 // Home is the first TOC entry.
        second      = 1 // Two is a hidden topic in sampleBook.
    )

    //packed byte length, level, extension count, USHORT topic and unpadded text
    records := []byte("\x04\x01\x00\x00\x00Main\x03\x02\x00\x01\x00Sub")
    data := sampleBook()

    le.PutUint16(data[countOffset:], count)
    le.PutUint32(data[startOffset:], uint32(len(data)))
    le.PutUint32(data[sizeOffset:], uint32(len(records)))

    data = append(data, records...)
    book, err := Open(data)

    if err != nil {
        t.Fatal(err)
    }

    want := []Keyword{{
        Text:  "Main",
        Topic: first,
    }, {
        Text:      "Sub",
        Topic:     second,
        Secondary: true,
    }}

    if !slices.Equal(book.Index, want) {
        t.Fatalf("incorrect keyword list %+v", book.Index)
    }

    for _, at := range []int{countOffset, startOffset, sizeOffset, len(data) - len(records)} {
        bad := bytes.Clone(data)
        bad[at] = 0xff // Oversized count, file offset, byte length or first keyword.
        fallback, err := Open(bad)

        if err != nil || len(fallback.Index) != 0 || fallback.Topics[first].Title != "Home" {
            t.Fatalf("damaged optional index at %d broke the contents, %v", at, err)
        }
    }
}

// TestBookDocumentFlag checks the HSP type byte without consulting any
// file name. IPFC online documents have a different default control area.
func TestBookDocumentFlag(t *testing.T) {
    const (
        flagsOffset = 3    // After the HSP signature.
        online      = 0x01 // INF produced by IPFC.
        application = 0x10 // HLP produced by IPFC.
    )

    for _, flags := range []byte{application, online} {
        data := sampleBook()
        data[flagsOffset] = flags
        book, err := Open(data)

        if err != nil || book.Document != (flags == online) {
            t.Fatalf("wrong type for HSP flag %#x, %v", flags, err)
        }
    }
}

// TestSearchSections verifies that the All sections scope scans the
// authored body text, even when a heading contains the entire search term.
func TestSearchSections(t *testing.T) {
    book, err := Open(sampleBook())

    if err != nil {
        t.Fatal(err)
    }

    heading := func(text string) bool { return strings.Contains(text, "Home") }
    body := func(text string) bool { return strings.Contains(text, "Hello") }

    if hits, complete := book.SearchSections(heading); !complete || len(hits) != 0 {
        t.Fatalf("All sections searched the headings, %v", hits)
    }

    if hits, complete := book.SearchSections(body); !complete || !slices.Equal(hits, []int{0, 1}) {
        t.Fatalf("All sections missed shared text, %v", hits)
    }
}

// TestSearch checks matches across a local link, whitespace and punctuation,
// including direct matches in a hidden topic's title.
func TestSearch(t *testing.T) {
    book, err := Open(sampleBook())

    if err != nil {
        t.Fatal(err)
    }

    for _, tc := range []struct {
        phrase string
        want   []int
    }{{
        phrase: "  HELLO\tworld! ",
        want:   []int{0, 1}, // The hidden topic reuses the same text cell.
    }, {
        phrase: "home",
        want:   []int{0},
    }, {
        phrase: "two",
        want:   []int{1},
    }, {
        phrase: "missing",
    }, {
        phrase: " \t",
    }} {
        hits, complete := book.Search(tc.phrase)

        if !complete || !slices.Equal(hits, tc.want) {
            t.Errorf("search %q returned %v, complete %t", tc.phrase, hits, complete)
        }
    }

    //an unreadable body must not hide later matches or claim a complete scan
    const cellOffset = 196 // First cell address in sampleBook.

    damaged := sampleBook()

    le.PutUint32(damaged[cellOffset:], uint32(len(damaged)))

    book, err = Open(damaged)

    if err != nil {
        t.Fatal(err)
    }

    hits, complete := book.Search("two")

    if complete || !slices.Equal(hits, []int{1}) {
        t.Errorf("damaged search returned %v, complete %t", hits, complete)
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
