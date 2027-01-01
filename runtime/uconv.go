package pm

import (
    "encoding/binary"
    "strconv"
    "strings"
    "unicode"

    "golang.org/x/text/encoding/charmap"

    "pmanywhere/internal/vio"
)

// Offsets in the OS/2 Toolkit's version-zero uconv_attribute_t, in bytes.
// The four read-only length fields precede the USHORT encoding scheme.
// The two substitution arrays reserve sixteen bytes each in the 32-bit ABI.
const (
    uconvLengths    = dwordBytes
    uconvMaxBytes   = uconvLengths + 1 // mb_max_len follows mb_min_len.
    uconvScheme     = uconvLengths + 4
    uconvOptions    = uconvScheme + wordBytes
    uconvState      = uconvOptions + 1
    uconvSource     = uconvState + 1
    uconvTarget     = uconvSource + wordBytes
    uconvDisplay    = uconvTarget + wordBytes
    uconvType       = uconvDisplay + dwordBytes
    uconvSubLength  = uconvType + dwordBytes
    uconvWideLength = uconvSubLength + wordBytes
    uconvSub        = uconvWideLength + wordBytes
    uconvWide       = uconvSub + 16
    uconvSize       = uconvWide + 8 * wordBytes
)

// UCONV.H substitution flags, conversion types, encoding schemes and
// byte-order markers. ENDIAN_SYSTEM always means the emulated i386.
const (
    substituteFromUCS = 1 // UCONV_OPTION_SUBSTITUTE_FROM_UNICODE
    substituteToUCS   = 2 // UCONV_OPTION_SUBSTITUTE_TO_UNICODE
    substituteBoth    = substituteFromUCS | substituteToUCS
    substituteNeither = 0
    cvtControlDEL     = 1                 // CVTTYPE_CTRL7F
    cvtCDRA           = 2                 // CVTTYPE_CDRA
    cvtPath           = 4                 // CVTTYPE_PATH
    dspData           = uint32(dwordMask) // DSPMASK_DATA
    dspDisplay        = 0                 // DSPMASK_DISPLAY
    dspCRLF           = 1 << '\r' | 1 << '\n' // DSPMASK_CRLF
    esidPC            = 0x3100            // ESID_sbcs_pc
    esidUTF8          = 0x7807            // ESID_utf_8 in OS/2 UCONV.H.
    esidWindows       = 0x4105            // ESID_sbcs_windows
    endianSystem      = 0
    endianBig         = 0xfeff
    endianLittle      = 0xfffe
    singleUnit        = 1   // One byte and one UniChar per supported SBCS character.
    baseState         = 0   // No pending shift sequence.
    tableDefault      = 0   // Select the conversion table's usual substitution.
    defaultSub        = '?' // Fallback for an unrepresentable code point on the virtual PC.
)

// uconvObject owns one guest's conversion options. Immutable character
// tables may be shared. Changing one handle must never modify its peers.
type uconvObject struct {
    table          *charmap.Charmap
    scheme         uint16
    options        byte
    source, target uint16
    display, flags uint32
    sub            byte
    wide           uint16
}

// newUconv builds a default SBCS or UTF-8 converter with private settings.
func newUconv(codePage int) *uconvObject {
    scheme := uint16(esidPC)

    if codePage == windowsWestern {
        scheme = esidWindows
    } else if codePage == utf8CodePage {
        scheme = esidUTF8
    }

    return &uconvObject{
        table:   singleBytePages[codePage],
        scheme:  scheme,
        options: substituteFromUCS,
        source:  endianLittle,
        target:  endianLittle,
        display: dspData,
        flags:   cvtPath | cvtControlDEL,
        sub:     defaultSub,
        wide:    unicode.ReplacementChar,
    }
}

// attributes returns a freshly packed guest record, including the effective
// table substitutions when the caller previously reset their lengths.
func (c *uconvObject) attributes() []byte {
    data := make([]byte, uconvSize)

    for i := uconvLengths; i < uconvScheme; i++ {
        data[i] = singleUnit
    }

    if c.scheme == esidUTF8 {
        data[uconvMaxBytes] = ucsUTF8Bytes
    }

    le.PutUint16(data[uconvScheme:], c.scheme)

    data[uconvOptions] = c.options

    le.PutUint16(data[uconvSource:], c.source)
    le.PutUint16(data[uconvTarget:], c.target)
    le.PutUint32(data[uconvDisplay:], c.display)
    le.PutUint32(data[uconvType:], c.flags)
    le.PutUint16(data[uconvSubLength:], singleUnit)
    le.PutUint16(data[uconvWideLength:], singleUnit)

    data[uconvSub] = c.sub

    le.PutUint16(data[uconvWide:], c.wide)

    return data
}

