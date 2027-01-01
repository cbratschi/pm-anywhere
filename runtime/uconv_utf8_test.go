package pm

import (
    "bytes"
    "testing"
)

// TestUTF8Objects checks the IBM-1208 name, aliases, ESID, lead-byte lengths,
// and a string ending exactly at the last readable byte of a guest page.
func TestUTF8Objects(t *testing.T) {
    const (
        text     = "Zürich 東京 €"
        source   = rasterPage + page - len(text) - singleUnit
        wide     = rasterPage
        result   = wide + len(text) * wordBytes
        guard    = 0x5a // Unwritten last byte in the short output buffer.
        handle   = rasterPage + page / 2
        attrs    = handle + dwordBytes
        leads    = attrs + uconvSize
        others   = leads + byteMask + 1
        cp       = 1208   // OS/2 IBM-1208 UTF-8.
        scheme   = 0x7807 // ESID_utf_8, from the toolkit.
        maxBytes = 3      // One UCS-2 element in Warp's UTF-8.
    )

    m := newAPIMachine(t)
    expected := wideBytes(text)
    units := len(expected) / wordBytes
    input := []byte(text + "\x00")
    name := wideBytes("IBM-1208")

    if callOrdinal(t, m, "UCONV.10", cp, wide, len(name) / wordBytes) != rcOK ||
        !bytes.Equal(m.read(wide, len(name)), name) {
        t.Fatal("UTF-8 code page mapping")
    }

    m.write(source, input)

    for _, alias := range []string{"IBM-1208", "UTF-8", "utf8"} {
        object := openUconv(t, m, alias)

        if callOrdinal(t, m, "UCONV.12", object, wide, source, units) != rcOK ||
            !bytes.Equal(m.read(wide, len(expected)), expected) {
            t.Fatal("UTF-8 to UCS-2", alias)
        }

        m.write(result, bytes.Repeat([]byte{guard}, len(input)))

        if callOrdinal(t, m, "UCONV.11", object, result, wide, len(input) - 1) != ulsBufferFull ||
            m.read(result + len(input) - 1, singleUnit)[0] != guard ||
            callOrdinal(t, m, "UCONV.11", object, result, wide, len(input)) != rcOK ||
            !bytes.Equal(m.read(result, len(input)), input) {
            t.Fatal("UTF-8 string capacity or round trip", alias)
        }

        if callOrdinal(t, m, "UCONV.7", object, attrs, uconvSize, leads, others, nullPointer) != rcOK ||
            le.Uint16(m.read(attrs + uconvScheme, wordBytes)) != scheme ||
            m.read(attrs + uconvMaxBytes, singleUnit)[0] != maxBytes {
            t.Fatal("UTF-8 converter attributes", alias)
        }

        for first, length := range map[byte]byte{'a': 1, 0x80: 0, 0xc0: 0, 0xc2: 2, 0xe2: 3, 0xf0: 0} {
            if m.read(leads + int(first), singleUnit)[0] != length {
                t.Fatalf("UTF-8 lead byte %#x", first)
            }
        }

        if m.read(others + utf8Continuation, singleUnit)[0] == 0 || m.read(others + utf8Lead, singleUnit)[0] != 0 {
            t.Fatal("UTF-8 continuation table")
        }
    }
}

