package pm

import (
    "testing"

    "pmanywhere/internal/pmfont"
)

// The packed query fixture holds a LONG count, a CP850 name and an array.
// The match and selection offsets are independent of the record writer.
const (
    queryCount     = rasterPage
    queryName      = queryCount + dwordBytes
    queryRecords   = queryName + fontNameBytes
    querySelection = 148 // FONTMETRICS.fsSelection.
    queryMatch     = 204 // FONTMETRICS.lMatch.
    queryOne       = 1   // Ask for only one matching FONTMETRICS record.
    queryNone      = 0   // Query only the number of remaining records.
    queryNoBuffer  = 0   // No FONTMETRICS buffer length in a count-only request.
)

// TestFontCatalog verifies catalog inclusion and exclusion, the count-only
// phase and the absence of invented matches for unsupported faces.
func TestFontCatalog(t *testing.T) {
    m := newAPIMachine(t)
    ps := m.winGetPS(params{m.clientHWND})

    count := func(options, name int) int {
        m.words(queryCount, queryNone)

        result := callOrdinal(t, m, "PMGPI.586", ps, options, name, queryCount, queryNoBuffer, nullPointer)

        if got := m.word(queryCount); got != queryNone {
            t.Fatalf("the count phase wrote %d records", got)
        }

        return result
    }

    total := count(qfPublic, nullPointer)

    if total <= queryOne || count(qfPublic | qfPrivate, nullPointer) != total ||
        count(qfPublic | qfNoDevice, nullPointer) != total ||
        count(qfPrivate, nullPointer) != queryNone ||
        count(qfPublic | qfNoGeneric, nullPointer) != queryNone {
        t.Fatal("public, private or generic font filtering returned the wrong count")
    }

    for _, name := range []string{"", "Uninstalled typeface"} {
        m.putText(queryName, name, fontNameBytes)

        if count(qfPublic, queryName) != queryNone {
            t.Fatalf("reported a font for %q", name)
        }
    }

    for _, name := range []string{"System VIO", "Go Mono Bold"} {
        m.putText(queryName, name, fontNameBytes)

        if count(qfPublic, queryName) != queryOne {
            t.Fatalf("expected one accessible face for %q", name)
        }
    }

    m.putText(queryName, "System VIO", fontNameBytes)
    m.words(queryCount, queryOne)

    if m.gpiQueryFonts(params{ps, qfPublic, queryName, queryCount, testFontMetricsBytes, queryRecords}) != queryNone ||
        m.word(queryRecords + fmDefnOffset) & (fmDefnGeneric | fmDefnOutline) != fmDefnGeneric {
        t.Fatal("a logical screen cell advertised an unavailable scalable font")
    }

    if m.winReleasePS(params{ps}) != pmTrue {
        t.Fatal("the catalog consumed its presentation space")
    }
}

// TestFontQueryRecords retrieves a short prefix of the public catalog and
// checks record stride, truncation and writes at the end of the array.
func TestFontQueryRecords(t *testing.T) {
    const (
        recordSize = 2 * fontNameBytes // Only the family and face strings fit.
        sentinel   = 0xa1d43829        // Distinct bytes immediately after the last permitted write.
    )

    m := newAPIMachine(t)
    window := m.clientHWND
    aliases := []string{"WarpSans", "Helvetica", "Courier", "System VIO"}
    end := queryRecords + len(aliases) * recordSize

    m.words(queryCount, queryNone)

    total := m.gpiQueryFonts(params{window, qfPublic, nullPointer, queryCount, testFontMetricsBytes})

    m.words(queryCount, len(aliases))
    m.words(end, sentinel)

    remaining := m.gpiQueryFonts(params{window, qfPublic, nullPointer, queryCount, recordSize, queryRecords})

    if remaining != total - len(aliases) || m.word(queryCount) != len(aliases) || m.word(end) != sentinel {
        t.Fatalf("short records changed the count or overran the array: total %d, left %d", total, remaining)
    }

    for index, expected := range aliases {
        addr := queryRecords + index * recordSize

        if m.textLimit(addr, fontNameBytes) != expected || m.textLimit(addr + fontNameBytes, fontNameBytes) != expected {
            t.Fatalf("wrong face or family for alias %q", expected)
        }
    }
}

