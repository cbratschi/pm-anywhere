package pm

import (
    "strings"
    "unicode"
    "unicode/utf16"

    "golang.org/x/text/encoding/charmap"
)

// The OS/2 Universal Language Support library has its own error namespace.
const (
    ulsBadHandle   = 0x20408
    ulsNoMemory    = 0x2040d
    ulsInvalid     = 0x2040e
    ulsBadObject   = 0x2040f
    ulsNoMatch     = 0x20411
    ulsBufferFull  = 0x20412
    ulsUnsupported = 0x20414
)

// unicodeState owns guest-visible result buffers, locale handles and the
// stable character type table. Each machine has an independent locale cache.
type unicodeState struct {
    blocks   map[int]bool // True for a UniLconv, false for an allocated string.
    types    int          // Base of the lazily initialized UNICTYPE table.
    locales  map[int]*guestLocale
    fallback *guestLocale
}

// unicodeAPI handles LIBUNI and UCONV calls. All string lengths except
// byte-side converter counts are measured in 16-bit guest code units.
func (m *Machine) unicodeAPI(api string, p params) int {
    ch := rune(p[1] & 65535)

    var ok bool

    switch api {
        case "UniMapCpToUcsCp", "UniCreateUconvObject", "UniFreeUconvObject",
            "UniUconvToUcs", "UniUconvFromUcs", "UniQueryUconvObject":
            return m.converterAPI(api, p)

        case "UniCreateLocaleObject", "UniFreeLocaleObject", "UniQueryLocaleInfo",
            "UniQueryLocaleItem", "UniFreeLocaleInfo", "UniFreeMem",
            "UniMapCtryToLocale", "UniStrcoll", "UniStrxfrm":
            return m.localeAPI(api, p)

        case "UniStrlen":
            return len(m.wideString(p[0], 1 << 20))

        case "UniStrncmp":
            left := m.wideString(p[0], p[2])
            right := m.wideString(p[1], p[2])

            for i := range min(len(left), len(right)) {
                if left[i] != right[i] {
                    return int(left[i]) - int(right[i])
                }
            }

            return len(left) - len(right)

        case "UniQueryCharType":
            return m.characterType(rune(p[0] & 65535))

        case "UniTransLower":
            return int(unicode.ToLower(ch))

        case "UniTransUpper":
            return int(unicode.ToUpper(ch))

        case "UniTolower":
            return int(unicode.ToLower(rune(p[0] & 65535)))

        case "UniToupper":
            return int(unicode.ToUpper(rune(p[0] & 65535)))

        case "UniQueryXdigit":
            ok = unicode.Is(unicode.Hex_Digit, ch)

        case "UniQuerySpace":
            ok = unicode.IsSpace(ch)

        case "UniQueryPrint":
            ok = unicode.IsPrint(ch)

        case "UniQueryGraph":
            ok = unicode.IsGraphic(ch) && !unicode.IsSpace(ch)

        case "UniQueryCntrl":
            ok = unicode.IsControl(ch)

        case "UniQueryAlpha":
            ok = unicode.IsLetter(ch)

        case "UniQueryUpper":
            ok = unicode.IsUpper(ch)

        case "UniQueryPunct":
            ok = unicode.IsPunct(ch) || unicode.IsSymbol(ch)

        case "UniQueryLower":
            ok = unicode.IsLower(ch)

        case "UniQueryDigit":
            ok = unicode.IsDigit(ch)

        case "UniQueryAlnum":
            ok = unicode.IsLetter(ch) || unicode.IsDigit(ch)
    }

    if ok {
        return 1
    }

    return 0
}

// maxWideUnits bounds wide string scans in 16-bit units. Limiting a
// guest string keeps an unterminated read from consuming the whole heap.
const maxWideUnits = 1 << 20

// wideString reads an optionally terminated guest string up to limit units.
// Stop on the first zero without probing an unmapped page past the terminator.
func (m *Machine) wideString(address, limit int) []uint16 {
    if address == 0 {
        return nil
    }

    limit = min(limit, 1 << 20)
    units := make([]uint16, 0, min(limit, 64))

    for len(units) < limit {
        count := min(limit - len(units), max(1, (page - address % page) / 2))
        data := m.read(address, count * 2)

        for i := range count {
            unit := le.Uint16(data[2 * i:])

            if unit == 0 {
                return units
            }

            units = append(units, unit)
        }

        address += 2 * count
    }

    return units
}

