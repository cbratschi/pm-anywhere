package pm

import (
    "bytes"
    "unicode/utf8"
)

// entryWrite distinguishes replacement by WM_SETWINDOWPARAMS, replacement
// of a clipboard selection, and an editor's complete proposed value.
type entryWrite int

// entryWindowText and entryPaste enforce the requested capacity. An
// editor can also shorten text that already exceeded a lowered limit.
const (
    entryWindowText entryWrite = iota
    entryPaste
    entryUserEdit
)

// WNDPARAMS starts with fsStatus, cchText and a 32-bit pszText. The last
// two pairs describe presentation and control data. PMWIN.H, WPM_TEXT.
const (
    wpmText        = 0x0001
    wndTextLength  = dwordBytes
    wndTextAddress = 2 * dwordBytes
    wndTextSize    = wndTextAddress + dwordBytes
    wndParamsSize  = wndCtlData + dwordBytes
    entryReadLimit = maxGuestText + 1 // Detect excess instead of silently clipping at the transport limit.
)

// notifyEntry delivers WM_CONTROL to the current owner and returns its
// reply. The entry's HWND occupies mp2 for both EN_OVERFLOW and EN_CHANGE.
func (m *Machine) notifyEntry(c *standardControl, code int) int {
    if c.owner == nullHandle || m.destroying[c.Handle] {
        return pmFalse
    }

    return m.sendWindowMessage(params{c.owner, wmControl, c.ID & wordMask | code << wordBits, c.Handle})
}

// entryExceeds compares guest bytes before the terminating NUL. All
// supported queue encodings use exactly one byte per character. Allow
// deletions from an existing value after the owner lowers the limit.
func (c *standardControl) entryExceeds(previous, value string, source entryWrite) bool {
    count := utf8.RuneCountInString(value)

    return value != previous && count > c.entryLimit() &&
        (source != entryUserEdit || count >= utf8.RuneCountInString(previous))
}

// changeEntry installs one complete single-byte value. PM Reference III,
// WM_CONTROL in entry fields, permits retry only on a true EN_OVERFLOW
// reply. A callback can also change the field or destroy it. Never apply
// the interrupted edit over a different value or selection.
func (m *Machine) changeEntry(c *standardControl, value string, selection int, source entryWrite) bool {
    h := c.Handle
    previous := m.titles[h]
    count := utf8.RuneCountInString(value)

    if c.entryExceeds(previous, value, source) {
        oldRange := c.rangeMP
        oldFocus := m.focus

        if m.notifyEntry(c, enOverflow) == pmFalse || m.controls[h] != c || m.destroying[h] ||
            m.titles[h] != previous || c.rangeMP != oldRange || count > c.entryLimit() {
            return false
        }

        if source != entryWindowText && c.readOnly() {
            return false
        }

        if source == entryUserEdit && (m.focus != oldFocus || m.windowDisabled(h) || !m.visibleField(c)) {
            return false
        }
    }

    c.rangeMP = selection

    //the guest can paste the selected text and still move the caret
    if source == entryPaste {
        c.selectSerial++
    }

    if source == entryWindowText {
        c.firstChar = entryStart
    }

    if previous == value {
        return true
    }

    m.titles[h] = value
    c.firstChar = min(c.firstChar, max(entryStart, count - 1))

    parent := m.parents[h]

    //an owner can implement custom stepping by replacing a focused spin entry
    if m.spins[parent] != nil && (m.focus == parent || m.focus == h) &&
        m.children[pair{parent, spinEntryID}] == h {
        m.notifySpin(parent, spbnChange)
    }

    m.notifyEntry(c, enChange)

    return true
}

// setEntryText sends the same WPM_TEXT request to a subclass as a
// WinSendMsg caller. Keep temporary WNDPARAMS on the guest stack through
// nested callbacks. Creation text is supplied separately by WM_CREATE.
func (m *Machine) setEntryText(c *standardControl, text int) int {
    raw := m.stringBytes(text, entryReadLimit)

    if m.procs[c.Handle] == nullPointer {
        return guestBool(m.changeEntry(c, dialogCaption(raw, m.queueEncoding()), c.rangeMP, entryWindowText))
    }

    return m.sendWindowText(c.Handle, text, len(raw))
}

// sendWindowText dispatches WM_SETWINDOWPARAMS to the window procedure.
// Keep the caller's string and the guest stack record live through nested sends.
func (m *Machine) sendWindowText(hwnd, text, length int) int {
    saved := m.reg(sp)
    data := saved - wndParamsSize

    if !m.guestBuffer(data, wndParamsSize, writeAccess) {
        return pmFalse
    }

    m.set(sp, data)

    defer m.set(sp, saved)

    m.words(data, wpmText, length, text, unusedParam, nullPointer, unusedParam, nullPointer)

    return m.sendWindowMessage(params{hwnd, wmSetWindowParams, data, unusedParam})
}

// setEntryParams processes WPM_TEXT for a WC_ENTRYFIELD. The length
// bounds the guest read even when the caller omits the terminating NUL.
func (m *Machine) setEntryParams(c *standardControl, data int) int {
    if !m.guestBuffer(data, wndTextSize, readAccess) || m.word(data) & wpmText == 0 {
        return pmFalse
    }

    length := min(m.word(data + wndTextLength), entryReadLimit)
    text := m.word(data + wndTextAddress)

    if length != 0 && !m.guestBuffer(text, length, readAccess) {
        return pmFalse
    }

    raw := m.stringBytes(text, length)
    value := dialogCaption(raw, m.queueEncoding())

    return guestBool(m.changeEntry(c, value, c.rangeMP, entryWindowText))
}

// entryClipboard reads one CF_TEXT line and releases the clipboard before
// sending notifications. PM Reference III, EM_PASTE, stops at the first CR.
func (m *Machine) entryClipboard() (string, bool) {
    if m.winOpenClipbrd(params{}) == pmFalse {
        return "", false
    }

    defer m.winCloseClipbrd(params{})

    data := m.winQueryClipbrdData(params{pmAnchor, cfText})

    if data == nullPointer || m.clipboard.formats[cfText].flags & cfiPointer == 0 {
        return "", false
    }

    line, _, _ := bytes.Cut(m.stringBytes(data, entryReadLimit), []byte{'\r'})

    return dialogCaption(line, m.queueEncoding()), len(line) != 0
}

// pasteEntry replaces the current selection or leaves it entirely intact
// on failure. A delayed clipboard renderer may remove the original field.
func (m *Machine) pasteEntry(c *standardControl) int {
    if c.readOnly() {
        return pmFalse
    }

    value, ok := m.entryClipboard()

    if !ok || m.controls[c.Handle] != c || c.readOnly() || m.destroying[c.Handle] {
        return pmFalse
    }

    text := []rune(m.titles[c.Handle])
    first := min(c.rangeMP & wordMask, len(text))
    last := min(c.rangeMP >> wordBits & wordMask, len(text))

    if last < first {
        return pmFalse
    }

    next := string(text[:first]) + value + string(text[last:])
    cursor := first + utf8.RuneCountInString(value)

    return guestBool(m.changeEntry(c, next, cursor | cursor << wordBits, entryPaste))
}