// setAttributes validates the complete mutable portion before replacing any
// state. Query-only lengths and ESID still come from the selected table.
func (c *uconvObject) setAttributes(data []byte) int {
    const version = 0 // Version of uconv_attribute_t supported by OS/2.

    validOrder := func(order uint16) bool {
        return order == endianSystem || order == endianLittle || order == endianBig
    }
    next := *c
    next.options = data[uconvOptions]
    next.source = le.Uint16(data[uconvSource:])
    next.target = le.Uint16(data[uconvTarget:])
    next.display = le.Uint32(data[uconvDisplay:])
    next.flags = le.Uint32(data[uconvType:])
    subLength := le.Uint16(data[uconvSubLength:])
    wideLength := le.Uint16(data[uconvWideLength:])

    if le.Uint32(data) != version || data[uconvState] != baseState ||
        next.options & ^byte(substituteBoth) != 0 ||
        !validOrder(next.source) || !validOrder(next.target) ||
        next.flags & ^uint32(cvtControlDEL | cvtCDRA | cvtPath) != 0 ||
        subLength > singleUnit || wideLength > singleUnit {
        return ulsBadAttr
    }

    if next.flags & cvtCDRA != 0 {
        return ulsUnsupported
    }

    next.sub, next.wide = defaultSub, unicode.ReplacementChar

    if subLength != tableDefault {
        next.sub = data[uconvSub]
    }

    if wideLength != tableDefault {
        next.wide = le.Uint16(data[uconvWide:])
    }

    *c = next

    return rcOK
}

// setModifiers applies optional name suffixes before the object is opened.
// An unrecognized modifier cannot silently select a different conversion.
func (c *uconvObject) setModifiers(suffix string) int {
    if suffix == "" {
        return rcOK
    }

    for pair := range strings.SplitSeq(strings.ToLower(suffix), ",") {
        key, value, found := strings.Cut(pair, "=")

        if !found {
            return ulsInvalid
        }

        switch key {
            case "sub":
                choices := map[string]byte{
                    "yes":      substituteBoth,
                    "no":       substituteNeither,
                    "to-ucs":   substituteToUCS,
                    "from-ucs": substituteFromUCS,
                }
                option, ok := choices[value]

                if !ok {
                    return ulsInvalid
                }

                c.options = option

            case "endian":
                orders := map[string]uint16{
                    "system": endianSystem,
                    "big":    endianBig,
                    "little": endianLittle,
                }
                from, to, both := strings.Cut(value, ":")

                if !both {
                    to = from
                }

                source, srcOK := orders[from]
                target, dstOK := orders[to]

                if !srcOK || !dstOK {
                    return ulsInvalid
                }

                c.source, c.target = source, target

            case "map":
                switch value {
                    case "data":
                        c.display = dspData

                    case "display":
                        c.display = dspDisplay

                    case "crlf", "clrf": // The Toolkit manual spells the latter CLRF.
                        c.display = dspCRLF

                    case "cdra":
                        return ulsUnsupported

                    default:
                        return ulsInvalid
                }

            case "path":
                switch value {
                    case "yes":
                        c.flags |= cvtPath

                    case "no":
                        c.flags &^= cvtPath

                    default:
                        return ulsInvalid
                }

            case "subchar", "subuni":
                if !c.setReplacement(key, value) {
                    return ulsInvalid
                }

            default:
                return ulsInvalid
        }
    }

    return rcOK
}

// setReplacement reads the Toolkit's escaped byte or single UniChar value.
func (c *uconvObject) setReplacement(key, value string) bool {
    const (
        hexBase     = 16
        decimalBase = 10
        nibbles     = 2 // Hexadecimal digits per guest byte.
    )

    number, ok := strings.CutPrefix(value, "\\")

    if !ok {
        return false
    }

    digits, hex := strings.CutPrefix(number, "x")
    base := decimalBase

    if hex {
        base = hexBase
    }

    if key == "subchar" {
        sub, err := strconv.ParseUint(digits, base, byteBits)

        if err != nil || hex && len(digits) != nibbles {
            return false
        }

        c.sub = byte(sub)

        return true
    }

    if !hex {
        return false
    }

    if first, last, split := strings.Cut(digits, "\\x"); split {
        if len(first) != nibbles || len(last) != nibbles {
            return false
        }

        digits = first + last
    }

    wide, err := strconv.ParseUint(digits, hexBase, wordBits)

    if err != nil || len(digits) != wordBytes * nibbles {
        return false
    }

    c.wide = uint16(wide)

    return true
}

// uconvOrder decodes the byte order of the Unicode side of a conversion.
func uconvOrder(order uint16) binary.ByteOrder {
    if order == endianBig {
        return binary.BigEndian
    }

    return binary.LittleEndian
}

// displaySymbol tests the PC display controls before ordinary SBCS lookup.
// In ASCIIZ strings a NUL is always a terminator.
func (c *uconvObject) displaySymbol(code byte) (rune, bool) {
    if c.scheme == esidPC && (code > stringTerminator && code < ' ' && c.display & (1 << code) == 0 ||
        code == vio.DeleteCode && c.flags & cvtControlDEL == 0) {
        return vio.DisplaySymbol(code)
    }

    return 0, false
}

// decode translates one byte, identifying holes in the Windows table.
func (c *uconvObject) decode(code byte) (rune, bool) {
    if symbol, ok := c.displaySymbol(code); ok {
        return symbol, true
    }

    ch := c.table.DecodeByte(code)

    return ch, ch != unicode.ReplacementChar
}

// encode looks for a regular code point first, then a display glyph enabled
// by the object's mask. A remapped control is no longer an identical match.
func (c *uconvObject) encode(ch rune) (byte, bool) {
    if code, ok := c.table.EncodeRune(ch); ok {
        _, remapped := c.displaySymbol(code)

        return code, !remapped
    }

    if code, ok := vio.SymbolCode(ch); ok {
        _, enabled := c.displaySymbol(code)

        return code, enabled
    }

    return 0, false
}
