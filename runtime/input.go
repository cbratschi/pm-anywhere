package pm

import "image"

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

    //a focused desktop child handles its own keys, including Tab and Escape
    if m.popupWindow() != nullHandle {
        m.post(event{m.focus, wmChar, flags | singleKey, code | vk << wordBits})

        return m.Run()
    }

    //only the accelerator lookup uses the host scan code here
    key := event{m.focus, wmChar, flags | singleKey, code | vk << wordBits}

    if state.scan != noScanCode {
        key[2] |= kcScanCode | state.scan << scanShift
    }

    //a dialog's explicit accelerators take precedence over default Esc and Enter
    if m.FixedDialog() {
        table := m.tables[m.accels[m.clientHWND]]

        if msg, ok := m.translateAccelerator(m.clientHWND, table, key, m.queueEncoding()); ok {
            m.postAccelerator(msg, m.clientHWND)

            return m.Run()
        }
    }

    dialog := m.Modal() || m.standardDialogFrame() && m.FixedDialog()
    activation := dialogActivation(flags, key[3])

    //give the focused guest procedure the key before default handling.
    //Runtime dialogs and in-place editors handle their own activation
    guestKey := activation && (m.modal == nil || m.modal.system == nil) &&
        (m.entryFocus() || m.books[m.focus] != nil ||
            m.modal != nil && m.focus != nullHandle && !m.inlineEditor(m.focus))

    if flags & (kcCtrl | kcAlt) == 0 && (m.FixedDialog() || len(m.clientItems()) != 0) {
        if vk == vkTab || vk == vkBackTab {
            return m.TabDialog(nullHandle, vk == vkBackTab || flags & kcShift != 0)
        }

        if handled, err := m.radioKey(vk); handled {
            return err
        }

        if !guestKey {
            if handled, err := m.focusedButton(vk); handled {
                return err
            }
        }

        if (vk == vkNewline || vk == vkEnter) && m.systemClasses[m.focus] == wcListBox &&
            m.fieldControl(m.focus) != nil {
            return m.activateList(m.focus, litNone)
        }
    }

    if dialog && !guestKey && activation {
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

        for _, item := range m.clientItems() {
            if item.pushButton() && item.Style & bsDefault != 0 && m.dialogEnabled(item) {
                m.postControl(m.pushNotification(item, false))

                return m.Run()
            }
        }
    }

    if msg, ok := m.keyAccelerator(key, m.queueEncoding()); ok {
        m.postAccelerator(msg, m.commandTarget())
    } else if vk == vkF1 && flags & keyModifiers == 0 && (m.modal == nil || m.modal.system == nil) &&
        m.queryHelp(m.commandTarget()) != 0 {
        m.post(event{m.commandTarget(), wmHelp, 0, cmdSrcAccelerator})
    } else {
        msg := event{m.focus, wmChar, flags | singleKey, code | vk << wordBits}

        if m.VideoInput() && state.scan != noScanCode {
            msg = m.videoPress(msg, state.scan)
        }

        m.postCharacter(msg)
    }

    return m.Run()
}

// postCharacter sends a key to the focused window's queue. WinSetFocus
// explicitly routes WM_CHAR to the active queue when focus is NULLHANDLE.
// Keep that target empty so the queue can process the message without
// selecting a replacement control on the guest's behalf.
func (m *Machine) postCharacter(msg event) {
    if msg[0] != nullHandle {
        m.post(msg)

        return
    }

    active := m.winQueryActiveWindow(params{})

    m.messageFrame(active).enqueue(msg, m.pointer)
}

// Accelerator checks the dialog client's ACCELTABLE before the frame and
// queue tables. The host can use an enabled WM_COMMAND ID to prepare a
// virtual picker before dispatch. Character codes use the default guest page.
func (p *Presentation) Accelerator(code, vk, flags int) (int, bool) {
    if code != noCharacter {
        flags |= kcChar
    }

    if vk != noVirtualKey {
        flags |= kcVirtualKey
    }

    key := event{p.focus, wmChar, flags | singleKey, code | vk << wordBits}
    msg, found := p.keyAccelerator(key, guestCodePage)

    return msg[2], found && msg[1] == command
}

