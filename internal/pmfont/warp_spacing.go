package pmfont

import (
    "maps"
    "slices"
    "strings"
    "unicode/utf8"

    "golang.org/x/text/encoding/charmap"
    "golang.org/x/text/unicode/norm"
)

// warpPairs holds optical offsets for the first glyph of a pair in
// TrueType units. A following letter always starts at its PM position.
// This prevents a string of pairs from moving a tab stop or cursor.
type warpPairs map[byte]map[byte]int

// pairShift compensates for the negative space under an arm or slant.
// Each correction uses one to three eighths of a source pixel. Even two
// consecutive shifts toward each other fit inside a one-pixel bearing.
func pairShift(first, next rune) int {
    const (
        light  = warpUnits / 8
        medium = warpUnits / 4
        strong = medium + light
    )

    switch {
        case strings.ContainsRune("ft", next) && strings.ContainsRune("abceghimnopsu", first):
            return -medium

        case strings.ContainsRune("TY", first) && strings.ContainsRune("Aaceoprsu", next):
            return strong

        case strings.ContainsRune("FVW", first) && strings.ContainsRune("Aaceogqs", next):
            return medium

        case strings.ContainsRune("AL", first) && strings.ContainsRune("TVWY", next):
            return strong

        case strings.ContainsRune("vwy", first) && strings.ContainsRune("aceoq", next):
            return medium

        case strings.ContainsRune("aceo", first) && strings.ContainsRune("vwy", next):
            return light

        default:
            return 0
    }
}

// spacing extends the same optical rules to accented CP850 letters.
// Never borrow space from a missing bearing or an empty screen cell.
func (s *strike) spacing() warpPairs {
    type letter struct {
        base  rune
        code  byte
        inset bool
    }

    var letters []letter

    for i := range s.Advances {
        code := byte(i)
        box := s.inkBounds(code)

        if box.Empty() {
            continue
        }

        base, _ := utf8.DecodeRuneInString(norm.NFD.String(string(charmap.CodePage850.DecodeByte(code))))

        letters = append(letters, letter{base, code, box.Min.X > 0})
    }

    pairs := make(warpPairs)

    for _, first := range letters {
        for _, next := range letters {
            delta := pairShift(first.base, next.base)

            if delta == 0 || delta < 0 && !first.inset || delta > 0 && !next.inset {
                continue
            }

            if pairs[first.code] == nil {
                pairs[first.code] = make(map[byte]int)
            }

            pairs[first.code][next.code] = delta
        }
    }

    return pairs
}

// positionTable exposes the portable painter's offsets to Core Text.
// OpenType PairPos format 1 uses XPlacement only. XAdvance remains the
// exact FOCA value in hmtx, even with consecutive overlapping pairs.
func (pairs warpPairs) positionTable() fontTable {
    const (
        format       = 1                              // PairPos and coverage format for sorted glyph arrays.
        xPlacement   = 0x0001                         // ValueFormat for the leading glyph.
        pairLookup   = 2                              // GPOS lookup type for pair positioning.
        single       = 1                              // One script, feature, lookup and pair subtable.
        first        = 0                              // Index of the only feature or lookup.
        noRequired   = 0xffff                         // The default language has no required feature.
        listHeader   = sfntWord + sfntLong + sfntWord // Count and a tag/offset record.
        scriptHeader = 2 * sfntWord                   // Default language offset and language count.
        gposHeader   = sfntLong + 3 * sfntWord          // Version and three list offsets.
        lookupList   = 2 * sfntWord                   // Count and first lookup offset.
        lookupHeader = 4 * sfntWord                   // Type, flags, count and one subtable offset.
        pairHeader   = 5 * sfntWord                   // Format, coverage offset, two formats and set count.
    )

    var scripts, features, lookups fontTable

    scripts.words(single)

    scripts = append(scripts, "DFLT"...)

    scripts.words(listHeader, scriptHeader, sfntReserved)
    scripts.words(sfntReserved, noRequired, single, first)

    features.words(single)

    features = append(features, "kern"...)

    features.words(listHeader, sfntReserved, single, first)

    lookups.words(single, lookupList, pairLookup, sfntReserved, single, lookupHeader)

    var coverage, offsets, sets fontTable

    coverage.words(format, len(pairs))

    start := pairHeader + len(pairs) * sfntWord

    for _, code := range slices.Sorted(maps.Keys(pairs)) {
        row := pairs[code]

        coverage.words(int(code) + warpFirstGlyph)
        offsets.words(start + len(sets))
        sets.words(len(row))

        for _, next := range slices.Sorted(maps.Keys(row)) {
            sets.words(int(next) + warpFirstGlyph, row[next])
        }
    }

    lookups.words(format, start + len(sets), xPlacement, sfntReserved, len(pairs))

    lookups = append(lookups, offsets...)
    lookups = append(lookups, sets...)
    lookups = append(lookups, coverage...)

    var table fontTable

    table.longs(sfntVersion)
    table.words(gposHeader, gposHeader + len(scripts), gposHeader + len(scripts) + len(features))

    table = append(table, scripts...)
    table = append(table, features...)

    return append(table, lookups...)
}
