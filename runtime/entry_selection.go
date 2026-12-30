package pm

import "unicode/utf8"

// entrySelection maps the ordered PM byte selection into an editor containing
// the current text. ENTRYFDATA can precede installation of its initial title.
// Keep those packed offsets until the application can query them.
func (c *standardControl) entrySelection(text string) (int, int) {
    size := utf8.RuneCountInString(text)
    first := min(c.rangeMP & wordMask, size)
    last := min(c.rangeMP >> wordBits & wordMask, size)

    return first, max(first, last)
}

// setEntrySelection handles EM_SETSEL. PM3 defines a range from zero to
// at least the edit limit as select-all, even after lowering the limit.
// Repeated requests can reset a host caret without any change to the text.
func (c *standardControl) setEntrySelection(text string, packed int) {
    first := packed & wordMask
    last := packed >> wordBits & wordMask
    size := min(utf8.RuneCountInString(text), wordMask)

    if first == entryStart && last >= c.entryLimit() {
        last = size
    }

    first = min(first, size)
    last = min(max(first, last), size)
    c.rangeMP = first | last << wordBits

    c.selectSerial++
}
