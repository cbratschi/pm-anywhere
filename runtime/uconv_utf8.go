package pm

import "unicode/utf8"

// OS/2 UCONV uses one 16-bit UCS-2 UniChar per character. IBM-1208
// therefore emits at most three bytes, with no UTF-16 surrogate pairs.
const (
    utf8CodePage     = 1208
    ucsUTF8Bytes     = 3
    utf8Continuation = 0x80 // First 10xxxxxx byte.
    utf8Lead         = 0xc0 // First 11xxxxxx byte, including invalid overlong leads.
    utf8Two          = 0xc2 // Lowest valid two-byte lead.
    utf8Three        = 0xe0
    utf8Four         = 0xf0 // Outside the OS/2 UCS-2 repertoire.
    noLead           = 0    // No character can start with this byte.
)

// conversionResult counts consumed input units separately from the output
// bytes. A failed character contributes to neither cursor nor replacements.
type conversionResult struct {
    data     []byte
    consumed int // UniChars for FromUcs, bytes for ToUcs.
    replaced int
    status   int
}

// leadLength returns a UniQueryUconvObject first-byte length.
func (c *uconvObject) leadLength(b byte) byte {
    const twoByteLength = 2 // UTF-8 encodings of U+0080 through U+07FF.

    switch {
        case c.scheme != esidUTF8 || b < utf8.RuneSelf:
            return singleUnit

        case b < utf8Two || b >= utf8Four:
            return noLead

        case b < utf8Three:
            return twoByteLength

        default:
            return ucsUTF8Bytes
    }
}

// convertUTF8 converts only complete characters that fit. Read one page
// at a time so exhausting the target or finding a NUL never probes the
// next guest page. Carry a partial character across a page boundary.
func (m *Machine) convertUTF8(c *uconvObject, source, left, room int, fromUCS, terminated bool) conversionResult {
    inputWidth, outputWidth := singleUnit, wordBytes
    order := uconvOrder(c.target)
    maxInput := utf8.UTFMax // Also read a full unsupported scalar for substitution.

    if fromUCS {
        inputWidth, outputWidth = wordBytes, singleUnit
        order = uconvOrder(c.source)
        maxInput = wordBytes
    }

    var result conversionResult
    var data []byte

    remaining := min(left, maxWideUnits) * inputWidth
    capacity := min(room, maxWideUnits) * outputWidth

    for remaining > 0 || len(data) != 0 {
        if len(result.data) == capacity {
            result.status = ulsBufferFull

            return result
        }

        incomplete := len(data) < inputWidth || !fromUCS && !utf8.FullRune(data)

        if incomplete && remaining > 0 {
            //avoid pulling a whole guest page for a short output buffer
            units := (capacity - len(result.data)) / outputWidth
            size := min(remaining, page - source % page, units * maxInput - len(data))

            if !m.guestBuffer(source, size, readAccess) {
                return conversionResult{status: ulsInvalid}
            }

            chunk := m.read(source, size)

            if len(data) == 0 {
                data = chunk
            } else {
                data = append(data, chunk...)
            }

            source += size
            remaining -= size

            continue
        }

        if incomplete {
            result.status = ulsInvalid

            return result
        }

        var ch rune
        var width int
        var replacement bool

        if fromUCS {
            ch = rune(order.Uint16(data))
            width = wordBytes

            if !utf8.ValidRune(ch) {
                if c.options & substituteFromUCS == 0 {
                    result.status = ulsIllegalSequence

                    return result
                }

                result.data = append(result.data, c.sub)
                replacement = true
            } else {
                if utf8.RuneLen(ch) > capacity - len(result.data) {
                    result.status = ulsBufferFull

                    return result
                }

                result.data = utf8.AppendRune(result.data, ch)
            }
        } else {
            ch, width = utf8.DecodeRune(data)

            if ch == utf8.RuneError && width == singleUnit || width > ucsUTF8Bytes {
                if c.options & substituteToUCS == 0 {
                    result.status = ulsIllegalSequence

                    return result
                }

                ch = rune(c.wide)
                replacement = true
            }

            start := len(result.data)
            result.data = append(result.data, make([]byte, wordBytes)...)

            order.PutUint16(result.data[start:], uint16(ch))
        }

        if replacement {
            result.replaced++
        }

        data = data[width:]
        result.consumed += width / inputWidth

        if terminated && !replacement && ch == stringTerminator {
            return result
        }
    }

    if terminated || result.consumed < left {
        result.status = ulsBufferFull
    }

    return result
}
