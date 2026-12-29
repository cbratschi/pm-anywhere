package pm

// commandTarget respects explicit ownership by a subclassed frame. The
// focused client receives WM_CHAR, but its owner handles File commands.
func (m *Machine) commandTarget() int {
    if m.modal != nil && m.modal.frame != 0 {
        return m.modal.frame
    }

    if m.clientOwner == m.frameHWND && m.procs[m.frameHWND] != 0 {
        return m.frameHWND
    }

    return m.clientHWND
}

// repaintClient coalesces partial GPI changes into an authoritative WM_PAINT,
// including the guest's owner-drawn status bar.
func (m *Machine) repaintClient() {
    m.post(event{m.clientHWND, paint})

    if h := m.children[pair{m.frameHWND, statusID}]; h != 0 {
        m.post(event{h, paint})
    }
}

// setInsertMode updates the machine-wide entry mode and returns the old
// SV_INSERTMODE flag for EM_SETINSERTMODE.
func (m *Machine) setInsertMode(insert bool) int {
    previous := m.winQuerySysValue(params{hwndDesktop, svInsertMode})
    value := pmFalse

    if insert {
        value = pmTrue
    }

    m.winSetSysValue(params{hwndDesktop, svInsertMode, value})

    return previous
}

// Key sends a character or PM virtual key to the focused window. An unbound
// F1 key requests WM_HELP from the active dialog or application frame.
// Use zero for an absent character or key. Modifiers are KC_SHIFT (8),
// KC_CTRL (16) and KC_ALT (32). Unrepresentable characters are ignored.
func (m *Machine) Key(ch rune, vk, modifiers int) error {
    const noScanCode = 0 // No PC make code for this key.

    if m.windows.inputDisabled {
        return nil
    }

    if track := m.windows.tracking; track != nil {
        track.trackKey(vk)

        return m.Run()
    }

    state := &m.windows
    state.scan = scanCode(ch, vk)
    state.keyModifiers = modifiers & keyModifiers

    defer func() {
        state.scan, state.keyModifiers = noScanCode, noModifiers
    }()

    flags, code := modifiers & keyModifiers, 0

    if ch > 0 {
        b, ok := singleBytePages[m.queueEncoding()].EncodeRune(ch)

        if !ok {
            return nil
        }

        flags |= kcChar
        code = int(b)
    }

    if vk > 0 && vk <= 255 {
        flags |= kcVirtualKey
    } else {
        vk = 0
    }

    if flags & (kcChar | kcVirtualKey) == 0 {
        return nil
    }

    if vk == vkInsert && flags & keyModifiers == 0 {
        m.setInsertMode(m.winQuerySysValue(params{hwndDesktop, svInsertMode}) == pmFalse)
    }

    //a dialog's explicit accelerators take precedence over default Esc and Enter
    if m.FixedDialog() {
        table := m.tables[m.accels[m.clientHWND]]

        if id, ok := matchAccelerator(table, code, vk, flags); ok {
            m.post(event{m.clientHWND, command, id, cmdSrcAccelerator})

            return m.Run()
        }
    }

    if m.FixedDialog() && flags & (kcCtrl | kcAlt) == 0 {
        if vk == vkTab || vk == vkBackTab {
            return m.TabDialog(nullHandle, vk == vkBackTab || flags & kcShift != 0)
        }

        if handled, err := m.focusedButton(vk); handled {
            return err
        }
    }

    dialog := m.Modal() || m.standardDialogFrame() && m.FixedDialog()

    if dialog && (vk == vkEsc || vk == vkNewline || vk == vkEnter) {
        if m.inlineEditor(m.focus) {
            if vk == vkNewline {
                vk = vkEnter
            }

            m.post(event{m.focus, wmChar, flags | singleKey, code | vk << wordBits})

            return m.Run()
        }

        if vk == vkEsc {
            return m.Quit()
        }

        for _, item := range m.dialogItems {
            if item.Class == wcButton && item.Style & bsDefault != 0 && !m.Disabled[item.Handle] {
                return m.Command(item.ID)
            }
        }
    }

    if id, ok := m.Accelerator(code, vk, flags); ok {
        m.post(event{m.commandTarget(), command, id, cmdSrcAccelerator})
    } else if vk == vkF1 && flags & keyModifiers == 0 && (m.modal == nil || m.modal.system == nil) &&
        m.queryHelp(m.commandTarget()) != 0 {
        m.post(event{m.commandTarget(), wmHelp, 0, cmdSrcAccelerator})
    } else {
        msg := event{m.focus, wmChar, flags | singleKey, code | vk << wordBits}

        if m.VideoInput() && state.scan != noScanCode {
            msg = m.videoPress(msg, state.scan)
        }

        m.post(msg)

        if m.hasCaret {
            m.repaintClient()
        }
    }

    return m.Run()
}

