package pm

import (
    "bytes"
    "testing"
)

// TestPMTranslateChar checks the Toolkit's ASCII example, reassigned
// characters and the original C0 accents of IBM CP1004. Values in the
// fixture are the encoded bytes in the named source and output tables.
func TestPMTranslateChar(t *testing.T) {
    const (
        translate      = "PMWIN.711"           // WinCpTranslateChar.
        upper          = "PMWIN.894"           // WinUpperChar.
        unused         = dwordMask &^ byteMask // UCHAR ignores high stack padding.
        capitalDottedI = 0x98                  // CP857 uppercase of lowercase ASCII i.
    )

    m := newAPIMachine(t)
    cases := []struct {
        from, to    int
        value, want byte
    }{
        {pcCodePage, guestCodePage, 'A', 'A'},
        {pcCodePage, guestCodePage, 0x9b, 0xbd},     // Cent sign.
        {guestCodePage, pcCodePage, 0x9b, 0xff},     // Missing o with stroke.
        {pcLatinTwo, desktopPublishing, 0xf4, 0x05}, // Breve accent.
        {desktopPublishing, pcLatinTwo, 0x05, 0xf4},
        {pcTurkish, pcLatinTwo, 0x9e, 0xb8},    // S with cedilla.
        {pcTurkish, pcTurkish, 0xe7, 0xff},     // Unassigned.
        {pcTurkish, guestCodePage, 0xd5, 0xd5}, // Euro on the Warp service level.
        {guestCodePage, desktopPublishing, 0xd5, 0x80},
        {windowsWestern, guestCodePage, 0x80, 0xd5},
        {guestCodePage, pcCodePage, 0xd5, 0xff},  // No Euro in the original US PC page.
        {pcIcelandic, guestCodePage, 0x8d, 0xe8}, // Thorn.
        {guestCodePage, ebcdicUS, '[', 0xba},
        {guestCodePage, ebcdicInternational, '[', 0x4a},
    }

    for _, tc := range cases {
        got := callOrdinal(t, m, translate, pmAnchor, tc.from, unused | int(tc.value), tc.to)

        if got != int(tc.want) {
            t.Fatalf("CP%d to CP%d: %02x returned %x, want %02x", tc.from, tc.to, tc.value, got, tc.want)
        }

        classTestError(t, m, rcOK)
    }

    if callOrdinal(t, m, upper, pmAnchor, pcTurkish, defaultPMCountry, 'i') != capitalDottedI {
        t.Fatal("lost the Turkish dotted capital I")
    }

    if callOrdinal(t, m, translate, pmAnchor, ebcdicUS, 'A', guestCodePage) != pmFalse {
        t.Fatal("accepted an output-only page as input")
    }

    classTestError(t, m, pmerrInvalidSrcCodepage)
}

// TestPMTranslateString covers partially overlapping buffers, the final
// mapped byte, unchanged guards and both length and address failures.
func TestPMTranslateString(t *testing.T) {
    const (
        translate = "PMWIN.712" // WinCpTranslateString.
        source    = rasterPage
        target    = source + singleUnit
        last      = rasterPage + page - singleUnit
        guard     = 0xa5
        missing   = dwordMask // Unassigned code page.
    )

    m := newAPIMachine(t)
    sample := []byte{'A', 0x9b, '[', stringTerminator}           // CP437 cent sign.
    want := []byte{'A', 'A', 0xbd, '[', stringTerminator, guard} // Same text in CP850.
    size := len(sample)

    m.write(source, append(sample, guard, guard))

    if callOrdinal(t, m, translate, pmAnchor, pcCodePage, source, guestCodePage, size, target) != pmTrue ||
        !bytes.Equal(m.read(source, len(want)), want) {
        t.Fatalf("overlapping translation returned %x", m.read(source, len(want)))
    }

    m.write(last, []byte{guard})

    if callOrdinal(t, m, translate, pmAnchor, guestCodePage, target, pcCodePage, size, last) != pmFalse ||
        m.read(last, singleUnit)[0] != guard {
        t.Fatal("partial output across an unmapped page")
    }

    classTestError(t, m, pmerrInvalidStringParm)

    if callOrdinal(t, m, translate, pmAnchor, guestCodePage, target, pcCodePage, size - singleUnit, target) != pmFalse ||
        !bytes.Equal(m.read(source, len(want)), want) {
        t.Fatal("short output overwrote its source")
    }

    classTestError(t, m, pmerrParameterRange)

    if callOrdinal(t, m, translate, pmAnchor, guestCodePage, target, missing, size, target) != pmFalse {
        t.Fatal("accepted an unknown output page")
    }

    classTestError(t, m, pmerrInvalidDstCodepage)

    if callOrdinal(t, m, translate, pmAnchor, guestCodePage, last, pcCodePage, size, target) != pmFalse {
        t.Fatal("read past an unterminated source")
    }

    classTestError(t, m, pmerrInvalidStringParm)

    m.write(last, []byte{stringTerminator})

    if callOrdinal(t, m, translate, pmAnchor, guestCodePage, last, pcCodePage, singleUnit, target) != pmTrue ||
        m.read(target, singleUnit)[0] != stringTerminator {
        t.Fatal("empty string at the end of memory failed")
    }
}

// TestPMCharSteps walks an SBCS string in both directions without
// stepping past the terminator or before the first character.
func TestPMCharSteps(t *testing.T) {
    const (
        next     = "PMWIN.791" // WinNextChar.
        previous = "PMWIN.795" // WinPrevChar.
        missing  = dwordMask   // Request queue fallback.
        country  = 0           // Reserved by both functions.
        last     = rasterPage + page - singleUnit
    )

    m := newAPIMachine(t)
    text := []byte{'a', 0x81, stringTerminator} // CP850 u with diaeresis.
    start := last + singleUnit - len(text)

    m.write(start, text)

    for _, cp := range []int{guestCodePage, pcCodePage, missing} {
        for i := range text {
            current := start + i
            forward := callOrdinal(t, m, next, pmAnchor, cp, country, current)
            backward := callOrdinal(t, m, previous, pmAnchor, cp, country, start, current)

            if forward != min(current + singleUnit, last) || backward != max(current - singleUnit, start) {
                t.Fatalf("CP%d offset %d returned %x and %x", cp, i, forward, backward)
            }
        }
    }

    classTestError(t, m, rcOK)

    if callOrdinal(t, m, previous, pmAnchor, guestCodePage, country, last, start) != nullPointer {
        t.Fatal("moved before the start of the supplied string")
    }

    classTestError(t, m, pmerrInvalidStringParm)

    m.write(last, []byte{'x'})

    if callOrdinal(t, m, next, pmAnchor, guestCodePage, country, last) != nullPointer {
        t.Fatal("returned an unmapped address")
    }

    classTestError(t, m, pmerrInvalidStringParm)
}
