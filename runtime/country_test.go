package pm

import (
    "bytes"
    "testing"
    "unicode/utf16"
)

// TestRegionalLocale covers POSIX, Core Foundation and browser identifiers
// including hosts where the display language differs from the region.
func TestRegionalLocale(t *testing.T) {
    for name, expected := range map[string]string{
        "de_CH":                    "de_CH",
        "fr-CH":                    "de_CH",
        "de-CH-u-hc-h23":           "de_CH",
        "en_CH@calendar=gregorian": "de_CH",
        "de_AT.UTF-8":              "de_AT",
        "de-DE":                    "de_DE",
        "en-GB":                    "en_GB",
        "en-US":                    "en_US",
        "C.UTF-8":                  "en_US",
        "":                         "en_US",
        "unknown":                  "en_US",
    } {
        if got := regionalLocale(name).name; got != expected {
            t.Errorf("%q selected %s, want %s", name, got, expected)
        }
    }
}

// TestCountryRecord uses independent offsets from OS2BASE.COUNTRYINFO.
// An explicit request must not change subsequent default locale queries.
func TestCountryRecord(t *testing.T) {
    const (
        reservedValue = 0           // The two reserved words must be cleared.
        query         = "NLS.5"     // DosQueryCtryInfo
        mapLocale     = "LIBUNI.67" // UniMapCtryToLocale
        request       = rasterPage
        requestBytes  = 2 * dwordBytes // COUNTRYCODE.country and codepage.
        dateOrder     = 8              // COUNTRYINFO.fsDateFmt.
        out           = request + requestBytes
        length        = 44 // Packed 32-bit COUNTRYINFO.
        actual        = out + length
        prefix        = 12 // First three ULONGs.
        currency      = 12
        separator     = 17
        date          = 21
        timeFormat    = 27
        reserved      = 28
        list          = 32
        nameCapacity  = 6    // Locale identifier and NUL in UCS-2.
        canary        = 0xaa // First untouched byte after a short query.
        missing       = 999  // Unassigned country in the test tables.
        clock12       = 0    // OS/2 12-hour clock.
    )

    m := newAPIMachine(t)
    m.nls.fallback = regionalLocale("de_CH")

    m.words(request, defaultPMCountry, defaultCodePage)

    if rc := callOrdinal(t, m, query, length, request, out, actual); rc != rcOK {
        t.Fatal(rc)
    }

    data := m.read(out, length)

    if m.word(out) != countryCH || m.word(out + dwordBytes) != m.processCodePage() ||
        m.word(out + dateOrder) != dayFirst || m.word(actual) != length ||
        !bytes.HasPrefix(data[currency:], []byte("CHF\x00")) || data[separator] != '\'' ||
        data[date] != '.' || data[timeFormat] != clock24 ||
        m.word(out + reserved) != reservedValue || data[list] != ';' {
        t.Fatalf("Swiss COUNTRYINFO %x", data)
    }

    m.words(request, countryUS, pcCodePage)

    if rc := callOrdinal(t, m, query, length, request, out, actual); rc != rcOK {
        t.Fatal(rc)
    }

    data = m.read(out, length)

    if m.word(out) != countryUS || m.word(out + dwordBytes) != pcCodePage ||
        m.word(out + dateOrder) != monthFirst || data[date] != '/' ||
        data[timeFormat] != clock12 || data[separator] != ',' {
        t.Fatalf("US COUNTRYINFO %x", data)
    }

    if callOrdinal(t, m, mapLocale, defaultPMCountry, out, nameCapacity) != rcOK ||
        string(utf16.Decode(m.wideString(out, nameCapacity))) != "de_CH" {
        t.Fatal("default country changed")
    }

    m.write(out, bytes.Repeat([]byte{canary}, length))

    if callOrdinal(t, m, query, prefix, nullPointer, out, actual) != rcOK ||
        m.word(actual) != prefix || m.word(out) != countryCH ||
        m.read(out + prefix, singleUnit)[0] != canary {
        t.Fatal("short query overwrote the guest buffer")
    }

    m.words(request, missing, defaultCodePage)

    if callOrdinal(t, m, query, length, request, out, actual) != rcNLSNoCtryCode ||
        callOrdinal(t, m, query, prefix - 1, request, out, actual) != rcBufferOverflow ||
        callOrdinal(t, m, query, length, nullPointer, nullPointer, actual) != rcInvalidParameter {
        t.Fatal("malformed query accepted")
    }
}
