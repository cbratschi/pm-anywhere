package pm

import "testing"

// TestPaletteInfo checks the Toolkit's two call forms, element counts,
// packed flags and a short indexed destination. A document and a second
// window must be able to query the same live HPAL.
func TestPaletteInfo(t *testing.T) {
    const (
        info      = "PMGPI.597" // GpiQueryPaletteInfo
        first     = 0           // First palette index.
        second    = first + 1
        sizeOnly  = 0 // Query the number of ULONGs without a destination.
        input     = rasterPage
        colors    = 3 // Reserved, ordinary and last entries below.
        output    = input + colors * dwordBytes
        sample    = 0x123456 // Deliberately different from the device defaults.
        flagged   = paletteReserved | sample
        middle    = 0x789abc
        end       = 0xcab001
        untouched = 0x7ffeed           // Detect a half pair or a write past the table.
        short     = colorPairWords + 1 // Room for part of the second pair.
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.words(input, flagged, middle, end)

    pal := m.gpiCreatePalette(params{pmAnchor, noColorOptions, paletteRGB, colors, input})

    if pal == nullHandle {
        t.Fatal("could not create the test palette")
    }

    if callOrdinal(t, m, info, pal, nullHandle, noColorOptions, first, sizeOnly, nullPointer) != colors ||
        callOrdinal(t, m, info, pal, nullHandle, queryIndexes, second, sizeOnly, nullPointer) !=
            (colors - second) * colorPairWords {
        t.Fatal("wrong palette size in ULONGs")
    }

    m.words(output + colorPairWords * dwordBytes, untouched)

    if callOrdinal(t, m, info, pal, nullHandle, queryIndexes, first, short, output) != colorPairWords ||
        m.word(output) != first || m.word(output + dwordBytes) != flagged ||
        m.word(output + colorPairWords * dwordBytes) != untouched {
        t.Fatal("lost a palette flag or returned half an index and color pair")
    }

    if callOrdinal(t, m, info, pal, h, noColorOptions, second, colors, output) != colors - second ||
        m.word(output) != middle || m.word(output + dwordBytes) != end ||
        m.word(output + colorPairWords * dwordBytes) != untouched {
        t.Fatal("query continued past the final palette entry")
    }

    if m.gpiCreateLogColorTable(params{h, resetColors, paletteRGB, first, colors, input}) != pmTrue ||
        callOrdinal(t, m, info, nullHandle, h, noColorOptions, first, sizeOnly, nullPointer) != len(pmPalette) ||
        callOrdinal(t, m, info, nullHandle, h, noColorOptions, first, colors, output) != colors ||
        m.word(output) != pmPalette[first] || m.word(output + dwordBytes) != pmPalette[second] {
        t.Fatal("a logical color table replaced the device defaults")
    }

    if m.gpiSelectPalette(params{h, pal}) != nullHandle {
        t.Fatal("could not select the test palette")
    }

    m.pushFrame()

    if callOrdinal(t, m, info, pal, nullHandle, noColorOptions, first, colors, output) != colors ||
        m.word(output) != flagged || m.gpiDeletePalette(params{pal}) != pmFalse {
        t.Fatal("the owner's selected palette was lost or could be deleted from another window")
    }

    if m.gpiSelectPalette(params{m.clientHWND, pal}) != nullHandle ||
        m.gpiQueryPalette(params{m.clientHWND}) != pal {
        t.Fatal("could not select the process palette in a second window")
    }
}

// TestPaletteBuffers keeps an inaccessible page after a single valid word.
// Neither a failed query nor an invalid update may change any earlier entry.
func TestPaletteBuffers(t *testing.T) {
    const (
        first      = 0 // Initial color index.
        input      = rasterPage
        final      = rasterPage + page - dwordBytes
        count      = 2 // Cross the last mapped ULONG when starting at final.
        color      = 0x3481ff
        guard      = 0xfedbad
        incomplete = colorPairWords - 1
        stale      = 0xfffe // Outside the fixture's allocated handles.
    )

    m := newAPIMachine(t)

    m.words(input, color, paletteReserved)
    m.words(final, guard)

    if m.gpiCreatePalette(params{pmAnchor, noColorOptions, paletteRGB, count, final}) != nullHandle {
        t.Fatal("created a palette from a partial input")
    }

    pal := m.gpiCreatePalette(params{pmAnchor, noColorOptions, paletteRGB, count, input})

    if pal == nullHandle || m.gpiSetPaletteEntries(params{pal, paletteRGB, first, count, final}) != pmFalse ||
        m.gpiAnimatePalette(params{pal, paletteRGB, first, count, final}) != paletteError ||
        m.palettes[pal][first] != color {
        t.Fatal("invalid update changed a palette")
    }

    if got := m.gpiQueryPaletteInfo(params{pal, stale, queryIndexes, first, incomplete, final}); got != 0 {
        t.Fatal("returned half an index and color pair")
    }

    cases := []struct {
        args params
        code int
    }{
        {params{nullHandle, stale}, pmerrInvHPS},
        {params{stale, m.clientHWND}, pmerrInvHPAL},
        {params{pal, nullHandle, queryRealized}, pmerrInvColorOptions},
        {params{pal, nullHandle, noColorOptions, dwordMask}, pmerrInvColorStartIndex},
        {params{pal, nullHandle, noColorOptions, first, count, final}, pmerrInvLengthOrCount},
        {params{pal, nullHandle, noColorOptions, first, count, nullPointer}, pmerrInvLengthOrCount},
    }

    for _, tc := range cases {
        checkGPIError(t, m, m.gpiQueryPaletteInfo(tc.args), paletteError, tc.code)
    }

    if m.word(final) != guard {
        t.Fatal("a partial query overwrote the first output word")
    }
}
