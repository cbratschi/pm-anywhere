package pm

// QWS_FLAGS and QWS_RESULT occupy adjacent USHORTs in the PM frame data.
// WinProcessDlg can run again after the application clears FF_DLGDISMISSED.
const (
    qwsFlags       = 0x0008
    qwsResult      = 0x000a
    ffDlgDismissed = 0x0010
)

// dismissedDialog reports the current state of the template's frame word.
// Use the guest storage so WinSetWindowUShort and WinSetWindowBits agree.
func (m *Machine) dismissedDialog(hwnd int) bool {
    return m.readWindowField(hwnd, qwsFlags, wordBytes) & ffDlgDismissed != 0
}

// dismissTemplate hides the caller's window while preserving its controls.
// WinDismissDlg accepts a ULONG. Only the low word is exposed in QWS_RESULT.
func (m *Machine) dismissTemplate(hwnd, result int) int {
    if !m.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    m.dialogResult = result

    m.writeWindowField(hwnd, qwsResult, wordBytes, result, wordMask)
    m.writeWindowField(hwnd, qwsFlags, wordBytes, ffDlgDismissed, ffDlgDismissed)

    if m.modal != nil {
        m.modal.result = result
        m.modal.done = true
    }

    m.showWindow(hwnd, false)

    return pmTrue
}

// processTemplate runs one modal wait. WinDlgBox destroys its own window
// afterward. With WinProcessDlg the caller can inspect the hidden controls
// and must eventually call WinDestroyWindow (PM2 topics 668 and 1747).
func (m *Machine) processTemplate(hwnd int, d *modalDialog) int {
    if m.dismissedDialog(hwnd) {
        return m.dialogResult
    }

    owner := m.owners[hwnd]

    if owner != nullHandle && m.winIsWindowEnabled(params{owner}) == pmTrue {
        focus := m.messageFrame(owner).focus

        m.winEnableWindow(params{owner, pmFalse})

        defer m.restoreDialogOwner(owner, focus)
    }

    return m.dialogLoop(hwnd, d)
}

// restoreDialogOwner re-enables only an owner disabled by this modal wait.
// Preserve a new focus chosen during a callback. Otherwise restore the
// original control if it survived and still accepts input.
func (m *Machine) restoreDialogOwner(owner, focus int) {
    view := m.messageFrame(owner)

    if !view.liveWindow(owner) {
        return
    }

    m.winEnableWindow(params{owner, pmTrue})

    if focus == nullHandle || view.focus != nullHandle || view.pendingFocus != nullHandle ||
        !view.liveWindow(focus) || view.windowDisabled(focus) {
        return
    }

    if view != m.Presentation {
        defer m.enterFrame(view)()
    }

    m.transferFocus(focus, fcDefault)
}