// Accelerator checks a dialog client's own ACCELTABLE before its frame.
// The host can use the command ID to prepare a virtual picker before dispatch.
func (p *Presentation) Accelerator(code, vk, flags int) (int, bool) {
    for _, window := range []int{p.clientHWND, p.frameHWND} {
        if id, ok := matchAccelerator(p.tables[p.accels[window]], code, vk, flags); ok {
            return id, true
        }
    }

    return 0, false
}

// matchAccelerator matches one packed ACCELTABLE by character or virtual key.
func matchAccelerator(table []byte, code, vk, flags int) (int, bool) {
    if len(table) < 4 {
        return 0, false
    }

    for b := table[4:]; len(b) >= 6; b = b[6:] {
        f, k, id := int(le.Uint16(b)), int(le.Uint16(b[2:])), int(le.Uint16(b[4:]))

        if f & keyModifiers != flags & keyModifiers {
            continue
        }

        if f & afVirtualKey != 0 && vk != 0 && k == vk ||
            f & afChar != 0 && code != 0 && k == code {
            return id, true
        }
    }

    return 0, false
}

// clearPress releases button and slider tracking without delivering a click.
func (p *Presentation) clearPress() {
    p.trackingButton = false
    p.buttonOrigin = nullHandle
    p.buttonTool = nullHandle
    p.pressed = nullHandle
    p.spinStep = spinIdle
    p.sliderDrag = nullHandle
}

// PressButton starts tracking a dialog press in top-left client coordinates.
// Negative coordinates cancel tracking. The result reports a bevel change.
func (m *Machine) PressButton(x, y int) bool {
    before := m.pressed

    m.clearPress()

    if x < 0 || y < 0 {
        return before != nullHandle
    }

    m.trackingButton = true
    m.buttonOrigin, m.spinStep = m.buttonAt(x, y)
    m.pressed = m.buttonOrigin

    if m.buttonOrigin == nullHandle {
        m.sliderDrag = m.sliderAt(m.clientHWND, m.dialogItems, x, y)
    }

    return before != m.pressed
}

// TrackButton updates the bevel while the pointer moves in client coordinates.
// Only the original button can appear pressed. It reports a visual change.
func (m *Machine) TrackButton(x, y int) bool {
    if m.buttonOrigin == 0 {
        return false
    }

    before := m.pressed

    m.pressed = 0

    handle, step := m.buttonAt(x, y)

    if handle == m.buttonOrigin && step == m.spinStep {
        m.pressed = m.buttonOrigin
    }

    return before != m.pressed
}

// releaseButton ends a captured press and permits a click only on the original
// button. Direct clicks and clicks entirely outside push buttons remain valid.
func (m *Machine) releaseButton(x, y int) bool {
    if !m.trackingButton {
        return true
    }

    origin, step := m.buttonOrigin, m.spinStep
    target, direction := m.buttonAt(x, y)

    m.clearPress()

    return origin == target && step == direction
}

// Spin direction is also the signed increment sent to SPBM_SETCURRENTVALUE.
const (
    spinIdle       = 0
    spinUp         = 1
    spinDown       = -1
    spinArrowWidth = 16 // Logical pixels inside the outer entry border.
    spinRim        = 1  // Recessed PM entry edge, in logical pixels.
)

// spinDirection returns the half of the diagonal button at a lower-left
// PM point. The unused template space above the visible entry is inert.
func (p *Presentation) spinDirection(item dialogItem, x, y int) int {
    height := p.spinHeight(item) - 2 * spinRim
    row := item.Y + spinRim + height - 1 - y
    column := x - (item.X + item.W - spinArrowWidth - spinRim)

    if row < 0 || row >= height || column < 0 || column >= spinArrowWidth {
        return spinIdle
    }

    if column * height + row * spinArrowWidth >= spinArrowWidth * height {
        return spinDown
    }

    return spinUp
}

