package drivequota

import (
    "strings"
    "unicode"
    "unicode/utf16"
    "unicode/utf8"

    "golang.org/x/text/unicode/norm"
)

// RelativePathUnits reserves room for the drive prefix, a new leaf and
// a terminator within the OS/2 path budget. Storage counts 16-bit units.
// Each guest API still checks the byte count of its own encoded result.
const RelativePathUnits = 230

// PathKey returns the case-insensitive virtual name of a valid path.
// Compose decomposed host accents before case conversion, then compose
// the result as well. Never use this key in place of a host path.
func PathKey(name string) string {
    return norm.NFC.String(strings.ToUpper(norm.NFC.String(name)))
}

// PathUnits counts a normalized path in 16-bit Unicode units. A character
// outside the basic multilingual plane occupies two units in host snapshots.
func PathUnits(name string) int {
    units := 0

    for _, r := range name {
        units += utf16.RuneLen(r)
    }

    return units
}

// SafeText rejects malformed input before case conversion can alias it
// to another path. Direction controls can disguise a filename extension.
func SafeText(name string) bool {
    if !utf8.ValidString(name) {
        return false
    }

    for _, r := range name {
        if r < utf8.RuneSelf && !unicode.IsControl(r) {
            continue
        }

        if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) ||
            unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
            return false
        }
    }

    return true
}