// wholeButton identifies an undivided face. Split controls use a spin
// direction or a scroll command to distinguish their active parts.
const wholeButton = 0

// clearPress releases button and slider tracking without delivering a click.
func (p *Presentation) clearPress() {
    previous := p.pressed

    p.trackingButton = false
    p.buttonOrigin = nullHandle
    p.buttonTool = nullHandle
    p.pressed = nullHandle
    p.pressPart = wholeButton
    p.sliderDrag = nullHandle

    if previous != nullHandle {
        p.positionToolbarControl(previous)
    }
}

// pressedPart retains the pressed appearance of a push button or a
// separate control part. A choice button tracks its own identity until
// release while its indicator continues to display the current check state.
func (p *Presentation) pressedPart() int {
    h := p.buttonOrigin

    if c := p.controls[h]; c != nil && c.Class == wcButton && !c.pushButton() {
        return nullHandle
    }

    return h
}

// clientPress remembers the preceding primary press across host interpreters.
// A host double-click can span an intervening press in a different PM window.
type clientPress struct {
    client int
    button int  // NULLHANDLE for an area outside a stock button.
    at     pair // Desktop position in PM pels at button down.
    paired bool // The host must still recognize the double-click interval.
}

// recordClientPress checks the second press against the same PM surface and
// the desktop double-click rectangle (PM3, WM_BUTTON1DBLCLK). A click in
// an owned window interrupts the sequence even if the host saved its owner.
func (m *Machine) recordClientPress() {
    last := m.clientPress
    current := clientPress{
        client: m.clientHWND,
        button: m.buttonOrigin,
        at:     m.pointer,
    }

    if last.client != nullHandle && last.client == current.client && last.button == current.button {
        dx := current.at[0] - last.at[0]
        dy := current.at[1] - last.at[1]
        width := m.winQuerySysValue(params{hwndDesktop, svCxDblClk})
        height := m.winQuerySysValue(params{hwndDesktop, svCyDblClk})

        //the first point is at the center of the system rectangle
        current.paired = max(dx, -dx) * 2 <= width && max(dy, -dy) * 2 <= height
    }

    m.clientPress = current
}

// PressButton starts tracking a dialog or form press in top-left client coordinates.
// Negative coordinates cancel tracking. The result reports a bevel change.
func (m *Machine) PressButton(x, y int) bool {
    before, part := m.pressed, m.pressPart

    m.clearPress()

    if x < 0 || y < 0 {
        m.clientPress = clientPress{}

        return before != nullHandle
    }

    m.clientPoint(x, y)

    m.trackingButton = true
    m.buttonOrigin, m.pressPart = m.buttonAt(x, y)
    m.pressed = m.pressedPart()

    m.recordClientPress()

    if m.buttonOrigin == nullHandle {
        m.sliderDrag = m.sliderAt(m.clientHWND, m.clientItems(), x, y)
    }

    return before != m.pressed || part != m.pressPart
}

// TrackButton updates the bevel while the pointer moves in client coordinates.
// Only the original button can appear pressed. It reports a visual change.
func (m *Machine) TrackButton(x, y int) bool {
    if m.buttonOrigin == 0 {
        return false
    }

    before := m.pressed
    surface := m.buttonTool

    if surface == nullHandle {
        surface = m.clientHWND
    }

    m.surfacePoint(surface, x, y)

    m.pressed = nullHandle

    handle, part := m.buttonAt(x, y)

    if handle == m.buttonOrigin && part == m.pressPart {
        m.pressed = m.pressedPart()
    }

    return before != m.pressed
}

