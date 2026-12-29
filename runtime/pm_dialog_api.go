package pm

import (
    "strconv"
    "strings"
)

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

// numericItem looks up an existing child with a 16-bit dialog ID.
// A missing item must not silently address a different control via truncation.
func (m *Machine) numericItem(parent, id int) int {
    h := m.children[pair{parent, id}]

    if uint32(id) > wordMask || h == nullHandle || m.destroying[h] {
        m.pmFailure(pmerrInvalidHWND)

        return nullHandle
    }

    return h
}

// winQueryDlgItemShort converts decimal text to a SHORT or USHORT.
// Failed conversions leave the two-byte destination and its neighbors intact.
func (m *Machine) winQueryDlgItemShort(p params) int {
    const decimal = 10 // PM numeric fields use ASCII decimal digits.

    h := m.numericItem(p[0], p[1])

    if h == nullHandle || p[2] == nullPointer {
        return pmFalse
    }

    text := strings.Trim(m.titles[h], " \t")

    if p[3] != pmFalse {
        value, err := strconv.ParseInt(text, decimal, wordBits)

        if err != nil {
            return pmFalse
        }

        m.putShort(p[2], int(value))
    } else {
        value, err := strconv.ParseUint(text, decimal, wordBits)

        if err != nil {
            return pmFalse
        }

        m.putShort(p[2], int(value))
    }

    return pmTrue
}

// winSetDlgItemShort formats the low word of the guest argument as a signed
// or unsigned decimal integer in the selected dialog child.
func (m *Machine) winSetDlgItemShort(p params) int {
    h := m.numericItem(p[0], p[1])

    if h == nullHandle {
        return pmFalse
    }

    value := int(uint16(p[2]))

    if p[3] != pmFalse {
        value = int(int16(p[2]))
    }

    m.titles[h] = strconv.Itoa(value)

    return pmTrue
}

// winQueryDlgItemTextLength counts guest characters without the final NUL.
// The item ID is a full ULONG, unlike the numeric dialog helpers' USHORT.
func (m *Machine) winQueryDlgItemTextLength(p params) int {
    h := m.children[pair{p[0], p[1]}]

    if h == nullHandle || m.destroying[h] {
        return m.pmFailure(pmerrInvalidHWND)
    }

    return m.winQueryWindowTextLength(params{h})
}

// winQueryDlgItemText writes the available text up to the caller's buffer length.
func (m *Machine) winQueryDlgItemText(p params) int {
    h := m.children[pair{p[0], p[1]}]

    if h == nullHandle || m.destroying[h] || int32(p[2]) <= 0 || p[3] == nullPointer {
        return pmFalse
    }

    return m.winQueryWindowText(params{h, p[2], p[3]})
}

// winSetDlgItemText changes the title of an existing dialog child.
func (m *Machine) winSetDlgItemText(p params) int {
    h := m.children[pair{p[0], p[1]}]

    if h == nullHandle {
        return pmFalse
    }

    m.titles[h] = m.queueText(p[2])

    return pmTrue
}

// winMapDlgPoints converts signed POINTL coordinates in place using the
// same system cell as DLGTEMPLATE. A false flag converts pixels back to
// dialog units. CBXML uses both directions when laying out dynamic forms.
func (m *Machine) winMapDlgPoints(p params) int {
    address, count := p[1], p[2]
    toPixels := p[3] != pmFalse

    if count < 0 || count > maxMappedPoints || count > 0 && address == nullPointer {
        return pmFalse
    }

    for i := range count {
        at := address + i * pointBytes
        point := m.gpiPoint(at)

        for axis, value := range point {
            if toPixels {
                point[axis] = value * pixelsPerDialogUnit
            } else {
                point[axis] = value / pixelsPerDialogUnit
            }
        }

        m.words(at, point[0], point[1])
    }

    return pmTrue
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
    dialog := p[2]
    save := m.word(dialog + fileFlagsOffset) & fdsSaveAsDialog != 0

    if m.canShowDialog() && m.Choose == nil && (!save || m.ChooseSave == nil) {
        return m.chooseDocument(dialog, save)
    }

    path := m.pick(save)

    if path == "" {
        m.words(dialog + fileResultOffset, didCancel)

        return pmTrue
    }

    m.words(dialog + fileResultOffset, didOK)
    m.putText(dialog + filePathOffset, path, guestPathBytes)

    return pmTrue
}

// winMessageBox waits for an explicit guest button in an interactive PM frame.
// Headless and noninteractive callers receive a notification and a safe result.
func (m *Machine) winMessageBox(p params) int {
    const maxNotifications = 8 // Limit unacknowledged host notifications.

    message := Dialog{m.text(p[3]), m.text(p[2])}

    if m.canShowDialog() {
        return m.showMessage(message, p[5])
    }

    check(len(m.dialogs) < maxNotifications, "dialog limit")

    m.dialogs = append(m.dialogs, message)

    //the asynchronous host notification cannot authorize a destructive choice
    switch p[5] & mbGroupMask {
        case mbOKCancel, mbYesNoCancel:
            return mbIDCancel

        case mbYesNo:
            return mbIDNo

        default:
            return mbIDOK
    }
}
