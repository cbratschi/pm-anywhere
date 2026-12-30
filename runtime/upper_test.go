package pm

import (
    "bytes"
    "testing"
)

// TestPMUpper checks the Toolkit's Spanish example and a byte that has
// different meanings on two guest code pages. The source ends on a page
// boundary so even a single read past the terminator would fail.
func TestPMUpper(t *testing.T) {
    const (
        upper        = "PMWIN.893" // WinUpper.
        upperChar    = "PMWIN.894" // WinUpperChar.
        selectPage   = "PMWIN.857" // WinSetCp.
        processPage  = 0           // Use the process default even with a different PM queue.
        spain        = 34          // Toolkit example country.
        swiss        = 41          // COUNTRY_SWITZERLAND.
        lowerEnye    = 0xa4        // CP850 small n with tilde.
        upperEnye    = 0xa5        // CP850 capital N with tilde.
        smallOStroke = 0x9b        // CP850 small o with stroke, CP437 cent sign.
        largeOStroke = 0x9d        // CP850 capital O with stroke.
        lowerUmlaut  = 0x81        // CP850 small u with diaeresis.
        upperUmlaut  = 0x9a        // CP850 capital U with diaeresis.
        sharpS       = 0xe1        // CP850 has no single-byte uppercase for this letter.
    )

    m := newAPIMachine(t)
    sample := append([]byte("hablas espa"), lowerEnye, 'o', 'l', '?', stringTerminator)
    want := append([]byte("HABLAS ESPA"), upperEnye, 'O', 'L', '?', stringTerminator)
    address := rasterPage + page - len(sample)

    m.write(address, sample)

    got := callOrdinal(t, m, upper, pmAnchor, guestCodePage, spain, address)

    if got != len(want) - singleUnit || !bytes.Equal(m.read(address, len(want)), want) {
        t.Fatalf("WinUpper returned %d, bytes %x", got, m.read(address, len(want)))
    }

    if callOrdinal(t, m, selectPage, pmQueue, pcCodePage) != pmTrue {
        t.Fatal("could not select the PC message queue")
    }

    for _, tc := range []struct{ cp, value, want int }{
        {processPage, smallOStroke, largeOStroke},
        {pcCodePage, smallOStroke, smallOStroke},
        {guestCodePage, lowerUmlaut, upperUmlaut},
        {guestCodePage, sharpS, sharpS},
        {guestCodePage, 'X', 'X'},
        {guestCodePage, '-', '-'},
    } {
        actual := callOrdinal(t, m, upperChar, pmAnchor, tc.cp, swiss, tc.value)

        if actual != tc.want {
            t.Fatalf("code page %d, character %#x became %#x, want %#x", tc.cp, tc.value, actual, tc.want)
        }
    }

    classTestError(t, m, rcOK)
}

// TestUpperBuffers verifies the independent PM terminator and DOS length
// rules. Invalid inputs must leave the source unchanged.
func TestUpperBuffers(t *testing.T) {
    const (
        upper       = "PMWIN.893" // WinUpper.
        upperChar   = "PMWIN.894" // WinUpperChar.
        mapCase     = "NLS.7"     // DosMapCase.
        missing     = dwordMask   // Unassigned code page.
        notSBCS     = byteMask + 1
        country     = rasterPage // COUNTRYCODE.
        address     = country + 2 * dwordBytes
        last        = rasterPage + page - singleUnit
        smallO      = 0x9b // CP437 cent sign, CP850 small o with stroke.
        capitalO    = 0x9d // CP850 capital O with stroke.
        guard       = 'g'  // Lowercase byte immediately after the counted range.
        emptyLength = 0    // No characters before the first NUL.
        firstLength = 1    // One character before the first NUL.
    )

    m := newAPIMachine(t)
    sample := []byte{'a', stringTerminator, smallO, 'z', guard}
    size := len(sample) - singleUnit

    m.write(address, sample)
    m.words(country, defaultPMCountry, pcCodePage)

    if callOrdinal(t, m, upper, pmAnchor, guestCodePage, defaultPMCountry, address) != firstLength ||
        callOrdinal(t, m, upper, pmAnchor, guestCodePage, defaultPMCountry, address + firstLength) != emptyLength ||
        !bytes.Equal(m.read(address, len(sample)), []byte{'A', stringTerminator, smallO, 'z', guard}) {
        t.Fatal("WinUpper did not stop at NUL")
    }

    classTestError(t, m, rcOK)

    if callOrdinal(t, m, mapCase, size, country, address) != rcOK ||
        !bytes.Equal(m.read(address, len(sample)), []byte{'A', stringTerminator, smallO, 'Z', guard}) {
        t.Fatal("DosMapCase did not use its explicit code page and length")
    }

    m.words(country, defaultPMCountry, currentPMCodePage)

    if callOrdinal(t, m, mapCase, size, country, address) != rcOK ||
        !bytes.Equal(m.read(address, len(sample)), []byte{'A', stringTerminator, capitalO, 'Z', guard}) {
        t.Fatal("DosMapCase did not use the process code page")
    }

    m.write(last, []byte{'x'})
    m.words(country, defaultPMCountry, missing)

    if callOrdinal(t, m, mapCase, size, country, address) != rcCodePageNotFound ||
        callOrdinal(t, m, mapCase, size, last, address) != rcInvalidParameter ||
        callOrdinal(t, m, mapCase, size, nullPointer, last) != rcInvalidParameter {
        t.Fatal("accepted an invalid COUNTRYCODE or incomplete counted string")
    }

    for _, data := range []int{nullPointer, last} {
        if callOrdinal(t, m, upper, pmAnchor, guestCodePage, defaultPMCountry, data) != pmFalse {
            t.Fatal("accepted a missing or unterminated string")
        }

        classTestError(t, m, pmerrInvalidStringParm)
    }

    if callOrdinal(t, m, upperChar, pmAnchor, guestCodePage, defaultPMCountry, notSBCS) != pmFalse {
        t.Fatal("truncated a multibyte value")
    }

    classTestError(t, m, pmerrInvalidStringParm)

    if callOrdinal(t, m, upperChar, pmAnchor, missing, defaultPMCountry, 'x') != pmFalse {
        t.Fatal("accepted an unsupported code page")
    }

    classTestError(t, m, pmerrInvCodepage)

    if m.read(last, singleUnit)[0] != 'x' {
        t.Fatal("invalid conversion changed the final byte")
    }
}