// TestFontQueryMatch round-trips a physical face through a reusable FATTRS
// match while a dialog borrows a PS from its inactive document.
func TestFontQueryMatch(t *testing.T) {
    const (
        family      = "Go Mono"
        name        = "Go Mono Bold Italic"
        logicalID   = defaultSetID + 1
        attrs       = queryRecords + testFontMetricsBytes
        wantedStyle = fattrSelBold | fattrSelItalic
        definition  = fmDefnOutline | fmDefnGeneric
    )

    m := newAPIMachine(t)
    owner := m.Presentation

    m.pushFrame()

    dialog := m.Presentation
    ps := m.winGetPS(params{owner.clientHWND})
    args := []int{ps, qfPublic, queryName, queryCount, testFontMetricsBytes, queryRecords}

    m.putText(queryName, name, fontNameBytes)
    m.words(queryCount, queryOne)

    if callOrdinal(t, m, "PMGPI.586", args...) != queryNone || m.word(queryCount) != queryOne ||
        m.text(queryRecords) != family || m.text(queryRecords + fontNameBytes) != name ||
        m.word(queryRecords + querySelection) & wantedStyle != wantedStyle ||
        m.word(queryRecords + fmDefnOffset) & definition != definition {
        t.Fatal("font enumeration lost the family, style, definition or record count")
    }

    match := m.word(queryRecords + queryMatch)

    if match <= 0 || callOrdinal(t, m, "PMGPI.586", args...) != queryNone ||
        m.word(queryRecords + queryMatch) != match {
        t.Fatal("repeated queries must identify the same font")
    }

    m.words(attrs, fontAttrsBytes, match)
    m.putText(attrs + 2 * dwordBytes, name, fontNameBytes)

    if callOrdinal(t, m, "PMGPI.368", ps, nullPointer, logicalID, attrs) == pmFalse {
        t.Fatal("GpiCreateLogFont rejected a returned match")
    }

    face := owner.fonts[pair{ps, logicalID}]

    if face.Name != name || !face.Bold || !face.Italic || !face.Metrics().Fixed ||
        face.Metrics().Source != name || m.Presentation != dialog || m.winReleasePS(params{ps}) != pmTrue {
        t.Fatal("the original outline or the caller's active frame changed")
    }
}

// TestFontMetricNames checks CP850 storage and lMatch reuse when an
// expanded logical name cannot fit in a fixed-width FATTRS record.
func TestFontMetricNames(t *testing.T) {
    const (
        encodedUmlaut = 0x81 // CP850 lowercase u with diaeresis.
        original      = "Grüner Messwert für grosse Bedienelemente"
        short         = "Grüner Messwert für grosse Bedi"
        attrs         = queryRecords + testFontMetricsBytes
        truncated     = fmTypeFaceTrunc | fmTypeFamTrunc
    )

    m := newAPIMachine(t)
    face := logicalFace(original, pmfont.Default.Size())

    m.fonts[pair{m.clientHWND, defaultSetID}] = face

    if m.gpiQueryFontMetrics(params{m.clientHWND, testFontMetricsBytes, queryRecords}) != pmTrue ||
        m.read(queryRecords, fontNameBytes)[2] != encodedUmlaut ||
        m.text(queryRecords + fontNameBytes) != short || m.word(queryRecords + fmTypeOffset) & truncated != truncated {
        t.Fatalf("invalid packed CP850 name %q", m.textLimit(queryRecords, fontNameBytes))
    }

    m.words(attrs, fontAttrsBytes, m.word(queryRecords + queryMatch))
    m.putText(attrs + 2 * dwordBytes, short, fontNameBytes)

    if m.fontAttributes(attrs, face.Size()) != face {
        t.Fatal("a truncated face could not be matched by its returned identifier")
    }
}

