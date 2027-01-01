package pm

import (
    "unicode"
    "unicode/utf8"

    "golang.org/x/text/encoding/charmap"
    "pmanywhere/internal/os2text"
)

// PM country functions accept these IBM code page IDs independently of
// the keyboard pages installed by WinQueryCpList. CP037 is a decimal ID.
const (
    pcLatinTwo          = 852  // Central European Latin-2.
    pcTurkish           = 857  // Turkish Latin-5.
    pcPortuguese        = 860  // Portuguese.
    pcIcelandic         = 861  // Icelandic.
    pcCanadianFrench    = 863  // Canadian French.
    pcNordic            = 865  // Nordic.
    desktopPublishing   = 1004 // OS/2 Windows Extended.
    ebcdicUS            = 37   // EBCDIC U.S. English.
    ebcdicInternational = 500  // EBCDIC International.
)

// pmBytePage holds the forward and reverse mappings for one single-byte
// character set. Keep encoded uppercase values to avoid repeated Unicode
// lookups while mapping an entire file or buffer.
type pmBytePage struct {
    decode [byteMask + 1]rune
    encode map[rune]byte
    upper  [byteMask + 1]byte
}

// newPMBytePage applies the specified IBM byte assignments before building
// either reverse lookup. Unassigned bytes have no reverse mapping.
func newPMBytePage(base *charmap.Charmap, changes map[byte]rune, casing unicode.SpecialCase) *pmBytePage {
    table := &pmBytePage{encode: make(map[rune]byte, byteMask + 1)}

    for i := range table.decode {
        b := byte(i)
        r, ok := changes[b]

        if !ok {
            r = base.DecodeByte(b)
        }

        table.decode[i] = r

        if r != utf8.RuneError {
            table.encode[r] = b
        }
    }

    for i, r := range table.decode {
        upper, ok := table.encode[casing.ToUpper(r)]

        if !ok {
            upper = byte(i)
        }

        table.upper[i] = upper
    }

    return table
}

// pmTextPages uses the IBM PC assignments. The byte catalogs for CP857
// and CP861 list differences from CP850 and CP437 respectively. CP1004
// retains its C0 accents. The Warp Euro update assigns 0xd5 on CP850
// and CP857, and 0x80 on CP1004 and CP1252.
// https://www.borgendale.com/euro.htm
// https://public.dhe.ibm.com/software/globalization/gcoc/attachments/CP01004.txt
var pmTextPages = map[int]*pmBytePage{
    pcCodePage:       newPMBytePage(charmap.CodePage437, nil, nil),
    guestCodePage:    newPMBytePage(os2text.Page850, nil, nil),
    windowsWestern:   newPMBytePage(charmap.Windows1252, nil, nil),
    pcLatinTwo:       newPMBytePage(charmap.CodePage852, nil, nil),
    pcPortuguese:     newPMBytePage(charmap.CodePage860, nil, nil),
    pcCanadianFrench: newPMBytePage(charmap.CodePage863, nil, nil),
    pcNordic:         newPMBytePage(charmap.CodePage865, nil, nil),

    pcTurkish: newPMBytePage(os2text.Page850, map[byte]rune{
        0x8d: 'ı',
        0x98: 'İ',
        0x9e: 'Ş',
        0x9f: 'ş',
        0xa6: 'Ğ',
        0xa7: 'ğ',
        0xd0: 'º',
        0xd1: 'ª',
        0xe7: utf8.RuneError,
        0xe8: '×',
        0xec: 'ì',
        0xed: 'ÿ',
        0xf2: utf8.RuneError,
    }, unicode.TurkishCase),

    pcIcelandic: newPMBytePage(charmap.CodePage437, map[byte]rune{
        0x8b: 'Ð',
        0x8c: 'ð',
        0x8d: 'Þ',
        0x95: 'þ',
        0x97: 'Ý',
        0x98: 'ý',
        0x9b: 'ø',
        0x9d: 'Ø',
        0xa4: 'Á',
        0xa5: 'Í',
        0xa6: 'Ó',
        0xa7: 'Ú',
    }, nil),

    desktopPublishing: newPMBytePage(charmap.Windows1252, map[byte]rune{
        0x04: 'ˉ',
        0x05: '˘',
        0x06: '˙',
        0x08: '˚',
        0x0a: '˝',
        0x0b: '˛',
        0x0c: 'ˇ',
        0x83: utf8.RuneError,
        0x8e: utf8.RuneError,
        0x9e: utf8.RuneError,
    }, nil),
}

// pmOutputPages contains the EBCDIC destinations supported by the two
// WinCpTranslate functions. CP500 moves punctuation relative to CP037.
var pmOutputPages = map[int]*pmBytePage{
    ebcdicUS: newPMBytePage(charmap.CodePage037, nil, nil),
    ebcdicInternational: newPMBytePage(charmap.CodePage037, map[byte]rune{
        0x4a: '[',
        0x4f: '!',
        0x5a: ']',
        0x5f: '^',
        0xb0: '¢',
        0xba: '¬',
        0xbb: '|',
    }, nil),
}
