package pm

import (
    "testing"
    "unicode/utf16"
)

// TestLocaleResults reads OS/2 strings and packed UniLconv pointers from
// guest memory. It checks both ownership rules and German number formatting.
func TestLocaleResults(t *testing.T) {
    const (
        name = rasterPage
        out  = name + 80
    )

    m := newAPIMachine(t)

    if callOrdinal(t, m, "LIBUNI.67", 49, name, 5) != ulsBufferFull ||
        callOrdinal(t, m, "LIBUNI.67", 49, name, 6) != 0 ||
        string(utf16.Decode(m.wideString(name, 6))) != "de_DE" {
        t.Fatal("incorrect locale name or length check")
    }

    if callOrdinal(t, m, "LIBUNI.20", 3, name, out) != 0 {
        t.Fatal("could not create a locale from the country name")
    }

    locale := m.word(out)

    if callOrdinal(t, m, "LIBUNI.29", locale, out) != 0 {
        t.Fatal("missing conventions")
    }

    info := m.word(out)

    if m.word(m.word(info)) != ',' || m.word(m.word(info + 4)) != '.' ||
        m.word(m.word(info + 8)) != 3 || m.word(info + 40) != 0x20002 {
        t.Fatal("incorrect decimal, grouping or fraction fields")
    }

    if callOrdinal(t, m, "LIBUNI.30", locale, 34, out) != 0 ||
        string(utf16.Decode(m.wideString(m.word(out), 16))) != "März" {
        t.Fatal("missing localized month")
    }

    if callOrdinal(t, m, "LIBUNI.28", m.word(out)) != ulsInvalid ||
        callOrdinal(t, m, "LIBUNI.22", m.word(out)) != 0 ||
        callOrdinal(t, m, "LIBUNI.28", info) != 0 ||
        callOrdinal(t, m, "LIBUNI.28", info) != ulsInvalid || len(m.alloc) != 0 {
        t.Fatal("result ownership or double free was not checked")
    }

    if callOrdinal(t, m, "LIBUNI.21", locale) != 0 ||
        callOrdinal(t, m, "LIBUNI.29", locale, out) != ulsBadHandle {
        t.Fatal("freed locale still available")
    }
}

// TestUnicodeOrdering compares the OS/2 transformed keys against the direct
// locale-aware comparison and checks stable type records for two characters.
func TestUnicodeOrdering(t *testing.T) {
    const (
        first  = rasterPage
        second = first + 64
        left   = first + 128
        right  = first + 256
    )

    m := newAPIMachine(t)

    m.write(first, wideBytes("Ähre"))
    m.write(second, wideBytes("Zug"))

    if callOrdinal(t, m, "LIBUNI.40", first) != 4 ||
        callOrdinal(t, m, "LIBUNI.42", first, second, 1) <= 0 ||
        callOrdinal(t, m, "LIBUNI.35", 0, first, second) >= 0 {
        t.Fatal("ordinal and linguistic order were not distinguished")
    }

    size := callOrdinal(t, m, "LIBUNI.53", 0, 0, first, 0)

    if size <= 0 || callOrdinal(t, m, "LIBUNI.53", 0, left, first, 64) != size ||
        callOrdinal(t, m, "LIBUNI.53", 0, right, second, 64) <= 0 ||
        callOrdinal(t, m, "LIBUNI.42", left, right, 64) >= 0 {
        t.Fatal("transformed keys are out of order")
    }

    upper := callOrdinal(t, m, "LIBUNI.76", 'Ä')
    lower := callOrdinal(t, m, "LIBUNI.76", 'ä')

    if m.word(upper) & 0x301 != 0x301 || m.word(lower) & 0x302 != 0x302 ||
        callOrdinal(t, m, "LIBUNI.57", 0, 'Ä') != 'ä' ||
        callOrdinal(t, m, "LIBUNI.58", 0, 'ä') != 'Ä' {
        t.Fatal("wrong character class or case mapping")
    }

    m.write(rasterPage + page - 2, []byte{0, 0})

    if callOrdinal(t, m, "LIBUNI.40", rasterPage + page - 2) != 0 {
        t.Fatal("read beyond a page-ending NUL")
    }
}

// TestUconvProgress verifies a partial conversion, substitution count,
// CP850 round-trip and the query's four optional output structures.
func TestUconvProgress(t *testing.T) {
    const (
        input         = rasterPage
        characters    = 2 // One Latin character and one unmappable snowman.
        first         = 1 // Stop before the snowman, then resume with one byte free.
        encoded       = input + (characters + 1) * wordBytes
        source        = encoded + dwordBytes
        remaining     = source + dwordBytes
        target        = remaining + dwordBytes
        room          = target + dwordBytes
        replaced      = room + dwordBytes
        attributes    = replaced + dwordBytes
        lengths       = attributes + uconvSize
        continuations = lengths + byteMask + 1
        ranges        = continuations + byteMask + 1
        single        = 0x01010101 // Four single-byte lengths in a packed ULONG.
        pc            = 0x3100     // ESID_sbcs_pc from UCONV.H.
        substitutions = 1          // Only the snowman is outside CP850.
    )

    m := newAPIMachine(t)
    object := openUconv(t, m, "")
    args := []int{object, source, remaining, target, room, replaced}

    m.write(input, wideBytes("ö☃"))
    m.words(source, input, characters, encoded, first)

    if callOrdinal(t, m, "UCONV.3", args...) != ulsBufferFull ||
        m.word(source) != input + first * wordBytes || m.word(remaining) != characters - first ||
        m.word(target) != encoded + first || m.word(room) != 0 {
        t.Fatal("conversion did not stop at the end of the output")
    }

    m.words(room, characters - first)

    if callOrdinal(t, m, "UCONV.3", args...) != rcOK ||
        decode(m.read(encoded, characters)) != "ö?" || m.word(replaced) != substitutions {
        t.Fatal("resumed conversion did not account for the substitution")
    }

    m.words(source, encoded, characters, input, characters)

    if callOrdinal(t, m, "UCONV.2", args...) != rcOK || m.word(input) != '?' << wordBits | 'ö' {
        t.Fatal("CP850 input did not map to two UCS-2 units")
    }

    if callOrdinal(t, m, "UCONV.7", object, attributes, uconvSize - 1) != ulsInvalid ||
        callOrdinal(t, m, "UCONV.7", object, attributes, uconvSize, lengths, continuations, ranges) != rcOK ||
        m.word(attributes + uconvLengths) != single || m.word(attributes + uconvScheme) & wordMask != pc ||
        m.word(lengths) != single || m.word(continuations) != 0 {
        t.Fatal("unexpected SBCS converter attributes")
    }
}
