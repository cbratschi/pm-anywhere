package pm

import "strings"

// PMWIN.H defines the LM_SEARCHSTRING comparison flags and error result.
// The PM Reference, Volume II, 14-15 requires a case-sensitive comparison.
const (
    lssSubstring     = 0x0001 // LSS_SUBSTRING
    lssPrefix        = 0x0002 // LSS_PREFIX
    lssCaseSensitive = 0x0004 // LSS_CASESENSITIVE
    litError         = -3     // LIT_ERROR
)

// searchList looks for the first matching item after the signed row in the
// high SHORT of mp1. The low USHORT selects the comparison. Search wraps
// once, without changing selection, cursor, entry text or scroll position.
func (m *Machine) searchList(c *standardControl, mp1, address int) int {
    previous := int(int16(mp1 >> wordBits))
    command := mp1 & wordMask

    if previous < litFirst || previous >= len(c.items) {
        return litError
    }

    var matches func(string, string) bool

    switch command {
        case lssCaseSensitive:
            matches = func(item, text string) bool { return item == text }

        case lssCaseSensitive | lssPrefix:
            matches = strings.HasPrefix

        case lssCaseSensitive | lssSubstring:
            matches = strings.Contains

        default:
            return litError
    }

    text, ok := m.pmStringAt(address, m.queueEncoding())

    if !ok {
        return litError
    }

    for step := range len(c.items) {
        row := (previous + 1 + step) % len(c.items)

        if matches(c.items[row], text) {
            return row
        }
    }

    return litNone
}