// releaseButton ends a captured press and permits a click only on the original
// button. Direct clicks and clicks entirely outside buttons remain valid.
func (m *Machine) releaseButton(x, y int) bool {
    if !m.trackingButton {
        return true
    }

    origin, part := m.buttonOrigin, m.pressPart
    target, current := m.buttonAt(x, y)

    m.clearPress()

    return origin == target && part == current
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

// controlHit reports whether a visible control accepts a PM client point.
// Only a closed drop-down reserves part of its template for a hidden list.
func (p *Presentation) controlHit(item dialogItem, x, y int) bool {
    if item.Style & wsVisible == 0 || item.Class == wcNotebook ||
        item.Class == wcStatic && transparentStatic(item.Style) ||
        x < item.X || y < item.Y || x >= item.X + item.W || y >= item.Y + item.H {
        return false
    }

    return image.Pt(x, y).In(p.controlArea(item))
}

// tabHit uses the same outline for pointer interception and selection.
func (p *Presentation) tabHit(item dialogItem, tab bookTab, x, y int) bool {
    height := 0

    if p.tabbed(item) {
        height = tab.h
    }

    return tab.hit(x, y, height, item.Style & bksMajorTabBottom != 0)
}

// overControl tests the current client controls before an owner-drawn
// surface can claim the pointer. Disabled controls still intercept clicks.
func (m *Machine) overControl(x, y int) bool {
    row := m.sizes[m.clientHWND][1] - 1 - y

    item, _ := m.pickControl(m.clientHWND, m.clientItems(), x, row)

    return item.Handle != nullHandle
}

// buttonAt resolves a button, notebook tab, spin half or scrollbar
// part at a top-left client position on the active form, tool or dialog.
func (m *Machine) buttonAt(x, y int) (int, int) {
    if x < 0 || y < 0 {
        return nullHandle, wholeButton
    }

    client := m.clientHWND
    items := m.clientItems()

    if m.buttonTool != nullHandle {
        if !m.controlSurface(m.buttonTool) {
            return nullHandle, wholeButton
        }

        client = m.buttonTool
        items = m.surfaceControls(client)
    }

    height := m.sizes[client][1]
    row := height - 1 - y
    item, tab := m.pickControl(client, items, x, row)

    if item.Handle == nullHandle || m.windowDisabled(item.Handle) {
        return nullHandle, wholeButton
    }

    if item.Class == wcNotebook {
        //separate tab, arrow and fold targets even when they open the same page
        const partStride = maxBookPages + 1 // Page IDs and the back arrow with ID zero.

        return item.Handle, int(tab.part) * partStride + tab.page
    }

    if item.Class == wcButton {
        return item.Handle, wholeButton
    }

    if target := m.controlScroll(item, height); target.handle != nullHandle {
        return item.Handle, target.bar.part(target.local(x, y))
    }

    if item.Class == wcSpinButton {
        if step := m.spinDirection(item, x, row); step != spinIdle {
            return item.Handle, step
        }
    }

    return nullHandle, wholeButton
}

// queuedButtonUp reserves a host-only event outside the unsigned PM message
// range. A guest can capture the mouse while processing the preceding press.
const queuedButtonUp = -1

// eventAt resolves a pending physical release in the current capture
// window's coordinates. Leave the queue intact for WinPeekMsg and keep the
// original destination of messages explicitly posted by the application.
func (m *Presentation) eventAt(index int) event {
    msg := m.queue[index].event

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

    //capture redirects the release without a hit query on the new window
    msg[3] &^= wordMask

    return msg
}

// clickClient maps the host position into the guest window and preserves
// the application's hit testing in subclassed controls.
func (m *Machine) clickClient(x, y int) error {
    if m.buttonTool != nullHandle {
        m.clearPress()

        return nil
    }

    m.clientPoint(x, y)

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

    if m.documentPane() != nullHandle || m.hasClientPanes() && !m.InBrowser() {
        target, point, hit, err := m.dialogSurface(x, y)

        if err != nil {
            return err
        }

        if target != nullHandle {
            return m.clickWindow(target, point, hit, m.dragModifiers)
        }
    }

    return m.clickControls(m.clientHWND, m.clientItems(), x, y)
}

// clickControls dispatches a client-relative click without switching the
// machine's main document, including when a tool window owns the controls.
// A BS_HELP button sends WM_HELP to the dialog before default processing.
func (m *Machine) clickControls(client int, items []dialogItem, x, y int) error {
    s := m.sizes[client]
    y = s[1] - 1 - y

    if x < 0 || y < 0 || y >= s[1] {
        return nil
    }

    target := client
    item, tab := m.pickControl(client, items, x, y)

    if item.Handle != nullHandle {
        if m.windowDisabled(item.Handle) {
            return nil
        }

        if frame := m.containingFrame(item.Handle); frame != nullHandle {
            if frame == item.Handle {
                m.clickChildFrame(item, x - item.X, y - item.Y)

                return m.Run()
            }

            m.activateChildFrame(frame)
        }

        if book := m.books[item.Handle]; book != nil {
            if tab.part == scrollTabs {
                book.first = tab.section

                return nil
            }

            if tab.part == majorTab {
                m.inputFocus = item.Handle
            }

            m.post(event{item.Handle, bkmTurnToPage, tab.page})

            return m.Run()
        }

        owner := m.controlOwner(item.Handle)

        if item.Class == wcContainer && m.containers[item.Handle] != nil {
            view := m.containers[item.Handle]

            row := item.Y + item.H - 1 - y

            if view.attributes & cvTree != 0 {
                return m.clickTree(item.Handle, view, x - item.X, row)
            }

            return m.clickRecord(item, view, row)
        }

        if bar := m.controlScroll(item, s[1]); bar.handle != nullHandle {
            _, err := m.activateScroll(bar, x, s[1] - 1 - y, false)

            return err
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

            m.inputFocus = item.Handle

            notification := spbnUpArrow // SPBN_UPARROW

            if step < 0 {
                notification = spbnDownArrow // SPBN_DOWNARROW
            }

            m.postControl(event{owner, wmControl, item.ID | notification << wordBits, item.Handle})

            if m.spinMessage(item.Handle, spin, spbmSetCurrentValue, spin.index + step, 0) != 0 {
                m.postControl(event{owner, wmControl, item.ID | spbnChange << wordBits, item.Handle}) // SPBN_CHANGE
            }

            m.postControl(event{owner, wmControl, item.ID | spbnEndSpin << wordBits, item.Handle}) // SPBN_ENDSPIN

            return m.Run()
        }

        if item.Class == wcButton {
            if item.Style & bsNoPointerFocus == 0 {
                m.inputFocus = item.Handle
            }

            if !item.pushButton() {
                m.postControl(m.choiceNotification(item))
            } else {
                m.postControl(m.pushNotification(item, true))
            }

            return m.Run()
        }

        target = item.Handle
        x -= item.X
        y -= item.Y
    }

    if target == client && x >= s[0] {
        return nil
    }

    pt := x | y << wordBits
    hit, accepted, err := m.directButtonHit(target, pt)

    if err != nil || !accepted {
        return err
    }

    return m.clickWindow(target, pt, hit, m.dragModifiers)
}

// mouseParams packs the hit-test result and keyboard flags into the
// two USHORT fields of MPARAM2 for a physical PM pointing-device event.
func mouseParams(hit, modifiers int) int {
    return hit & wordMask | (modifiers & keyModifiers) << wordBits
}

// clickWindow posts the same physical click to application-owned surfaces
// in clients, dialogs and frame siblings. Resolve capture after the down.
func (m *Machine) clickWindow(target, pt, hit, modifiers int) error {
    if target == nullHandle {
        return nil
    }

    //A PGL document can show itself without explicitly claiming PM focus.
    //An actual click on its live rendered client requests focus before the
    //mouse messages. Keep intentional NULLHANDLE keyboard queues unchanged.
    if m.focus == nullHandle && m.opengl.front[target] != nil &&
        m.liveWindow(target) && !m.windowDisabled(target) {
        m.inputFocus = target
    }

    origin := m.origin(target)
    flags := mouseParams(hit, modifiers)
    m.pointer = pair{origin[0] + int(int16(pt)), origin[1] + int(int16(pt >> wordBits))}

    m.post(event{target, wmButton1Down, pt, flags})
    m.post(event{target, queuedButtonUp, pt, flags})
    m.post(event{target, wmButton1Click, pt, flags})

    return m.Run()
}