// TestUTF8Stream verifies independent byte and UniChar cursors, embedded
// NUL, strict errors, substitution and retry without splitting a character.
func TestUTF8Stream(t *testing.T) {
    const (
        source       = rasterPage
        left         = source + dwordBytes
        destination  = left + dwordBytes
        room         = destination + dwordBytes
        replacements = room + dwordBytes
        text         = replacements + dwordBytes
        wide         = text + 4 * dwordBytes // Reserve a 16-byte input and result area.
        first        = "é"
        second       = "€"
        input        = first + second + "\x00"
        units        = 3 // Two code points and one embedded NUL.
        remaining    = units - singleUnit
        guard        = 0x5a
        oneChange    = 1
    )

    m := newAPIMachine(t)
    handle := openUconv(t, m, "UTF-8@sub=no")
    args := []int{handle, source, left, destination, room, replacements}

    m.write(text, []byte(input))
    m.words(source, text, len(input), wide, singleUnit)

    if callOrdinal(t, m, "UCONV.2", args...) != ulsBufferFull ||
        m.word(source) != text + len(first) || m.word(left) != len(input) - len(first) ||
        m.word(destination) != wide + wordBytes || m.word(room) != 0 {
        t.Fatal("UTF-8 read cursor consumed an extra character")
    }

    m.words(room, remaining)

    if callOrdinal(t, m, "UCONV.2", args...) != rcOK ||
        !bytes.Equal(m.read(wide, units * wordBytes), wideBytes(first + second)) {
        t.Fatal("UTF-8 stream resume")
    }

    m.write(text, bytes.Repeat([]byte{guard}, len(input)))
    m.words(source, wide, units, text, len(first) + len(second) - 1)

    if callOrdinal(t, m, "UCONV.3", args...) != ulsBufferFull ||
        m.word(source) != wide + wordBytes || m.word(left) != remaining ||
        m.word(destination) != text + len(first) || m.word(room) != len(second) - 1 ||
        m.read(text + len(first), singleUnit)[0] != guard {
        t.Fatal("short UTF-8 output split the euro sign")
    }

    m.words(room, len(input) - len(first))

    if callOrdinal(t, m, "UCONV.3", args...) != rcOK || string(m.read(text, len(input))) != input {
        t.Fatal("UTF-8 byte output resume")
    }

    for sample, status := range map[string]int{
        "\xe2\x82":     ulsInvalid,
        "\xc0\x80":     ulsIllegalSequence,
        "\xed\xa0\x80": ulsIllegalSequence,
        "\xff":         ulsIllegalSequence,
        "😀":            ulsIllegalSequence,
    } {
        m.write(text, []byte(sample))
        m.words(source, text, len(sample), wide, units)

        if code := callOrdinal(t, m, "UCONV.2", args...); code != status ||
            m.word(source) != text || m.word(destination) != wide || m.word(replacements) != 0 {
            t.Fatalf("invalid input %x advanced the cursor or returned %#x", sample, code)
        }
    }

    args[0] = openUconv(t, m, "UTF-8@sub=yes,endian=big")

    m.write(text, []byte("\xffA"))
    m.words(source, text, len("\xffA"), wide, units)

    if callOrdinal(t, m, "UCONV.2", args...) != rcOK || m.word(replacements) != oneChange ||
        !bytes.Equal(m.read(wide, 2 * wordBytes), []byte{0xff, 0xfd, 0, 'A'}) {
        t.Fatal("UTF-8 substitution or big-endian UniChar")
    }
}

// TestUTF8PageBoundary splits the first character across two guest pages.
// The short input leaves no bytes available for an accidental second read.
func TestUTF8PageBoundary(t *testing.T) {
    const (
        pages   = 2 // The boundary between consecutive readable mappings.
        text    = "€"
        split   = 1     // Only the first byte fits in the first guest page.
        counted = false // Convert an explicit number of units without a terminator.
        toUCS   = false
        fromUCS = true
    )

    m := newAPIMachine(t)
    base := m.mapPages(pages * page, false)

    if base == nullPointer {
        t.Fatal("cannot map the page-boundary fixture")
    }

    start := base + page - split
    converter := newUconv(utf8CodePage)
    wide := []byte{0xac, 0x20} // U+20AC, OS/2 little-endian UniChar.

    m.write(start, []byte(text))

    decoded := m.convertUTF8(converter, start, len(text), singleUnit, toUCS, counted)

    if decoded.status != rcOK || decoded.consumed != len(text) || !bytes.Equal(decoded.data, wide) {
        t.Fatal("split UTF-8 sequence", decoded)
    }

    m.write(start, wide)

    encoded := m.convertUTF8(converter, start, singleUnit, len(text), fromUCS, counted)

    if encoded.status != rcOK || encoded.consumed != singleUnit || string(encoded.data) != text {
        t.Fatal("split UniChar", encoded)
    }
}

// TestGraphicsUTF8 measures the same string that the presentation space
// draws. The default code page remains in effect on all other surfaces.
func TestGraphicsUTF8(t *testing.T) {
    const (
        text    = "Zürich 東京"
        source  = rasterPage
        points  = source + len(text) + dwordBytes
        normal  = 0                // GPI derives advances from the selected font.
        letters = len("Zurich XX") // Eight letters and one space.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    width := m.face(h).Metrics().Width(text)

    m.write(source, []byte(text))

    if callOrdinal(t, m, "PMGPI.518", h, utf8CodePage) != pmTrue ||
        callOrdinal(t, m, "PMGPI.440", h) != utf8CodePage ||
        callOrdinal(t, m, "PMGPI.440", m.frameHWND) != guestCodePage ||
        m.graphicsString(h, []byte(text)) != text ||
        callOrdinal(t, m, "PMGPI.584", h, normal, len(text), source, nullPointer, points) != pmTrue ||
        m.gpiPoint(points + letters * pointBytes)[0] != width {
        t.Fatal("GPI measured UTF-8 bytes as individual glyphs or changed another PS")
    }
}