// pushButton includes owner-painted push buttons. They receive WM_COMMAND
// on release even though their appearance comes from WM_CONTROL.
func (item dialogItem) pushButton() bool {
    kind := item.Style & buttonKindMask

    return item.Class == wcButton && (kind == bsPushButton || kind == bsUserButton)
}

// buttonAt returns the enabled push button or spin half at a top-left
// client position on the captured tool, dialog or active notebook page.
func (m *Machine) buttonAt(x, y int) (int, int) {
    if x < 0 || y < 0 {
        return nullHandle, spinIdle
    }

    client := m.clientHWND
    items := m.dialogItems

    if m.buttonTool != nullHandle {
        if !m.activeTool(m.buttonTool) {
            return nullHandle, spinIdle
        }

        client = m.buttonTool
        items = m.frameItems(client)

        m.locateItems(client, items)
    }

    y = m.sizes[client][1] - 1 - y

    for _, item := range items {
        if book := m.books[item.Handle]; book != nil {
            _, page := m.bookLayout(item, book)
            items = append(items[:len(items):len(items)], page...)
        }
    }

    for _, item := range items {
        if item.Style & wsVisible == 0 || m.Disabled[item.Handle] ||
            x < item.X || y < item.Y || x >= item.X + item.W || y >= item.Y + item.H {
            continue
        }

        if item.pushButton() {
            return item.Handle, spinIdle
        }

        if item.Class == wcSpinButton {
            if step := m.spinDirection(item, x, y); step != spinIdle {
                return item.Handle, step
            }
        }
    }

    return nullHandle, spinIdle
}

// queuedButtonUp reserves a host-only event outside the unsigned PM message
// range. A guest can capture the mouse while processing the preceding press.
const queuedButtonUp = -1

// frontEvent resolves a pending physical release in the current capture
// window's coordinates. Leave the queue intact for WinPeekMsg and keep the
// original destination of messages explicitly posted by the application.
func (m *Machine) frontEvent() event {
    msg := m.queue[0]

    if msg[1] != queuedButtonUp {
        return msg
    }

    msg[1] = wmButton1Up
    target := m.capture

    if target == 0 || target == msg[0] || m.destroying[target] {
        return msg
    }

    from := m.origin(msg[0])
    to := m.origin(target)
    x := int(int16(msg[2])) + from[0] - to[0]
    y := int(int16(msg[2] >> wordBits)) + from[1] - to[1]

    msg[0] = target
    msg[2] = x & wordMask | (y & wordMask) << wordBits

    return msg
}

// clickClient maps the host position into the guest window and preserves
// the application's hit testing in subclassed controls.
func (m *Machine) clickClient(x, y int) error {
    if m.buttonTool != nullHandle {
        m.clearPress()

        return nil
    }

    if m.sliderDrag != 0 {
        item, ok := m.activeDialogItem(m.sliderDrag)

        m.clearPress()

        if ok {
            _, err := m.moveSlider(m.clientHWND, item, x, y, false)

            return err
        }

        return nil
    }

    previous := m.pressed
    released := m.releaseButton(x, y)

    if err := m.redrawButton(previous); err != nil {
        return err
    }

    if !released {
        return nil
    }

    if m.documentPane() != nullHandle {
        target, point := m.dialogSurface(x, y)

        if target != nullHandle {
            flags := m.dragModifiers << wordBits

            m.post(event{target, wmButton1Down, point, flags})
            m.post(event{target, queuedButtonUp, point, flags})
            m.post(event{target, wmButton1Click, point, flags})

            return m.Run()
        }
    }

    return m.clickControls(m.clientHWND, m.dialogItems, x, y)
}

