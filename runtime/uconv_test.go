package pm

import (
    "bytes"
    "testing"
)

// TestUniStrncpy checks the fixed UniChar count, including its distinct
// padding and truncation behavior at the end of a mapped page.
func TestUniStrncpy(t *testing.T) {
    const (
        target    = rasterPage
        count     = 4 // Two characters, a terminator and one padding unit.
        source    = rasterPage + page - 3 * wordBytes
        fence     = 0x5a // Untouched octet after the last destination unit.
        firstOnly = 1
        noCopy    = 0
    )

    m := newAPIMachine(t)
    guard := bytes.Repeat([]byte{fence}, count * wordBytes + 1)

    m.write(target, guard)
    m.write(source, wideBytes("Éä"))

    if callOrdinal(t, m, "LIBUNI.44", target, nullPointer, noCopy) != target ||
        !bytes.Equal(m.read(target, len(guard)), guard) {
        t.Fatal("empty UniStrncpy changed the destination")
    }

    if callOrdinal(t, m, "LIBUNI.44", target, source, firstOnly) != target ||
        !bytes.Equal(m.read(target, len(guard)), append([]byte{'É', 0}, guard[wordBytes:]...)) {
        t.Fatal("truncated UniStrncpy added a terminator")
    }

    padded := []byte{'É', 0, 'ä', 0, 0, 0, 0, 0, fence}

    if callOrdinal(t, m, "LIBUNI.44", target, source, count) != target ||
        !bytes.Equal(m.read(target, len(padded)), padded) {
        t.Fatal("UniStrncpy did not pad the complete destination")
    }

    if callOrdinal(t, m, "LIBUNI.44", target, source, maxWideUnits + 1) != nullPointer ||
        !bytes.Equal(m.read(target, len(padded)), padded) {
        t.Fatal("an invalid UniChar count reached guest memory")
    }
}

// openUconv creates each test handle through the actual ordinal, keeping
// converter names separate from the caller's conversion scratch space.
func openUconv(t *testing.T, m *Machine, name string) int {
    t.Helper()

    const (
        slot = rasterPage + page / 2
        text = slot + dwordBytes
    )

    m.write(text, wideBytes(name))

    if rc := callOrdinal(t, m, "UCONV.1", text, slot); rc != rcOK {
        t.Fatalf("open %q returned %#x", name, rc)
    }

    return m.word(slot)
}

// TestUconvTerminated verifies that lengths include the terminator and
// count bytes for narrow outputs, UniChars for wide outputs.
func TestUconvTerminated(t *testing.T) {
    const (
        name        = "IBM-850"
        currentPage = 0 // A zero code page means the process default.
        target      = rasterPage
        handle      = rasterPage + page / 2
        room        = 3 // Two input bytes and their final NUL.
        source      = rasterPage + page - room
        narrow      = target + room * wordBytes + dwordBytes
        guard       = 0x5a
    )

    m := newAPIMachine(t)
    nameSize := len(name) + 1

    if callOrdinal(t, m, "UCONV.10", currentPage, target, nameSize - 1) != ulsBufferFull ||
        callOrdinal(t, m, "UCONV.10", currentPage, target, nameSize) != rcOK ||
        !bytes.Equal(m.read(target, nameSize * wordBytes), wideBytes(name)) ||
        callOrdinal(t, m, "UCONV.1", target, handle) != rcOK {
        t.Fatal("code page name does not fit its declared UniChar count")
    }

    object := m.word(handle)
    data := []byte{'Z', 0x81, 0} // Z and CP850 ü, terminated at the page boundary.

    m.write(source, data)
    m.write(target, bytes.Repeat([]byte{guard}, room * wordBytes))
    m.write(narrow, bytes.Repeat([]byte{guard}, room))

    if callOrdinal(t, m, "UCONV.12", object, target, source, room - 1) != ulsBufferFull ||
        !bytes.Equal(m.read(target, room * wordBytes), []byte{'Z', 0, 'ü', 0, guard, guard}) {
        t.Fatal("short UniStrToUcs did not protect the missing terminator")
    }

    if callOrdinal(t, m, "UCONV.12", object, target, source, room) != rcOK ||
        !bytes.Equal(m.read(target, room * wordBytes), wideBytes("Zü")) {
        t.Fatal("exact UniStrToUcs did not include the terminator")
    }

    if callOrdinal(t, m, "UCONV.11", object, narrow, target, room - 1) != ulsBufferFull ||
        !bytes.Equal(m.read(narrow, room), []byte{'Z', 0x81, guard}) ||
        callOrdinal(t, m, "UCONV.11", object, narrow, target, room) != rcOK ||
        !bytes.Equal(m.read(narrow, room), data) {
        t.Fatal("terminated SBCS conversion did not respect the byte count")
    }

    bad := rasterPage + page - wordBytes

    if callOrdinal(t, m, "UCONV.12", object, bad, narrow, room) != ulsInvalid ||
        !bytes.Equal(m.read(source, room), data) {
        t.Fatal("unmapped output accepted a partial write")
    }
}

