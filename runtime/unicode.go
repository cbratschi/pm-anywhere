package pm

import (
    "strconv"
    "strings"
    "unicode"
    "unicode/utf16"

    "golang.org/x/text/encoding/charmap"
    "pmanywhere/internal/os2text"
)

// The OS/2 Universal Language Support library has its own error namespace.
const (
    ulsIllegalSequence = 0x20402 // ULS_ILLEGALSEQUENCE
    ulsBadHandle       = 0x20408
    ulsNoMemory        = 0x2040d
    ulsInvalid         = 0x2040e
    ulsBadObject       = 0x2040f
    ulsNoMatch         = 0x20411
    ulsBufferFull      = 0x20412
    ulsUnsupported     = 0x20414
    ulsBadAttr         = 0x20415 // ULS_BADATTR
)

// unicodeState owns guest-visible result buffers, locale and conversion
// handles and the stable character type table for one process.
type unicodeState struct {
    converters map[int]*uconvObject
    blocks     map[int]bool // True for a UniLconv, false for an allocated string.
    types      int          // Base of the lazily initialized UNICTYPE table.
    locales    map[int]*guestLocale
    fallback   *guestLocale
}

// maxWideUnits bounds wide string scans in 16-bit units. Limiting a
// guest string keeps an unterminated read from consuming the whole heap.
const maxWideUnits = 1 << 20

// uniStrlen counts guest code units before a NUL or the scan limit.
func (m *Machine) uniStrlen(p params) int {
    return len(m.wideString(p[0], maxWideUnits))
}

// uniStrncmp compares at most the supplied number of 16-bit guest code units.
func (m *Machine) uniStrncmp(p params) int {
    left := m.wideString(p[0], p[2])
    right := m.wideString(p[1], p[2])

    for i := range min(len(left), len(right)) {
        if left[i] != right[i] {
            return int(left[i]) - int(right[i])
        }
    }

    return len(left) - len(right)
}

// uniQueryCharType returns the guest character type record for the low word.
func (m *Machine) uniQueryCharType(p params) int {
    return m.characterType(rune(p[0] & wordMask))
}

// uniTransLower converts the supplied code unit to lowercase using the virtual
// Unicode table.
func (m *Machine) uniTransLower(p params) int {
    return int(unicode.ToLower(rune(p[1] & wordMask)))
}

// uniTransUpper converts the supplied code unit to uppercase using the virtual
// Unicode table.
func (m *Machine) uniTransUpper(p params) int {
    return int(unicode.ToUpper(rune(p[1] & wordMask)))
}

// uniTolower converts the low word of the first argument to lowercase.
func (m *Machine) uniTolower(p params) int {
    return int(unicode.ToLower(rune(p[0] & wordMask)))
}

// uniToupper converts the low word of the first argument to uppercase.
func (m *Machine) uniToupper(p params) int {
    return int(unicode.ToUpper(rune(p[0] & wordMask)))
}

// uniQueryXdigit reports whether the code unit is a hexadecimal digit.
func (m *Machine) uniQueryXdigit(p params) int {
    return guestBool(unicode.Is(unicode.Hex_Digit, rune(p[1] & wordMask)))
}

// uniQuerySpace recognizes Unicode whitespace.
func (m *Machine) uniQuerySpace(p params) int {
    return guestBool(unicode.IsSpace(rune(p[1] & wordMask)))
}

// uniQueryPrint reports whether the character is printable.
func (m *Machine) uniQueryPrint(p params) int {
    return guestBool(unicode.IsPrint(rune(p[1] & wordMask)))
}

// uniQueryGraph recognizes graphic characters other than spaces.
func (m *Machine) uniQueryGraph(p params) int {
    ch := rune(p[1] & wordMask)

    return guestBool(unicode.IsGraphic(ch) && !unicode.IsSpace(ch))
}

// uniQueryCntrl recognizes Unicode control characters.
func (m *Machine) uniQueryCntrl(p params) int {
    return guestBool(unicode.IsControl(rune(p[1] & wordMask)))
}

// uniQueryAlpha recognizes Unicode letters.
func (m *Machine) uniQueryAlpha(p params) int {
    return guestBool(unicode.IsLetter(rune(p[1] & wordMask)))
}

// uniQueryUpper recognizes uppercase letters.
func (m *Machine) uniQueryUpper(p params) int {
    return guestBool(unicode.IsUpper(rune(p[1] & wordMask)))
}

// uniQueryPunct recognizes punctuation and symbols.
func (m *Machine) uniQueryPunct(p params) int {
    ch := rune(p[1] & wordMask)

    return guestBool(unicode.IsPunct(ch) || unicode.IsSymbol(ch))
}

// uniQueryLower recognizes lowercase letters.
func (m *Machine) uniQueryLower(p params) int {
    return guestBool(unicode.IsLower(rune(p[1] & wordMask)))
}

// uniQueryDigit recognizes Unicode decimal digits.
func (m *Machine) uniQueryDigit(p params) int {
    return guestBool(unicode.IsDigit(rune(p[1] & wordMask)))
}

// uniQueryAlnum recognizes letters and decimal digits.
func (m *Machine) uniQueryAlnum(p params) int {
    ch := rune(p[1] & wordMask)

    return guestBool(unicode.IsLetter(ch) || unicode.IsDigit(ch))
}

