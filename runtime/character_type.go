package pm

import (
    "unicode"

    "golang.org/x/text/unicode/bidi"
)

// characterType returns a stable guest pointer to the character's UNICTYPE
// record. Different lookups cannot overwrite a previously returned record.
func (m *Machine) characterType(ch rune) int {
    if m.nls.types == 0 {
        m.nls.types = m.allocatePMBlock(8 * 65536)

        if m.nls.types == 0 {
            return 0
        }
    }

    address := m.nls.types + int(ch) * 8
    flags, extended := characterFlags(ch)
    codePages := 0

    for cp, table := range singleBytePages {
        if _, ok := table.EncodeRune(ch); !ok {
            continue
        }

        switch cp {
            case 437:
                codePages |= 1

            case 850:
                codePages |= 2

            case 1252:
                codePages |= 8
        }
    }

    m.words(
        address,
        flags | characterDirection(ch) << 16 | characterSet(ch) << 24,
        extended | codePages << 16,
    )

    return address
}

// characterFlags builds OS/2 CT and C3 flags using the Unicode properties
// of one UCS-2 character. The flags can overlap, for example on hex digits.
func characterFlags(ch rune) (int, int) {
    flags, extended := 0, 0

    if ch <= 127 {
        flags |= 0x8000
    }

    if unicode.IsUpper(ch) {
        flags |= 1
    }

    if unicode.IsLower(ch) {
        flags |= 2
    }

    if unicode.IsDigit(ch) {
        flags |= 0x204
    }

    if unicode.IsSpace(ch) {
        flags |= 8
    }

    if unicode.IsPunct(ch) {
        flags |= 0x10
    }

    if unicode.IsControl(ch) || unicode.Is(unicode.Cf, ch) {
        flags |= 0x20
    }

    if ch == ' ' || ch == '\t' {
        flags |= 0x40
    }

    if unicode.Is(unicode.Hex_Digit, ch) {
        flags |= 0x80
    }

    if unicode.IsLetter(ch) {
        flags |= 0x300
        extended |= 0x8000
    }

    if unicode.IsGraphic(ch) && !unicode.IsSpace(ch) {
        flags |= 0x400
    }

    if unicode.IsPrint(ch) {
        flags |= 0x800
    }

    if unicode.IsNumber(ch) {
        flags |= 0x1000
    }

    if unicode.IsSymbol(ch) {
        flags |= 0x2000
        extended |= 8
    }

    if unicode.Is(unicode.Mn, ch) {
        extended |= 1
    }

    if unicode.Is(unicode.Diacritic, ch) {
        extended |= 2
    }

    switch {
        case unicode.Is(unicode.Katakana, ch):
            extended |= 0x10

        case unicode.Is(unicode.Hiragana, ch):
            extended |= 0x20

        case unicode.Is(unicode.Han, ch):
            extended |= 0x100
    }

    return flags, extended
}

// characterDirection translates Unicode bidirectional classes to the OS/2
// C2 values stored in the second byte pair of a type record.
func characterDirection(ch rune) int {
    properties, _ := bidi.LookupRune(ch)

    switch properties.Class() {
        case bidi.L:
            return 1

        case bidi.R, bidi.AL:
            return 2

        case bidi.EN:
            return 3

        case bidi.ES:
            return 4

        case bidi.ET:
            return 5

        case bidi.AN:
            return 6

        case bidi.CS:
            return 7

        case bidi.B:
            return 8

        case bidi.S:
            return 9

        case bidi.WS:
            return 10

        case bidi.ON:
            return 11
    }

    return 0
}

// characterSet classifies scripts and punctuation for the CHS field.
func characterSet(ch rune) int {
    scripts := [...]*unicode.RangeTable{
        unicode.Latin, unicode.Cyrillic, unicode.Arabic, unicode.Greek,
        unicode.Hebrew, unicode.Thai, unicode.Katakana, unicode.Hiragana,
        unicode.Hangul, unicode.Bopomofo, unicode.Devanagari, unicode.Telugu,
        unicode.Bengali, unicode.Gujarati, unicode.Gurmukhi, unicode.Tamil, unicode.Lao,
    }

    for i, table := range scripts {
        if unicode.Is(table, ch) {
            return i + 2
        }
    }

    switch {
        case unicode.Is(unicode.Ps, ch):
            return 0x20

        case unicode.Is(unicode.Pe, ch):
            return 0x21

        case unicode.Is(unicode.Sm, ch):
            return 0x23

        case unicode.Is(unicode.Pd, ch):
            return 0x27

        case unicode.Is(unicode.Sc, ch):
            return 0x28

        case unicode.IsControl(ch):
            return 0
    }

    return 1
}