// TestUconvAttributes checks the published version-zero wire layout
// independently of the implementation offsets, and exercises a complete
// query, modify, set, query cycle with two handles for the same code page.
func TestUconvAttributes(t *testing.T) {
    const (
        record        = rasterPage
        length        = 60 // sizeof(uconv_attribute_t) in OS/2 Toolkit 4.5.
        input         = record + length
        output        = input + length
        widths        = 4  // mb_min_len, mb_max_len, usc_min_len, usc_max_len.
        orders        = 12 // conv_endian_t.source and .target, both USHORTs.
        display       = 16 // displaymask, followed by converttype.
        convert       = 20
        subLength     = 24 // subchar_len cannot exceed the SBCS width.
        invalidLength = 2
        byteOrder     = 0xfeff     // ENDIAN_BIG.
        lengthFlags   = 0x01010101 // Each supported character takes one element.
        lineFeedOnly  = 1 << '\n'
        displayDEL    = 0 // Leave CVTTYPE_CTRL7F clear.
    )

    m := newAPIMachine(t)
    first := openUconv(t, m, "IBM-850")
    second := openUconv(t, m, "IBM-850")

    if first == second || callOrdinal(t, m, "UCONV.7", first, record, length) != rcOK {
        t.Fatal("two conversions did not get independent handles")
    }

    m.words(record + widths, invalidLength)
    m.words(record + orders, byteOrder | byteOrder << wordBits)
    m.words(record + display, lineFeedOnly)
    m.words(record + convert, displayDEL)

    if callOrdinal(t, m, "UCONV.8", first, record) != rcOK ||
        callOrdinal(t, m, "UCONV.7", first, record, length) != rcOK ||
        m.word(record + widths) != lengthFlags || m.word(record + display) != lineFeedOnly {
        t.Fatal("the set operation overwrote read-only widths or lost the display mask")
    }

    saved := m.read(record, length)

    m.words(record + subLength, invalidLength)

    if callOrdinal(t, m, "UCONV.8", first, record) != ulsBadAttr ||
        callOrdinal(t, m, "UCONV.7", first, record, length) != rcOK ||
        !bytes.Equal(m.read(record, length), saved) {
        t.Fatal("a failed update changed the conversion object")
    }

    data := []byte{1, '\n', 0x7f, 0x81, 0} // VGA smiley, LF, house and CP850 ü.
    symbols := []byte{0x26, 0x3a, 0, '\n', 0x23, 0x02, 0, 'ü', 0, 0}

    m.write(input, data)

    if callOrdinal(t, m, "UCONV.12", first, output, input, len(data)) != rcOK ||
        !bytes.Equal(m.read(output, len(symbols)), symbols) ||
        callOrdinal(t, m, "UCONV.11", first, input, output, len(data)) != rcOK ||
        !bytes.Equal(m.read(input, len(data)), data) {
        t.Fatal("PC glyph mapping or Unicode byte order failed")
    }

    if callOrdinal(t, m, "UCONV.4", first) != rcOK ||
        callOrdinal(t, m, "UCONV.4", first) != ulsBadObject ||
        callOrdinal(t, m, "UCONV.8", first, record) != ulsBadObject ||
        callOrdinal(t, m, "UCONV.12", first, output, input, len(data)) != ulsBadObject ||
        callOrdinal(t, m, "UCONV.12", second, output, input, len(data)) != rcOK ||
        !bytes.Equal(m.read(output, len(symbols)), wideBytes("\x01\n\x7fü")) {
        t.Fatal("a released object survived or changed another conversion")
    }
}

