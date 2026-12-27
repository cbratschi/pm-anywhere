package pm

import "golang.org/x/text/encoding/charmap"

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

// Key sends a character or PM virtual key to the focused window. An unbound
// F1 key requests WM_HELP from the active dialog or application frame.
// Use zero for an absent character or key. Modifiers are KC_SHIFT (8),
// KC_CTRL (16) and KC_ALT (32). Unrepresentable characters are ignored.
func (m *Machine) Key(ch rune, vk, modifiers int) error {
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
        state.scan, state.keyModifiers = 0, 0
    }()

    flags, code := modifiers & keyModifiers, 0

    if ch > 0 {
        b, ok := charmap.CodePage850.EncodeRune(ch)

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

    if m.Modal() && (vk == vkEsc || vk == vkNewline || vk == vkEnter) {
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
        m.post(event{m.focus, wmChar, flags | 1 << wordBits, code | vk << wordBits})

        if m.hasCaret {
            m.repaintClient()
        }
    }

    return m.Run()
}

// Accelerator resolves the active frame's packed ACCELTABLE. The host can
// use the command ID to prepare a virtual picker before dispatch.
func (p *Presentation) Accelerator(code, vk, flags int) (int, bool) {
    table := p.tables[p.accels[p.frameHWND]]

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

// PressButton starts tracking a dialog press in top-left client coordinates.
// Negative coordinates cancel tracking. The result reports a bevel change.
func (m *Machine) PressButton(x, y int) bool {
    before := m.pressed

    m.trackingButton = x >= 0 && y >= 0
    m.buttonOrigin = m.pushButtonAt(x, y)
    m.pressed = m.buttonOrigin
    m.sliderDrag = 0

    if m.trackingButton && m.buttonOrigin == 0 {
        row := m.sizes[m.clientHWND][1] - 1 - y

        for _, item := range m.dialogItems {
            if item.Class == wcSlider && item.Style & (wsVisible | slsReadOnly) == wsVisible &&
                !m.Disabled[item.Handle] && x >= item.X && x < item.X + item.W &&
                row >= item.Y && row < item.Y + item.H {
                m.sliderDrag = item.Handle

                break
            }
        }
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

    if m.pushButtonAt(x, y) == m.buttonOrigin {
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

    origin := m.buttonOrigin

    m.PressButton(-1, -1)

    return origin == m.pushButtonAt(x, y)
}

// pushButtonAt returns the enabled push button at a top-left client position
// on the dialog or its active notebook page. Zero means no button was hit.
func (m *Machine) pushButtonAt(x, y int) int {
    if x < 0 || y < 0 {
        return 0
    }

    y = m.sizes[m.clientHWND][1] - 1 - y
    items := m.dialogItems

    for _, item := range m.dialogItems {
        if book := m.books[item.Handle]; book != nil {
            _, page := m.bookLayout(item, book)
            items = append(items[:len(items):len(items)], page...)
        }
    }

    for _, item := range items {
        if item.Class == wcButton && item.Style & buttonKindMask == bsPushButton &&
            item.Style & wsVisible != 0 &&
            !m.Disabled[item.Handle] && x >= item.X && y >= item.Y &&
            x < item.X + item.W && y < item.Y + item.H {
            return item.Handle
        }
    }

    return 0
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
    if m.sliderDrag != 0 {
        item, ok := m.activeDialogItem(m.sliderDrag)

        m.PressButton(-1, -1)

        if ok {
            _, err := m.moveSlider(item, x, y, false)

            return err
        }

        return nil
    }

    if !m.releaseButton(x, y) {
        return nil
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

        if item.Class == wcComboBox && y < item.Y + item.H - 22 {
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

            if view.attributes & 0x40 != 0 {
                return m.clickTree(item.Handle, view, x - item.X, item.Y + item.H - 1 - y)
            }
        }

        if item.Class == wcSlider {
            _, err := m.moveSlider(item, x, s[1] - 1 - y, false)

            return err
        }

        if item.Class == wcValueSet {
            return m.selectCell(m.controls[item.Handle], item, x - item.X, item.Y + item.H - 1 - y)
        }

        if spin := m.spins[item.Handle]; spin != nil {
            step := 1

            height := m.spinHeight(item)
            row := item.Y + height - 1 - y

            if row < 0 {
                continue
            }

            if x >= item.X + item.W - 17 {
                if (x - item.X - item.W + 17) * height + row * 16 >= 16 * height {
                    step = -1
                }
            } else if row >= height / 2 {
                step = -1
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
            if item.Style & buttonKindMask != bsPushButton {
                if item.Style & buttonKindMask == bsAutoCheckbox {
                    m.checks[item.Handle] ^= 1
                }

                if item.Style & buttonKindMask == bsAutoRadioButton {
                    for _, radio := range items {
                        if radio.Class == wcButton &&
                            radio.Style & buttonKindMask == bsAutoRadioButton &&
                            m.parents[radio.Handle] == owner {
                            m.checks[radio.Handle] = 0
                        }
                    }

                    m.checks[item.Handle] = 1
                }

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

    m.post(event{target, wmButton1Down, pt, 0})
    m.post(event{target, queuedButtonUp, pt, 0})
    m.post(event{target, wmButton1Click, pt, 0})

    if m.hasCaret {
        m.repaintClient()
    }

    return m.Run()
}