// wideString reads an optionally terminated guest string up to limit units.
// Stop on the first zero without probing an unmapped page past the terminator.
func (m *Machine) wideString(address, limit int) []uint16 {
    if address == 0 {
        return nil
    }

    limit = min(limit, maxWideUnits)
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

// windowsWestern is the OS/2 number for the Western Windows conversion table.
const windowsWestern = 1252

// singleBytePages maps the guest's PC and Western Windows code pages.
var singleBytePages = map[int]*charmap.Charmap{
    pcCodePage:     charmap.CodePage437,
    guestCodePage:  os2text.Page850,
    windowsWestern: charmap.Windows1252,
}

// converterName returns the canonical OS/2 name of a supported table.
func converterName(cp int) string {
    return "IBM-" + strconv.Itoa(cp)
}

// uniMapCpToUcsCp returns a terminated Unicode converter name. Both the
// supplied capacity and the required size count UniChars.
func (m *Machine) uniMapCpToUcsCp(p params) int {
    const defaultPage = 0 // Select the current process encoding.

    cp := p[0]

    if cp == defaultPage {
        cp = m.processCodePage()
    }

    if cp != utf8CodePage && singleBytePages[cp] == nil {
        return ulsInvalid
    }

    value := wideBytes(converterName(cp))

    if len(value) / wordBytes > p[2] {
        return ulsBufferFull
    }

    if !m.guestBuffer(p[1], len(value), writeAccess) {
        return ulsInvalid
    }

    m.write(p[1], value)

    return rcOK
}

// uniCreateUconvObject opens a private converter with its own attributes.
// An empty Unicode name selects the simulated process code page.
func (m *Machine) uniCreateUconvObject(p params) int {
    const (
        maxName    = 128 // Bound a modifier list in UCS-2 units.
        maxObjects = 128 // Match the per-process locale object limit.
    )

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return ulsInvalid
    }

    data, terminated, ok := m.unicodeUnits(p[0], maxName, wordBytes)

    if !ok || !terminated {
        return ulsInvalid
    }

    var name strings.Builder

    for i := 0; i < len(data) - wordBytes; i += wordBytes {
        name.WriteRune(rune(le.Uint16(data[i:])))
    }

    table, modifiers, specified := strings.Cut(name.String(), "@")

    if specified && modifiers == "" {
        return ulsInvalid
    }

    if table == "" {
        table = converterName(m.processCodePage())
    }

    cp, ok := converterPage(table)

    if !ok {
        return ulsInvalid
    }

    object := newUconv(cp)

    if rc := object.setModifiers(modifiers); rc != rcOK {
        return rc
    }

    if len(m.nls.converters) >= maxObjects {
        return ulsNoMemory
    }

    if m.nls.converters == nil {
        m.nls.converters = make(map[int]*uconvObject)
    }

    handle := m.next()
    m.nls.converters[handle] = object

    m.words(p[1], handle)

    return rcOK
}

// converterPage handles named OS/2 ULS converters independently of the
// much smaller set of prepared process and PM queue code pages.
func converterPage(name string) (int, bool) {
    if strings.EqualFold(name, converterName(utf8CodePage)) ||
        strings.EqualFold(name, "UTF-8") || strings.EqualFold(name, "UTF8") {
        return utf8CodePage, true
    }

    for cp := range singleBytePages {
        if strings.EqualFold(name, converterName(cp)) {
            return cp, true
        }
    }

    return 0, false
}

// uniFreeUconvObject retires one handle, leaving other converters intact.
func (m *Machine) uniFreeUconvObject(p params) int {
    if m.nls.converters[p[0]] == nil {
        return ulsBadObject
    }

    delete(m.nls.converters, p[0])

    return rcOK
}

// uniQueryUconvObject writes optional attributes, start-byte lengths,
// continuation flags and user-defined character ranges for a single-byte
// encoding. Validate all four output buffers before copying the first one.
func (m *Machine) uniQueryUconvObject(p params) int {
    object := m.nls.converters[p[0]]

    if object == nil {
        return ulsBadObject
    }

    const (
        tableBytes = byteMask + 1 // One length or continuation flag for each byte.
        userRanges = 32           // UCONV.H udcrange_t array of USHORT pairs.
        rangeBytes = userRanges * 2 * wordBytes
    )

    attrs, size, first, other, ranges := p[1], p[2], p[3], p[4], p[5]

    if attrs != nullPointer && (size < uconvSize || !m.guestBuffer(attrs, uconvSize, writeAccess)) ||
        first != nullPointer && !m.guestBuffer(first, tableBytes, writeAccess) ||
        other != nullPointer && !m.guestBuffer(other, tableBytes, writeAccess) ||
        ranges != nullPointer && !m.guestBuffer(ranges, rangeBytes, writeAccess) {
        return ulsInvalid
    }

    if attrs != nullPointer {
        m.write(attrs, object.attributes())
    }

    if first != nullPointer {
        table := make([]byte, tableBytes)

        for i := range table {
            table[i] = object.leadLength(byte(i))
        }

        m.write(first, table)
    }

    if other != nullPointer {
        table := make([]byte, tableBytes)

        if object.scheme == esidUTF8 {
            for i := utf8Continuation; i < utf8Lead; i++ {
                table[i] = singleUnit
            }
        }

        m.write(other, table)
    }

    if ranges != nullPointer {
        m.write(ranges, make([]byte, rangeBytes))
    }

    return rcOK
}

// uniSetUconvObject reads a complete uconv_attribute_t in guest layout.
// A rejected update leaves the converter unchanged.
func (m *Machine) uniSetUconvObject(p params) int {
    object := m.nls.converters[p[0]]

    if object == nil {
        return ulsBadObject
    }

    if !m.guestBuffer(p[1], uconvSize, readAccess) {
        return ulsBadAttr
    }

    return object.setAttributes(m.read(p[1], uconvSize))
}
