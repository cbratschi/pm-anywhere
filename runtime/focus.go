package pm

// fcDefault and the two focus suppression flags map to the FC_* bits
// in the high USHORT of the second WM_FOCUSCHANGE parameter in PMWIN.H.
const (
    fcDefault     = 0      // Ordinary transfers have no suppression flags.
    fcNoSetFocus  = 0x0001 // FC_NOSETFOCUS
    fcNoLoseFocus = 0x0002 // FC_NOLOSEFOCUS
)

// deliverInputFocus applies the next host focus request within a protected
// guest turn. The two focus messages are sent before the owner reads its
// queued notification. An unhandled request cannot leak into a later turn.
func (m *Machine) deliverInputFocus() {
    target := m.inputFocus
    m.inputFocus = nullHandle

    if target != nullHandle && m.liveWindow(target) && !m.windowDisabled(target) {
        m.transferFocus(target, fcDefault)
    }
}

// transferFocus delivers WM_FOCUSCHANGE first to the losing window, then
// to the gaining window. WinQueryFocus reports the corresponding window
// during each callback. A callback can destroy a target or open a dialog.
func (m *Machine) transferFocus(target, flags int) int {
    if target == hwndDesktop {
        target = nullHandle
    }

    if target != nullHandle && !m.liveWindow(target) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    current := m.Presentation
    old := m.focus

    current.focusRevision++

    if target == old {
        return pmTrue
    }

    if m.changingFocus {
        return pmFalse
    }

    m.changingFocus = true

    defer func() {
        current.changingFocus = false
    }()

    previous := m.popupWindow()
    state := (flags & wordMask) << wordBits

    if m.liveWindow(old) {
        m.send(old, wmFocusChange, target, state | pmFalse)
    }

    if m.Presentation != current || target != nullHandle && !m.liveWindow(target) {
        return pmFalse
    }

    m.focus = target

    m.rememberPopupFocus(old, previous)

    if target != nullHandle {
        m.send(target, wmFocusChange, old, state | pmTrue)
    }

    if current == m.Presentation {
        if popup := m.popupWindow(); popup != nullHandle && popup != previous {
            m.post(event{popup, paint})
        }
    }

    return pmTrue
}

// defaultFocusChange relays WM_FOCUSCHANGE to the owner or parent. A
// frame sends WM_SETFOCUS to the focus window unless the caller suppressed
// that phase. A subclass that consumes the message controls its own behavior.
func (m *Machine) defaultFocusChange(handle, other, state int) int {
    for range maxWindowDepth {
        if handle == m.frameHWND || m.systemClasses[handle] == wcFrame {
            receive := state & wordMask
            flags := (state >> wordBits) & wordMask

            if receive == pmTrue && flags & fcNoSetFocus == 0 ||
                receive == pmFalse && flags & fcNoLoseFocus == 0 {
                if m.liveWindow(m.focus) {
                    m.send(m.focus, wmSetFocus, other, receive)
                }
            }

            return unhandledMessage
        }

        next := m.owners[handle]

        if next == nullHandle {
            next = m.windowParent(handle)
        }

        if next == handle || next == hwndDesktop || !m.liveWindow(next) {
            break
        }

        if m.procs[next] != nullPointer {
            return m.send(next, wmFocusChange, other, state)
        }

        handle = next
    }

    return unhandledMessage
}

// enSetFocus and the other WM_CONTROL codes identify focus transfers.
// PMWIN.H, PMMLE.H and PMSTDDLG.H assign a separate pair to each class.
const (
    enSetFocus   = 1   // EN_SETFOCUS
    enKillFocus  = 2   // EN_KILLFOCUS
    lnSetFocus   = 2   // LN_SETFOCUS
    lnKillFocus  = 3   // LN_KILLFOCUS
    mlnSetFocus  = 8   // MLN_SETFOCUS
    mlnKillFocus = 9   // MLN_KILLFOCUS
    cnSetFocus   = 112 // CN_SETFOCUS
    cnKillFocus  = 109 // CN_KILLFOCUS
    slnSetFocus  = 3   // SLN_SETFOCUS
    slnKillFocus = 4   // SLN_KILLFOCUS
    vnSetFocus   = 127 // VN_SETFOCUS
    vnKillFocus  = 128 // VN_KILLFOCUS
)

// notifyControlFocus sends WM_CONTROL from the stock WM_SETFOCUS handler.
// The owner may subclass a compound control to receive its child's messages.
// A subclass that consumes WM_SETFOCUS suppresses the stock notification.
func (m *Machine) notifyControlFocus(handle int, gaining bool) {
    owner := m.owners[handle]

    if owner == nullHandle || owner == handle {
        return
    }

    var gain, lose int

    data := handle

    switch m.systemClasses[handle] {
        case wcEntryField:
            gain, lose = enSetFocus, enKillFocus

        case wcListBox:
            gain, lose = lnSetFocus, lnKillFocus

        case wcMLE:
            const reserved = 0 // MLN_SETFOCUS and MLN_KILLFOCUS reserve mp2.

            gain, lose = mlnSetFocus, mlnKillFocus
            data = reserved

        case wcSpinButton:
            gain, lose = spbnSetFocus, spbnKillFocus

            if !gaining {
                data = nullHandle
            }

        case wcContainer:
            gain, lose = cnSetFocus, cnKillFocus

        case wcSlider:
            gain, lose = slnSetFocus, slnKillFocus

        case wcValueSet:
            gain, lose = vnSetFocus, vnKillFocus

        default:
            return
    }

    code := lose

    if gaining {
        code = gain
    }

    m.send(owner, wmControl, m.windowID(handle) | code << wordBits, data)
}