// TestUconvModifiers exercises the Toolkit name syntax without relying on
// the host locale. An invalid request must leave the handle slot untouched.
func TestUconvModifiers(t *testing.T) {
    const (
        attrs    = rasterPage
        source   = attrs + uconvSize
        dest     = source + uconvSize
        slot     = dest + uconvSize
        sentinel = 0x53ac // Distinct from a normal guest handle.
        named    = "IBM-437@endian=big:system,map=crlf,path=no,sub=no,subchar=\\x21,subuni=\\x263a"
    )

    m := newAPIMachine(t)
    object := openUconv(t, m, named)

    if callOrdinal(t, m, "UCONV.7", object, attrs, uconvSize) != rcOK {
        t.Fatal("query after applying code page modifiers failed")
    }

    data := m.read(attrs, uconvSize)

    if data[uconvOptions] != substituteNeither ||
        le.Uint16(data[uconvSource:]) != endianBig || le.Uint16(data[uconvTarget:]) != endianSystem ||
        le.Uint32(data[uconvDisplay:]) != dspCRLF || le.Uint32(data[uconvType:]) & cvtPath != 0 ||
        data[uconvSub] != '!' || le.Uint16(data[uconvWide:]) != '☺' {
        t.Fatal("code page modifiers did not reach the queried object")
    }

    //the terminated helper always substitutes, even on an otherwise strict object
    snowman := []byte{0x26, 0x03, 0, 0}
    replaced := []byte{'!', 0}

    m.write(source, snowman)

    if callOrdinal(t, m, "UCONV.11", object, dest, source, len(replaced)) != rcOK ||
        !bytes.Equal(m.read(dest, len(replaced)), replaced) {
        t.Fatal("terminated conversion lost the custom substitution")
    }

    m.words(slot, sentinel)

    for _, name := range []string{"IBM-unknown", "@", "@map=unknown", "@subchar=\\x123", "@endian=big:other"} {
        m.write(source, wideBytes(name))

        if callOrdinal(t, m, "UCONV.1", source, slot) != ulsInvalid || m.word(slot) != sentinel {
            t.Fatalf("invalid Unicode name %q produced a conversion object", name)
        }
    }
}

// TestUconvStrict checks the exact cursor at an unmappable input and
// resumes the same conversion with caller-selected substitutions.
func TestUconvStrict(t *testing.T) {
    const (
        stream           = rasterPage
        left             = stream + dwordBytes
        dest             = left + dwordBytes
        room             = dest + dwordBytes
        substitutions    = room + dwordBytes
        src              = substitutions + dwordBytes
        dst              = src + dwordBytes
        attrs            = dst + 2 * dwordBytes
        mapped           = 1 // One Windows euro sign precedes the undefined octet.
        replacement      = '!'
        wideReplacement  = '✽'
        replacementCount = 1
        strictName       = "IBM-1252@sub=no"
    )

    m := newAPIMachine(t)
    object := openUconv(t, m, strictName)
    input := []byte{0x80, 0x81, '.'} // Euro, undefined CP1252 byte, period.
    args := []int{object, stream, left, dest, room, substitutions}

    m.write(src, input)
    m.words(stream, src, len(input), dst, len(input))

    if rc := callOrdinal(t, m, "UCONV.2", args...); rc != ulsIllegalSequence ||
        m.word(stream) != src + mapped || m.word(left) != len(input) - mapped ||
        m.word(dest) != dst + mapped * wordBytes || m.word(room) != len(input) - mapped ||
        m.word(substitutions) != 0 || le.Uint16(m.read(dst, wordBytes)) != '€' {
        t.Fatalf("strict Windows conversion consumed the invalid input, status %#x", rc)
    }

    if callOrdinal(t, m, "UCONV.7", object, attrs, uconvSize) != rcOK {
        t.Fatal("cannot query strict conversion")
    }

    data := m.read(attrs, uconvSize)
    data[uconvOptions] = substituteToUCS
    data[uconvSub] = replacement

    le.PutUint16(data[uconvWide:], wideReplacement)
    m.write(attrs, data)

    if callOrdinal(t, m, "UCONV.8", object, attrs) != rcOK ||
        callOrdinal(t, m, "UCONV.2", args...) != rcOK ||
        m.word(left) != 0 || m.word(room) != 0 || m.word(substitutions) != replacementCount ||
        le.Uint16(m.read(dst + wordBytes, wordBytes)) != wideReplacement {
        t.Fatal("resumed input did not substitute exactly one UniChar")
    }

    m.words(stream, dst, len(input), src, len(input))

    if callOrdinal(t, m, "UCONV.3", args...) != ulsIllegalSequence ||
        m.word(stream) != dst + mapped * wordBytes || m.word(dest) != src + mapped {
        t.Fatal("enabling substitution to Unicode affected the other direction")
    }

    data[uconvOptions] = substituteBoth

    m.write(attrs, data)

    if callOrdinal(t, m, "UCONV.8", object, attrs) != rcOK ||
        callOrdinal(t, m, "UCONV.3", args...) != rcOK ||
        m.word(substitutions) != replacementCount || !bytes.Equal(m.read(src, len(input)), []byte{0x80, replacement, '.'}) {
        t.Fatal("substitution after a strict conversion did not resume")
    }
}
