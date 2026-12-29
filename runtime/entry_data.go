package pm

// defaultEntryLimit is the initial WC_ENTRYFIELD text capacity in CP850
// bytes (PM Programming Guide, Changing the Default Size of an Entry Field).
// ENTRYFDATA starts with four USHORTs. Later toolkits append a reserved
// pointer for pen controls. The common prefix has no host-sized pointers.
const (
    defaultEntryLimit    = 32
    entryDataBytes       = 4 * wordBytes
    entryLimitOffset     = wordBytes
    entrySelectionOffset = 2 * wordBytes
)

// entryLimit reports the editable capacity before the terminating NUL.
// Keep an explicit EM_SETTEXTLIMIT within the scalar text transport budget.
// A combo box receives its own control data and retains its existing bound.
func (c *standardControl) entryLimit() int {
    if c.limit > 0 {
        return min(c.limit, maxGuestText)
    }

    if c.Class == wcEntryField {
        return defaultEntryLimit
    }

    return maxGuestText
}

// initEntry reads the common ENTRYFDATA prefix from a window creation
// record or a dialog template. A short record leaves the defaults intact.
func (c *standardControl) initEntry(data []byte) {
    if len(data) < entryDataBytes || int(le.Uint16(data)) < entryDataBytes {
        return
    }

    c.limit = int(le.Uint16(data[entryLimitOffset:]))
    c.rangeMP = int(le.Uint32(data[entrySelectionOffset:]))
}
