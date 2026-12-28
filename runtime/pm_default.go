package pm

// winDefWindowProc runs default PM control, frame and client processing for an
// unhandled window message.
func (m *Machine) winDefWindowProc(p params) int {
    return m.defaultMessage(p, false)
}

// winDefDlgProc applies default dialog command, close and frame handling to a guest
// message.
func (m *Machine) winDefDlgProc(p params) int {
    return m.defaultMessage(p, true)
}

// unhandledMessage is the default MRESULT for a message with no further action.
const unhandledMessage = 0

// defaultMessage routes an unhandled control or frame message. A modal client can
// accept button commands as its return value.
func (m *Machine) defaultMessage(p params, dialog bool) int {
    const checkState = 0x03 // Low check-state bits of BM_SETCHECK.

    if p[1] == wmMouseMove {
        m.controlPointer(p[0])

        return unhandledMessage
    }

    if p[1] == wmHelp {
        return m.contextHelp(p[0], p[2] & wordMask)
    }

    if p[1] == wmContextMenu && m.systemClasses[p[0]] == wcContainer {
        return m.containerContext(p[0], p[2])
    }

    if m.systemClasses[p[0]] == wcMLE &&
        p[1] >= mlmSetTextLimit && p[1] <= mlmQueryImportExport {
        return m.multilineMessage(p[0], p[1], p[2], p[3])
    }

    if m.systemClasses[p[0]] == wcButton {
        switch p[1] {
            case bmQueryCheck:
                return m.checks[p[0]]

            case bmSetCheck:
                m.checks[p[0]] = p[2] & checkState

                return pmTrue
        }
    }

    if m.systemClasses[p[0]] == wcSlider {
        if result, ok := m.defaultSliderMessage(p); ok {
            return result
        }
    }

    if p[1] == paint && m.userButton(p[0]) {
        return m.paintUserButton(p[0])
    }

    if p[0] == m.frameHWND || dialog && p[0] == m.clientHWND {
        switch p[1] {
            case wmSetAccelTable:
                return m.winSetAccelTable(params{nullHandle, p[2], m.frameHWND})

            case wmQueryAccelTable:
                return m.accels[m.frameHWND]
        }
    }

    if p[1] == wmSetIcon || p[1] == wmQueryIcon {
        hwnd := p[0]

        if dialog && hwnd == m.clientHWND {
            hwnd = m.iconWindow()
        }

        if hwnd == m.frameHWND || hwnd == m.iconWindow() {
            return m.frameIconMessage(hwnd, p[1], p[2])
        }
    }

    if dialog && m.modal != nil && p[0] == m.clientHWND {
        if p[1] == closeMsg {
            return m.send(p[0], command, didCancel, cmdSrcPushButton)
        }

        if p[1] == command &&
            (p[2] == didOK || p[2] == didCancel || p[3] & wordMask == cmdSrcPushButton) {
            m.modal.done = true
            m.modal.result = p[2]

            return pmTrue
        }
    }

    if m.modal != nil && m.modal.frame == p[0] && p[0] != nullHandle {
        switch p[1] {
            case wmTrackFrame:
                return m.trackDialogFrame(p[2])

            case wmQueryTrackInfo:
                return m.dialogTrackInfo(p[2], p[3])
        }
    }

    if p[0] == m.frameHWND || m.modal != nil && m.modal.frame == p[0] &&
        (p[1] == updateFrame || p[1] == queryFrameCtlCount || p[1] == formatFrame) {
        return m.defaultFrame(p[0], p[1], p[2], p[3])
    }

    if m.modal != nil && m.modal.frame == p[0] &&
        p[1] == wmSysCommand && p[2] & wordMask == scClose {
        m.post(event{p[0], closeMsg})

        return pmTrue
    }

    if !dialog && p[0] == m.clientHWND && p[1] == closeMsg {
        if m.modal != nil && m.modal.frame == p[0] {
            m.showWindow(p[0], false)

            return pmTrue
        }

        //the client has completed its close handling and delegated termination
        m.post(event{nullHandle, quit})
    }

    return unhandledMessage
}

// defaultSliderMessage handles the standard slider message subset and distinguishes a
// zero result from an unrecognized message.
func (m *Machine) defaultSliderMessage(p params) (int, bool) {
    const sliderSelector = 0x03 // Low slider attribute selector in MPARAM1.

    key := pair{p[0], sliderShaft - (p[2] & sliderSelector)}

    switch p[1] {
        case wmSetWindowParams:
            return m.setSliderParams(p[0], p[2]), true

        case wmQueryWindowParams:
            return m.sliderParams(p[0], p[2]), true

        case slmAddDetent:
            return m.next(), true

        case slmQuerySliderInfo:
            return m.values[key], true

        case slmQueryScaleText:
            return m.sliderText(p[0], p[2], p[3]), true

        case slmQueryTickSize:
            return m.sliderTickSize(p[0], p[2] & wordMask), true

        case slmSetSliderInfo:
            m.values[key] = p[3]

            return pmTrue, true

        case slmSetScaleText:
            m.sliderLabels[pair{p[0], p[2] & wordMask}] = m.text(p[3])

            return pmTrue, true

        case slmSetTickSize:
            tick := p[2] & wordMask

            if tick == smaSetAllTicks {
                for prior := range m.sliderTicks {
                    if prior[0] == p[0] {
                        delete(m.sliderTicks, prior)
                    }
                }
            }

            //MPARAM1 packs usTickNum and usTickSize while MPARAM2 is reserved
            m.sliderTicks[pair{p[0], tick}] = p[2] >> wordBits & wordMask

            return pmTrue, true
    }

    return unhandledMessage, false
}
