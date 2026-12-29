package pm

// entryCharacter forwards a WM_CHAR left unprocessed by WC_ENTRYFIELD.
// PM Reference III, "WM_CHAR (in Entry Fields)", gives a valid character
// precedence over the virtual key unless Shift is down. The host editor
// already owns text insertion, selection and movement within the line.
func (m *Machine) entryCharacter(handle, flags, code int) int {
    if flags & kcVirtualKey == 0 || flags & kcKeyUp != 0 ||
        flags & kcChar != 0 && flags & kcShift == 0 {
        return unhandledMessage
    }

    switch code >> wordBits & wordMask {
        case vkLeft, vkRight, vkHome, vkEnd, vkBackspace, vkDelete:
            return unhandledMessage

        case vkInsert:
            if flags & (kcShift | kcCtrl) != 0 {
                return unhandledMessage
            }
    }

    return m.forwardCharacter(handle, flags, code)
}

// entryFocus recognizes an entry child and an editable combo box that
// itself received PM focus during Tab traversal. A list child has separate
// keyboard handling, even if it shares the combo's text and selection.
func (p *Presentation) entryFocus() bool {
    if p.systemClasses[p.focus] == wcEntryField {
        return true
    }

    c := p.controls[p.focus]

    return c != nil && c.Class == wcComboBox && c.Style & (cbsSimple | cbsDropdown) != 0
}

// focusedEntry resolves a live, single-line editor that still has PM
// keyboard focus. A suspended, disabled or removed control cannot accept
// a delayed draft or deliver its key to a different window.
func (m *Machine) focusedEntry(handle int) *standardControl {
    c := m.controls[handle]

    if m.Stopped() || m.windows.inputDisabled || c == nil || m.controlTarget(m.focus) != handle ||
        !m.entryFocus() || c.Style & wsVisible == 0 ||
        m.destroying[handle] || m.windowDisabled(handle) || !m.visibleField(c) {
        return nil
    }

    if c.Class != wcEntryField &&
        (c.Class != wcComboBox || c.Style & (cbsDropdown | cbsSimple) == 0) {
        return nil
    }

    return c
}

// EntryKey sends an editor's vertical navigation or activation key through
// ordinary PM dispatch after committing any changed text. It reports whether
// the guest ran and returns the first validation or execution error. EN_CHANGE
// may replace the editor or move focus before WM_CHAR can be delivered.
func (m *Machine) EntryKey(handle int, value string, vk, modifiers int) (bool, error) {
    if vk != vkUp && vk != vkDown && vk != vkPageUp && vk != vkPageDown &&
        vk != vkNewline && vk != vkEnter && vk != vkEsc {
        return false, nil
    }

    c := m.focusedEntry(handle)

    if c == nil {
        return false, nil
    }

    if err := m.SetField(handle, value, litNone); err != nil {
        return false, err
    }

    if m.focusedEntry(handle) != c {
        return true, nil
    }

    return true, m.Key(noCharacter, vk, modifiers)
}