// clickControls dispatches a client-relative click without switching the
// machine's main document, including when a tool window owns the controls.
// A BS_HELP button sends WM_HELP to the dialog before default processing.
func (m *Machine) clickControls(client int, items []dialogItem, x, y int) error {
    s := m.sizes[client]
    y = s[1] - 1 - y

    if x < 0 || y < 0 || x >= s[0] || y >= s[1] {
        return nil
    }

    target := client

    for _, item := range items {
        if book := m.books[item.Handle]; book != nil {
            tabs, page := m.bookLayout(item, book)

            height := 0

            if m.tabbed(item) {
                height = m.tabHeight(item)
            }

            //topmost shapes receive input first where neighboring tabs overlap
            for i := len(tabs) - 1; i >= 0; i-- {
                tab := tabs[i]

                if tab.hit(x, y, height, item.Style & bksMajorTabBottom != 0) {
                    if tab.part == scrollTabs {
                        book.first = tab.section

                        return nil
                    }

                    m.post(event{item.Handle, bkmTurnToPage, tab.page})

                    return m.Run()
                }
            }

            items = append(items[:len(items):len(items)], page...)
        }
    }

    for _, item := range items {
        if item.Style & wsVisible == 0 ||
            x < item.X ||
            y < item.Y ||
            x >= item.X + item.W ||
            y >= item.Y + item.H {
            continue
        }

        if item.Class == wcComboBox && y < item.Y + item.H - comboFieldHeight {
            continue
        }

        if item.Class == wcStatic || item.Class == wcNotebook {
            continue
        }

        if m.Disabled[item.Handle] {
            return nil
        }

        owner := m.parents[item.Handle]

        if m.owners[item.Handle] != 0 {
            owner = m.owners[item.Handle]
        }

        if item.Class == wcContainer && m.containers[item.Handle] != nil {
            view := m.containers[item.Handle]

            row := item.Y + item.H - 1 - y

            if view.attributes & cvTree != 0 {
                return m.clickTree(item.Handle, view, x - item.X, row)
            }

            return m.clickRecord(item, view, row)
        }

        if item.Class == wcSlider {
            _, err := m.moveSlider(client, item, x, s[1] - 1 - y, false)

            return err
        }

        if item.Class == wcValueSet {
            return m.selectCell(m.controls[item.Handle], item, x - item.X, item.Y + item.H - 1 - y)
        }

        if spin := m.spins[item.Handle]; spin != nil {
            step := m.spinDirection(item, x, y)

            if step == spinIdle {
                return nil
            }

            if m.focus != item.Handle {
                if m.spins[m.focus] != nil {
                    m.notifySpin(m.focus, spbnKillFocus)
                }

                m.focus = item.Handle

                m.post(event{owner, wmControl, item.ID | spbnSetFocus << wordBits, item.Handle})
            }

            notification := spbnUpArrow // SPBN_UPARROW

            if step < 0 {
                notification = spbnDownArrow // SPBN_DOWNARROW
            }

            m.post(event{owner, wmControl, item.ID | notification << wordBits, item.Handle})

            if m.spinMessage(item.Handle, spin, spbmSetCurrentValue, spin.index + step, 0) != 0 {
                m.post(event{owner, wmControl, item.ID | spbnChange << wordBits, item.Handle}) // SPBN_CHANGE
            }

            m.post(event{owner, wmControl, item.ID | spbnEndSpin << wordBits, item.Handle}) // SPBN_ENDSPIN

            return m.Run()
        }

        if item.Class == wcButton {
            if item.Style & bsNoPointerFocus == 0 {
                m.focus = item.Handle
            }

            if !item.pushButton() {
                m.updateCheck(item, items)
                m.post(event{owner, wmControl, item.ID | bnClicked << wordBits, item.Handle})
            } else if item.Style & bsHelp != 0 {
                m.post(event{client, wmHelp, item.ID, cmdSrcPushButton})
            } else {
                m.post(event{owner, command, item.ID, cmdSrcPushButton})
            }

            return m.Run()
        }

        target = item.Handle
        x -= item.X
        y -= item.Y

        break
    }

    m.pointer = pair{x, y}
    pt := x | y << wordBits

    flags := m.dragModifiers << wordBits

    m.post(event{target, wmButton1Down, pt, flags})
    m.post(event{target, queuedButtonUp, pt, flags})
    m.post(event{target, wmButton1Click, pt, flags})

    if m.hasCaret {
        m.repaintClient()
    }

    return m.Run()
}
