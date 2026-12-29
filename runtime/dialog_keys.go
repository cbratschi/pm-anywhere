package pm

// forwardCharacter delivers one unhandled WM_CHAR to the current owner.
// Detect cycles caused by WinSetOwner without suppressing a different
// keystroke that the owner sends during a synchronous callback.
func (m *Machine) forwardCharacter(handle, flags, code int) int {
    owner := m.controlOwner(handle)
    key := event{handle, wmChar, flags, code}

    if owner == nullHandle || owner == handle || owner == hwndDesktop ||
        m.forwardedKeys[key] || !m.messageFrame(owner).liveWindow(owner) {
        return unhandledMessage
    }

    if m.forwardedKeys == nil {
        m.forwardedKeys = make(map[event]bool)
    }

    m.forwardedKeys[key] = true

    defer delete(m.forwardedKeys, key)

    return m.sendWindowMessage(params{owner, wmChar, flags, code})
}

// dialogActivation recognizes virtual Enter, newline and Escape keystrokes.
func dialogActivation(flags, code int) bool {
    if flags & (kcVirtualKey | kcKeyUp) != kcVirtualKey {
        return false
    }

    switch code >> wordBits & wordMask {
        case vkNewline, vkEnter, vkEsc:
            return true
    }

    return false
}

// activationButton finds the focused push button or the first enabled
// BS_DEFAULT on the active page. A child frame cannot activate its siblings.
func (p *Presentation) activationButton(target int) int {
    chosen := nullHandle
    consider := func(item dialogItem) {
        if !item.pushButton() || !p.dialogEnabled(item) || !p.isDescendant(item.Handle, target) {
            return
        }

        if item.Handle == p.focus || chosen == nullHandle && item.Style & bsDefault != 0 {
            chosen = item.Handle
        }
    }

    for _, item := range p.clientItems() {
        consider(item)

        if book := p.books[item.Handle]; book != nil && item.Style & wsVisible != 0 {
            _, page := p.bookLayout(item, book)

            for _, child := range page {
                consider(child)
            }
        }
    }

    return chosen
}

// defaultActivation processes a dialog or frame WM_CHAR according to PM
// Reference III, WM_CHAR (Default Dialogs) and WM_CHAR (in Frame Controls).
func (m *Machine) defaultActivation(target, flags, code int, dialog bool) int {
    if code >> wordBits & wordMask == vkEsc {
        m.post(event{target, command, didCancel, cmdSrcPushButton})

        return pmTrue
    }

    if chosen := m.activationButton(target); chosen != nullHandle {
        if dialog {
            m.sendWindowMessage(params{chosen, bmClick, pmFalse, unusedParam})
        } else {
            m.post(event{target, command, m.windowID(chosen), cmdSrcPushButton})
        }

        return pmTrue
    }

    if dialog {
        return m.forwardCharacter(target, flags, code)
    }

    return unhandledMessage
}