// TestFontQueryBounds validates both signed LONGs, a name ending exactly
// at the last mapped byte and failed writes before modifying guest data.
func TestFontQueryBounds(t *testing.T) {
    const (
        badLong   = 0xffffffff // Negative one in a guest LONG.
        finalWord = rasterPage + page - dwordBytes
        last      = rasterPage + page - 1
        sentinel  = 0x12345678 // Marker in the only mapped bytes of a short buffer.
    )

    m := newAPIMachine(t)
    args := params{m.clientHWND, qfPublic, nullPointer, queryCount, testFontMetricsBytes, queryRecords}

    m.words(queryCount, queryOne)

    for _, test := range []struct {
        param int
        value int
        code  int
    }{
        {0, nullHandle, pmerrInvHPS},
        {2, last + 1, pmerrParameterRange},
        {3, nullPointer, pmerrInvLengthOrCount},
        {4, badLong, pmerrInvLengthOrCount},
        {5, finalWord, pmerrInvLengthOrCount},
    } {
        invalid := args
        invalid[test.param] = test.value

        m.words(finalWord, sentinel)
        checkGPIError(t, m, m.gpiQueryFonts(invalid), gpiAltError, test.code)

        if m.word(finalWord) != sentinel || m.word(queryCount) != queryOne {
            t.Fatalf("invalid query modified guest data for parameter %d", test.param)
        }
    }

    checkGPIError(t, m, m.gpiQueryFontMetrics(params{m.clientHWND, fontNameBytes, finalWord}), pmFalse, pmerrInvLengthOrCount)

    m.words(queryCount, badLong)
    checkGPIError(t, m, m.gpiQueryFonts(args), gpiAltError, pmerrInvLengthOrCount)

    const name = "System VIO"

    args[2] = last - len(name)

    m.putText(args[2], name, len(name) + 1)
    m.words(queryCount, queryOne)

    if m.gpiQueryFonts(args) != queryNone || m.text(queryRecords + fontNameBytes) != name {
        t.Fatal("valid name read past the terminating NUL")
    }
}

// TestImageFontSizes checks exact FONTMETRICS point sizes and distinct
// GPI matches including sizes that do not occupy an integral number of pels.
func TestImageFontSizes(t *testing.T) {
    const nominalOffset = 138 // PMDEV.H FONTMETRICS.sNominalPointSize.

    m := newAPIMachine(t)
    ps := m.winGetPS(params{m.clientHWND})
    matches := make(map[int]bool)

    //independent catalog fixture in tenths of a point
    for name, expected := range map[string][]int{
        "Courier": {80, 100, 120},
        "Helv":    {80, 100, 120, 140, 180, 240},
    } {
        m.putText(queryName, name, fontNameBytes)
        m.words(queryCount, queryNone)

        args := params{ps, qfPublic, queryName, queryCount, testFontMetricsBytes, queryRecords}

        if count := m.gpiQueryFonts(args); count != len(expected) {
            t.Fatalf("%s reported %d screen sizes, want %d", name, count, len(expected))
        }

        m.words(queryCount, len(expected))

        if m.gpiQueryFonts(args) != queryNone || m.word(queryCount) != len(expected) {
            t.Fatalf("incomplete %s enumeration", name)
        }

        for index, size := range expected {
            address := queryRecords + index * testFontMetricsBytes
            match := m.word(address + queryMatch)
            nominal := m.word(address + nominalOffset) & wordMask
            face := m.matchedFonts.lookup(match, name, pmfont.Default.Size())

            if nominal != size || match == nullHandle || matches[match] ||
                face.NominalPoints * decipoints != size ||
                m.word(address + fmDefnOffset) & fmDefnOutline != 0 {
                t.Fatalf("%s at %d decipoints: size %d, match %d, face %v", name, size, nominal, match, face)
            }

            matches[match] = true
        }
    }
}
