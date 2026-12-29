package pm

import (
    "errors"
    "strings"
)

// ErrEntryOverflow means a WC_ENTRYFIELD rejected the proposed edit. The
// owner may have changed the field in response. Render the current guest
// text and selection instead of displaying a host error or truncating input.
var ErrEntryOverflow = errors.New("OS/2 entry field text limit exceeded")

// entryEdit holds a complete value in the PM queue encoding and the two byte
// positions used by EM_QUERYSEL. One representable character is one byte.
type entryEdit struct {
    value     string
    selection int
}

// validateEntryEdit checks the queue encoding and selection before a callback
// can observe an invalid draft. Keep the existing range for plain SetField.
func (m *Machine) validateEntryEdit(value string, draft *EditorDraft, selection int) (entryEdit, error) {
    raw, err := singleBytePages[m.queueEncoding()].NewEncoder().String(value)

    if err != nil || strings.ContainsAny(value, "\x00\r\n") {
        return entryEdit{}, errors.New("invalid OS/2 entry field text")
    }

    if draft != nil {
        first, last := min(draft.Anchor, draft.Cursor), max(draft.Anchor, draft.Cursor)

        if first < entryStart || last > min(len(raw), wordMask) {
            return entryEdit{}, errors.New("invalid OS/2 entry selection")
        }

        selection = first | last << wordBits
    }

    return entryEdit{value: value, selection: selection}, nil
}

// TryEntryEdit submits a pending single-line editor draft and a proposed
// change while it still has focus. Commit the old draft first so a rejected
// insert cannot discard earlier keystrokes. An EN_CHANGE callback can move
// focus, replace text, change the selection or retire the field. Return
// ErrEntryOverflow on refusal or a validation or execution error on failure.
func (m *Machine) TryEntryEdit(handle int, before, proposed EditorDraft) error {
    c := m.focusedEntry(handle)

    if c == nil || c.readOnly() || m.Busy() {
        return nil
    }

    previous, err := m.validateEntryEdit(before.Text, &before, c.rangeMP)

    if err != nil {
        return err
    }

    next, err := m.validateEntryEdit(proposed.Text, &proposed, previous.selection)

    if err != nil {
        return err
    }

    if c.Class != wcEntryField || !m.hasEntryOwner(c) {
        //an editable combo reports CBN_EFCHANGE instead of EN_OVERFLOW
        if err := m.SetEditor(handle, before.Text, before.Anchor, before.Cursor); err != nil {
            return err
        }

        if !m.sameEntryDraft(c, previous) {
            return nil
        }

        if c.entryExceeds(previous.value, next.value, entryUserEdit) {
            return ErrEntryOverflow
        }

        return m.SetEditor(handle, proposed.Text, proposed.Anchor, proposed.Cursor)
    }

    return m.runEntryEdit(c, &previous, next, false)
}

// hasEntryOwner reports whether WM_CONTROL can invoke a guest procedure.
func (m *Machine) hasEntryOwner(c *standardControl) bool {
    return c.owner != nullHandle && m.messageFrame(c.owner).procs[c.owner] != nullPointer
}

// sameEntryDraft excludes stale input if the preceding notification
// changed the field or another window became active.
func (m *Machine) sameEntryDraft(c *standardControl, previous entryEdit) bool {
    return !m.Busy() && m.focusedEntry(c.Handle) == c && !c.readOnly() &&
        m.titles[c.Handle] == previous.value && c.rangeMP == previous.selection
}

// runEntryEdit lets a guest owner answer synchronously, even inside a
// nested WinProcessDlg. A modal callback can yield. Complete the edit
// inside the same guest turn, then deliver posted notifications on return.
func (m *Machine) runEntryEdit(c *standardControl, before *entryEdit, next entryEdit, focus bool) error {
    if m.stopped || m.Busy() {
        return nil
    }

    var refused, completed bool

    err := m.runWindowQuery(func() {
        if before != nil {
            refused = !m.changeEntry(c, before.value, before.selection, entryUserEdit)

            if refused || !m.sameEntryDraft(c, *before) {
                completed = true

                return
            }
        }

        oldFocus := m.focus
        refused = !m.changeEntry(c, next.value, next.selection, entryUserEdit)

        if focus && !refused && m.focus == oldFocus && m.controls[c.Handle] == c {
            m.inputFocus = c.Handle
        }

        completed = true
    })

    if err != nil || !completed || m.stopped || m.Busy() {
        return err
    }

    if err := m.Run(); err != nil {
        return err
    }

    if refused {
        return ErrEntryOverflow
    }

    return nil
}
