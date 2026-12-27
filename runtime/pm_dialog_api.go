package pm

// didOK and didCancel are the standard dialog command identifiers.
// A pushbutton can also complete a modal dialog with a custom command.
const (
    didOK       = 1      // DID_OK
    didCancel   = 2      // DID_CANCEL
    dialogError = 0xffff // DID_ERROR
)

// winLoadDlg loads a guest dialog without starting a modal loop.
func (m *Machine) winLoadDlg(p params) int {
    return m.loadDialog(p)
}

// winDlgBox runs a resource dialog through its guest procedure.
func (m *Machine) winDlgBox(p params) int {
    return m.dialogBox(p)
}

// winProcessDlg processes a guest modal dialog or a secondary frame until dismissal.
func (m *Machine) winProcessDlg(p params) int {
    //a worker-owned splash screen has no independent host input queue
    if m.workerID != mainThreadID {
        return pmFalse
    }

    if m.yieldUI == nil {
        return dialogError
    }

    if m.manualFrame &&
        m.systemClasses[p[0]] == wcFrame &&
        p[0] != m.frameHWND {
        return m.processFrame(p[0], false)
    }

    if p[0] == m.frameHWND && m.standardDialogFrame() &&
        m.FixedDialog() && m.modal == nil {
        return m.processStandardDialog()
    }

    if m.previous == nil || p[0] != m.clientHWND {
        return dialogError
    }

    m.modal = &modalDialog{result: didCancel}

    return m.processDialog(p[0], m.modal)
}

// winDismissDlg records the result and ends the active guest dialog.
func (m *Machine) winDismissDlg(p params) int {
    if m.modal == nil && !m.FixedDialog() {
        return pmFalse
    }

    frame := m.modal != nil && p[0] == m.frameHWND && m.standardDialogFrame()

    if p[0] != m.clientHWND && !frame {
        return pmFalse
    }

    if m.modal != nil {
        m.modal.done = true
        m.modal.result = p[1]
    } else if m.previous != nil {
        m.destroyWindow(p[0])
    } else {
        m.post(event{nullHandle, quit})
    }

    return pmTrue
}

// winEnumDlgItem finds the next item in dialog traversal order.
func (m *Machine) winEnumDlgItem(p params) int {
    return m.enumDialogItem(p[0], p[1], p[2])
}

// winSendDlgItemMsg sends a message to a child identified by its dialog ID.
func (m *Machine) winSendDlgItemMsg(p params) int {
    return m.send(m.children[pair{p[0], p[1]}], p[2], p[3], p[4])
}

// winQueryDlgItemText writes the available text up to the caller's buffer length.
func (m *Machine) winQueryDlgItemText(p params) int {
    h := m.children[pair{p[0], p[1]}]

    if h == nullHandle || m.destroying[h] || int32(p[2]) <= 0 || p[3] == nullPointer {
        return pmFalse
    }

    return m.putText(p[3], m.titles[h], p[2])
}

// winSetDlgItemText changes the title of an existing dialog child.
func (m *Machine) winSetDlgItemText(p params) int {
    h := m.children[pair{p[0], p[1]}]

    if h == nullHandle {
        return pmFalse
    }

    m.titles[h] = m.text(p[2])

    return pmTrue
}

// winMapDlgPoints returns the number of points already in logical coordinates.
func (m *Machine) winMapDlgPoints(p params) int {
    return p[2]
}

// winFontDlg runs the session's virtual font chooser.
func (m *Machine) winFontDlg(p params) int {
    return m.fontDialog(p[2])
}

// winDefFileDlgProc applies default dialog handling to file chooser messages.
func (m *Machine) winDefFileDlgProc(p params) int {
    return m.winDefDlgProc(p)
}

// winFileDlg runs the guest file chooser and writes the selected virtual path and
// result.
func (m *Machine) winFileDlg(p params) int {
    const (
        flagsOffset  = 4      // FILEDLG.fl
        resultOffset = 12     // FILEDLG.lReturn
        pathOffset   = 52     // FILEDLG.szFullFile
        saveAs       = 0x0200 // FDS_SAVEAS_DIALOG
    )

    dialog := p[2]
    path := m.pick(m.word(dialog + flagsOffset) & saveAs != 0)

    if path == "" {
        m.words(dialog + resultOffset, didCancel)

        return pmTrue
    }

    m.words(dialog + resultOffset, didOK)
    m.putText(dialog + pathOffset, path, guestPathBytes)

    return pmTrue
}

// winMessageBox queues a virtual notification and chooses a safe response when
// confirmation is unavailable.
func (m *Machine) winMessageBox(p params) int {
    const (
        maxNotifications = 8    // Limit unacknowledged host notifications.
        buttons          = 0x0f // Message box button group in the style word.
        okCancel         = 1    // MB_OKCANCEL
        yesNo            = 4    // MB_YESNO
        yesNoCancel      = 5    // MB_YESNOCANCEL
        chooseOK         = 1    // MBID_OK
        chooseCancel     = 2    // MBID_CANCEL
        chooseNo         = 7    // MBID_NO
    )

    check(len(m.dialogs) < maxNotifications, "dialog limit")

    m.dialogs = append(m.dialogs, Dialog{m.text(p[3]), m.text(p[2])})

    //the asynchronous host notification cannot authorize a destructive choice
    switch p[5] & buttons {
        case okCancel, yesNoCancel:
            return chooseCancel

        case yesNo:
            return chooseNo

        default:
            return chooseOK
    }
}