// wideBytes encodes a Unicode string including a terminating guest NUL.
func wideBytes(value string) []byte {
    units := utf16.Encode([]rune(value))
    data := make([]byte, 2 * (len(units) + 1))

    for i, unit := range units {
        le.PutUint16(data[2 * i:], unit)
    }

    return data
}

// singleBytePages maps the guest's PC and Western Windows code pages.
var singleBytePages = map[int]*charmap.Charmap{
    437:  charmap.CodePage437,
    850:  charmap.CodePage850,
    1252: charmap.Windows1252,
}

// converterAPI selects an immutable SBCS converter. Handles are the OS/2
// code page numbers, so all users of the default CP850 table share it.
func (m *Machine) converterAPI(api string, p params) int {
    switch api {
        case "UniMapCpToUcsCp":
            cp := p[0]

            if cp == 0 {
                cp = 850
            }

            name := singleBytePages[cp]

            if name == nil {
                return ulsNoMatch
            }

            value := wideBytes(converterName(cp))

            if len(value) > p[2] {
                return ulsBufferFull
            }

            m.write(p[1], value)

            return 0

        case "UniCreateUconvObject":
            name := strings.ToUpper(string(utf16.Decode(m.wideString(p[0], 128))))
            name, _, _ = strings.Cut(name, "@")

            if name == "" {
                name = "IBM-850"
            }

            for cp := range singleBytePages {
                if name == converterName(cp) {
                    m.words(p[1], cp)

                    return 0
                }
            }

            return ulsNoMatch
    }

    table := singleBytePages[p[0]]

    if table == nil {
        return ulsBadObject
    }

    switch api {
        case "UniFreeUconvObject":
            return 0

        case "UniQueryUconvObject":
            return m.queryConverter(p)

        default:
            return m.convertString(table, p, api == "UniUconvFromUcs")
    }
}

// converterName returns the canonical OS/2 name of a supported table.
func converterName(cp int) string {
    switch cp {
        case 437:
            return "IBM-437"

        case 1252:
            return "IBM-1252"

        default:
            return "IBM-850"
    }
}

// queryConverter writes optional uconv_attribute_t, lead byte, continuation
// byte and user-defined range tables for a stateless single-byte encoding.
func (m *Machine) queryConverter(p params) int {
    if p[1] != 0 {
        if p[2] < 60 {
            return ulsInvalid
        }

        data := make([]byte, 60)
        encoding := uint16(0x3100)

        if p[0] == 1252 {
            encoding = 0x4105
        }

        copy(data[4:], []byte{1, 1, 1, 1})
        le.PutUint16(data[8:], encoding)
        le.PutUint32(data[16:], 0xffffffff)

        data[10] = 3
        data[24] = 1
        data[26] = 1
        data[28] = '?'

        le.PutUint16(data[44:], 0xfffd)
        m.write(p[1], data)
    }

    if p[3] != 0 {
        table := make([]byte, 256)

        for i := range table {
            table[i] = 1
        }

        m.write(p[3], table)
    }

    if p[4] != 0 {
        m.write(p[4], make([]byte, 256))
    }

    if p[5] != 0 {
        m.write(p[5], make([]byte, 128))
    }

    return 0
}

// convertString converts a bounded prefix in either direction and advances
// the caller's pointers and remaining counts. Substitutions are counted even
// when the destination fills and the caller has to resume the operation.
func (m *Machine) convertString(table *charmap.Charmap, p params, fromUCS bool) int {
    src, left := m.word(p[1]), m.word(p[2])
    dst, room := m.word(p[3]), m.word(p[4])
    count := min(left, room, 1 << 20)
    consumed, produced := count, 2 * count
    substitutions := 0

    if fromUCS {
        consumed, produced = 2 * count, count
    }

    input := m.read(src, consumed)
    output := make([]byte, produced)

    if fromUCS {
        for i := range count {
            ch, ok := table.EncodeRune(rune(le.Uint16(input[2 * i:])))

            if !ok {
                ch = '?'

                substitutions++
            }

            output[i] = ch
        }
    } else {
        for i, c := range input {
            ch := table.DecodeByte(c)

            if ch == unicode.ReplacementChar {
                substitutions++
            }

            le.PutUint16(output[2 * i:], uint16(ch))
        }
    }

    m.write(dst, output)
    m.words(p[1], src + consumed)
    m.words(p[2], left - count)
    m.words(p[3], dst + produced)
    m.words(p[4], room - count)

    if p[5] != 0 {
        m.words(p[5], substitutions)
    }

    if count < left {
        return ulsBufferFull
    }

    return 0
}
