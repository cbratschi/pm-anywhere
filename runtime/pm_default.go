package pm

// winDefWindowProc runs default PM control, frame and client processing for an
// unhandled window message.
func (m *Machine) winDefWindowProc(p params) int {
    return m.defaultMessage(p, false)
}

// winDefDlgProc applies default dialog command, close and frame handling to a guest
// message.
func (m *Machine) winDefDlgProc(p params) int {
    if p[1] == wmQueryBorderSize {
        return m.queryFrameBorder(p[0], p[2])
    }

    return m.defaultMessage(p, true)
}

// unhandledMessage is the default MRESULT for a message with no further action.
const unhandledMessage = 0

// csHitTest and the WM_HITTEST values are the PMWIN.H class flag, message
// and signed results. Mouse messages carry the hit code in a USHORT.
const (
    csHitTest     = 0x00000008 // CS_HITTEST.
    wmHitTest     = 0x000c     // WM_HITTEST.
    htNormal      = 0          // HT_NORMAL.
    htTransparent = -1         // HT_TRANSPARENT.
    htDiscard     = -2         // HT_DISCARD.
    htError       = -3         // HT_ERROR.
)

// defaultHit is the WM_HITTEST result of WinDefWindowProc. A subclass
// calling this procedure bypasses the original class's hit processing.
func (p *Presentation) defaultHit(h int) int {
    if p.windowDisabled(h) {
        return htError
    }

    return htNormal
}

// frameWindowProc is the WC_FRAME procedure a subclass can call to retain
// frame processing. WinDefWindowProc itself does not report a border.
var frameWindowProc = &flatExport{
    key:  "PMWIN.WC_FRAME",
    name: "FrameWndProc",
    call: (*Machine).frameMessage,
}

// frameMessage handles messages forwarded to the original WC_FRAME procedure.
func (m *Machine) frameMessage(p params) int {
    if p[1] == wmHScroll || p[1] == wmVScroll || p[1] == wmInitMenu {
        //WC_FRAME forwards to its own FID_CLIENT and discards the reply
        view := m.messageFrame(p[0])

        if p[1] == wmInitMenu {
            //the system menu and independent popups do not initialize FID_CLIENT
            bar := view.frameActionBar(p[0])

            if bar == nullHandle || p[3] != bar && !view.isDescendant(p[3], bar) {
                return unhandledMessage
            }
        }

        client := view.children[pair{p[0], fidClient}]

        if client != nullHandle && client != p[0] && view.parents[client] == p[0] && !view.destroying[client] {
            m.sendWindowMessage(params{client, p[1], p[2], p[3]})
        }

        return unhandledMessage
    }

    if p[1] == wmChar && m.dialogKey(p[0], p[2], p[3]) {
        return m.defaultDialogKey(p[0], p[2], p[3], false)
    }

    if p[1] == wmQueryBorderSize {
        return m.queryFrameBorder(p[0], p[2])
    }

    return m.defaultMessage(p, false)
}

// staticWindowProc is the WC_STATIC class procedure returned to a subclass
// as a callable guest address. WinDefWindowProc has its own hit behavior.
var staticWindowProc = controlProcedure(wcStatic, "STATIC", "Static", (*Machine).staticMessage)

// staticMessage dispatches a message passed back to the original WC_STATIC
// procedure. A guest can still override WM_HITTEST in its own subclass.
func (m *Machine) staticMessage(p params) int {
    if p[1] == wmHitTest {
        return m.messageFrame(p[0]).staticHit(p[0])
    }

    return m.defaultMessage(p, false)
}

// transparentStatic reports the styles whose WC_STATIC procedure returns
// HT_TRANSPARENT for WM_HITTEST. A painted rectangle can block the view
// of another window while still passing input to it.
func transparentStatic(style int) bool {
    kind := style & staticKindMask

    return kind == ssGroupBox || kind >= ssFgndRect && kind <= ssBkgndFrame
}

// staticHit lets input pass through a stock WC_STATIC rectangle, frame or
// group box. Other static styles use the normal default window procedure.
func (p *Presentation) staticHit(h int) int {
    if transparentStatic(p.values[pair{h, qwlStyle}]) {
        return htTransparent
    }

    return p.defaultHit(h)
}

// defaultMessage routes an unhandled control or frame message. A modal client can
// accept button commands as its return value.
func (m *Machine) defaultMessage(p params, dialog bool) int {
    if p[1] == wmFocusChange {
        return m.defaultFocusChange(p[0], p[2], p[3])
    }

    if p[1] == wmHitTest {
        return m.defaultHit(p[0])
    }

    if p[1] == wmControlPointer {
        return p[3]
    }

    if m.systemClasses[p[0]] == wcButton && m.trackToolbarButton(p[0], p[1], p[2]) {
        return unhandledMessage
    }

    if p[1] == wmMouseMove {
        m.controlPointer(p[0])

        return unhandledMessage
    }

    if p[1] == wmHelp {
        return m.defaultHelp(p[0], p[2], p[3])
    }

    if p[1] == wmButton1Click && m.systemClasses[p[0]] == wcContainer {
        return m.selectContainerRecord(p[0], p[2])
    }

    if p[1] == wmContextMenu {
        if m.systemClasses[p[0]] == wcContainer {
            return m.containerContext(p[0], p[2])
        }

        if book := m.books[p[0]]; book != nil {
            return m.bookContext(book, p[2])
        }
    }

    if m.systemClasses[p[0]] == wcMLE &&
        p[1] >= mlmSetTextLimit && p[1] <= mlmQueryImportExport {
        return m.multilineMessage(p[0], p[1], p[2], p[3])
    }

    if result, ok := m.stockControlMessage(p[0], p[1], p[2], p[3]); ok {
        return result
    }

    if p[1] == wmChar && m.dialogKey(p[0], p[2], p[3]) {
        if dialog {
            return m.defaultDialogKey(p[0], p[2], p[3], true)
        }

        return m.forwardCharacter(p[0], p[2], p[3])
    }

    if m.systemClasses[p[0]] == wcSlider {
        if result, ok := m.defaultSliderMessage(p); ok {
            return result
        }
    }

    if p[1] == wmSetWindowParams {
        return m.setCaptionParams(p[0], p[2])
    }

    if p[1] == paint && m.userButton(p[0]) {
        return m.paintUserButton(p[0])
    }

    if p[1] == wmSetAccelTable || p[1] == wmQueryAccelTable {
        target := p[0]

        if dialog && target == m.clientHWND {
            target = m.acceleratorFrame()
        }

        if target == m.frameHWND || target == m.acceleratorFrame() {
            if p[1] == wmSetAccelTable {
                return m.winSetAccelTable(params{nullHandle, p[2], target})
            }

            return m.accels[target]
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

    if dialog && (m.modal != nil || m.templateWindow) && p[0] == m.clientHWND {
        if p[1] == closeMsg {
            return m.send(p[0], command, didCancel, cmdSrcPushButton)
        }

        if p[1] == command &&
            (p[2] == didOK || p[2] == didCancel || p[3] & wordMask == cmdSrcPushButton) {
            return m.winDismissDlg(params{p[0], p[2]})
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

    if m.childFrame(p[0]) != nil {
        return m.childFrameMessage(p[0], p[1], p[2], p[3])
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
