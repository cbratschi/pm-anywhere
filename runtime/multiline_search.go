package pm

import "strings"

// MLE_SEARCHDATA is a packed OS/2 structure with two 32-bit guest pointers,
// USHORT string lengths, two signed IPT offsets and a trailing USHORT count.
const (
    mleFindAt      = dwordBytes // cb precedes pchFind.
    mleReplaceAt   = mleFindAt + dwordBytes
    mleLengthsAt   = mleReplaceAt + dwordBytes
    mleStartAt     = mleLengthsAt + 2 * wordBytes
    mleStopAt      = mleStartAt + dwordBytes
    mleFoundAt     = mleStopAt + dwordBytes
    mleSearchBytes = mleFoundAt + wordBytes
)

// The MLFSEARCH_* flags occupy the first parameter of MLM_SEARCH.
const (
    mlfSearchCaseSensitive = 0x01
    mlfSearchSelectMatch   = 0x02
    mlfSearchChangeAll     = 0x04
)

// searchMultiline searches a bounded byte range, preserving the byte
// positions of accented characters during case folding. Replacement edits
// form one undo step and never exceed the control's current text limit.
func (m *Machine) searchMultiline(h int, e *multiline, flags, data int) int {
    if data == nullPointer || m.word(data) < mleSearchBytes {
        return pmFalse
    }

    find := m.word(data + mleFindAt)
    replace := m.word(data + mleReplaceAt)
    lengths := m.word(data + mleLengthsAt)
    findLength, replaceLength := lengths & wordMask, lengths >> wordBits & wordMask
    start, stop := int(int32(m.word(data + mleStartAt))), int(int32(m.word(data + mleStopAt)))

    if start < 0 {
        start = e.end
    }

    if stop < 0 || stop > len(e.text) {
        stop = len(e.text)
    }

    if find == nullPointer || findLength == 0 || stop - start < findLength {
        return pmFalse
    }

    needle := m.read(find, findLength)
    region := []byte(e.text[start:stop])

    if flags & mlfSearchCaseSensitive == 0 {
        upperCP850(needle)
        upperCP850(region)
    }

    haystack, pattern := string(region), string(needle)
    index := strings.Index(haystack, pattern)

    if index < 0 {
        return pmFalse
    }

    first := start + index
    selected := findLength
    all := flags & mlfSearchChangeAll != 0

    if replaceLength > 0 || all && replace != nullPointer {
        if e.readonly || replace == nullPointer {
            return pmFalse
        }

        count := 1 // A single replacement unless MLFSEARCH_CHANGEALL is set.

        if all {
            count = strings.Count(haystack, pattern)
        }

        if growth := replaceLength - findLength; growth > 0 && count > (e.limit - len(e.text)) / growth {
            return pmFalse
        }

        replacement := m.read(replace, replaceLength)
        last := first

        var result strings.Builder

        for range count {
            offset := strings.Index(haystack[last - start:], pattern)

            result.WriteString(e.text[last : last + offset])
            result.Write(replacement)

            last += offset + findLength
        }

        m.replaceMultiline(h, e, first, last, result.String())

        selected = replaceLength
    }

    if flags & mlfSearchSelectMatch != 0 {
        e.start, e.end = first, first + selected
        e.reveal = true
    }

    var found [wordBytes]byte

    le.PutUint16(found[:], uint16(findLength))
    m.words(data + mleStartAt, first)
    m.write(data + mleFoundAt, found[:])

    return pmTrue
}
