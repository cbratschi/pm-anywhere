package pm

import "math"

// entryOutset is the ES_MARGIN allowance on each side, in PM pels.
// PM Programming Guide topic 1486 specifies half a character horizontally
// and a quarter vertically. Both correspond to two dialog units on the
// virtual desktop's 8 by 16 system cell, independent of the drawing font.
const entryOutset = 2 * pixelsPerDialogUnit

// entryPadding returns the distance from the window edge to the text.
// Only the two recessed lines of the margin are excluded from painting.
func entryPadding(style int) int {
    if style & entryMargin != 0 {
        return entryOutset
    }

    const plain = 0 // No margin for an unframed entry.

    return plain
}

// entryWindowBounds converts the requested editing area to the outer window
// rectangle. PM Reference III topic 4068 places the border outside the
// editable area. Keep zero-size placeholders dormant until positioned.
func entryWindowBounds(style, flags, x, y, width, height int) (int, int, int, int) {
    const (
        lower = math.MinInt32 + entryOutset   // Preserve signed SWP coordinates.
        upper = math.MaxInt32 - 2 * entryOutset // Leave space for both margins.
    )

    if style & entryMargin == 0 || flags & swpNoAdjust != 0 ||
        flags & swpMove != 0 && (int32(x) < lower || int32(y) < lower) ||
        flags & swpSize != 0 && (width <= 0 || height <= 0 || width > upper || height > upper) {
        return x, y, width, height
    }

    if flags & swpMove != 0 {
        x -= entryOutset
        y -= entryOutset
    }

    if flags & swpSize != 0 {
        width += 2 * entryOutset
        height += 2 * entryOutset
    }

    return x, y, width, height
}

// entryWindowProc lets a subclass delegate to the saved WC_ENTRYFIELD
// procedure. Calling WinDefWindowProc instead bypasses class adjustment.
var entryWindowProc = &flatExport{
    key:  "PMWIN.WC_ENTRYFIELD",
    name: "EntryFieldWndProc",
    call: (*Machine).entryWindowMessage,
}

// entryWindowMessage handles messages delegated to the stock entry field.
func (m *Machine) entryWindowMessage(p params) int {
    if p[1] == wmAdjustWindowPos {
        return m.adjustEntryPosition(p[0], p[2])
    }

    return m.defaultMessage(p, false)
}

// adjustEntryPosition updates only SWP.cy, cx, y and x for an entry
// proposal. The window remains unchanged until PM accepts the proposal.
func (m *Machine) adjustEntryPosition(h, address int) int {
    const cy = dwordBytes // SWP.fl precedes the four position fields.

    c := m.messageFrame(h).controls[h]

    if c == nil || c.Class != wcEntryField || !m.guestBuffer(address, swpBytes, dataPermissions) {
        return pmFalse
    }

    p := swpRequest(m.read(address, swpBytes))
    x, y, width, height := entryWindowBounds(c.Style, p[6], p[2], p[3], p[4], p[5])

    if x == p[2] && y == p[3] && width == p[4] && height == p[5] {
        return pmFalse
    }

    m.words(address + cy, height, width, y, x)

    return pmTrue
}
