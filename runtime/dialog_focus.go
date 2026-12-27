package pm

// dialogStops walks the visible dialog in PM creation order. A program can
// nest an entire button row under a tab-stop static or a notebook page.
// Only the active page participates, and static frames never receive a caret.
func (p *Presentation) dialogStops() []dialogItem {
    var stops []dialogItem

    for _, item := range p.dialogItems {
        if !p.dialogEnabled(item) {
            continue
        }

        if item.tabStop() {
            stops = append(stops, item)
        }

        if book := p.books[item.Handle]; book != nil {
            _, page := p.bookLayout(item, book)

            for _, control := range page {
                if control.tabStop() && p.dialogEnabled(control) {
                    stops = append(stops, control)
                }
            }
        }
    }

    return stops
}

// tabStop recognizes keyboard controls. A separately grouped push button
// can be the sole control of a nested group without repeating WS_TABSTOP.
func (item dialogItem) tabStop() bool {
    switch item.Class {
        case wcButton:
            return item.Style & wsTabStop != 0 ||
                item.Style & (wsGroup | buttonKindMask) == wsGroup | bsPushButton

        case wcComboBox, wcEntryField, wcListBox, wcMLE, wcSpinButton,
            wcSlider, wcContainer, wcValueSet, wcNotebook, wcScrollbar:
            return item.Style & wsTabStop != 0
    }

    return false
}

// dialogEnabled skips invisible controls and descendants of disabled panels.
// A template can supply the style directly without a separate QWL_STYLE slot.
func (p *Presentation) dialogEnabled(item dialogItem) bool {
    if item.Style & wsVisible == 0 || item.W <= 0 || item.H <= 0 {
        return false
    }

    h := item.Handle

    for range maxWindowDepth {
        if h == nullHandle || h == p.clientHWND {
            return true
        }

        if p.Disabled[h] || p.destroying[h] {
            return false
        }

        if style, ok := p.values[pair{h, qwlStyle}]; ok && style & wsVisible == 0 {
            return false
        }

        h = p.parents[h]
    }

    return false
}

// TabDialog advances through enabled PM tab stops, wrapping at either end.
// A host editor supplies its handle even if the text did not change. A zero
// handle continues from the PM focus. Ignore events from a suspended owner.
// A help viewer keeps Tab and Enter together on the document's link chain.
func (m *Machine) TabDialog(from int, reverse bool) error {
    if m.windows.inputDisabled || !m.FixedDialog() {
        return nil
    }

    if from != nullHandle && !m.isDescendant(from, m.clientHWND) {
        return nil
    }

    if m.modal != nil && m.modal.handlesTab {
        const singleKey = 1 << wordBits // WM_CHAR repeat count in the third byte.

        flags := kcVirtualKey | singleKey

        if reverse {
            flags |= kcShift
        }

        m.focus = m.clientHWND

        m.post(event{m.focus, wmChar, flags, vkTab << wordBits})

        return m.Run()
    }

    stops := m.dialogStops()

    if len(stops) == 0 {
        return nil
    }

    if from == nullHandle {
        from = m.controlTarget(m.focus)
    }

    next := 0

    if reverse {
        next = len(stops) - 1
    }

    for i, item := range stops {
        if item.Handle == from {
            if reverse {
                next = (i + len(stops) - 1) % len(stops)
            } else {
                next = (i + 1) % len(stops)
            }

            break
        }
    }

    target := stops[next].Handle

    if m.focus == target {
        return nil
    }

    if m.spins[m.focus] != nil {
        m.notifySpin(m.focus, spbnKillFocus)
    }

    m.focus = target

    if m.spins[target] != nil {
        m.notifySpin(target, spbnSetFocus)
    }

    return m.Run()
}

// focusedButton finds the focused button on the active page before Enter
// falls back to the dialog's default command. Space can also toggle checks.
func (m *Machine) focusedButton(vk int) (bool, error) {
    if vk != vkSpace && vk != vkEnter && vk != vkNewline {
        return false, nil
    }

    for _, item := range m.dialogStops() {
        if item.Handle == m.focus && item.Class == wcButton &&
            (vk == vkSpace || item.Style & buttonKindMask == bsPushButton) {
            return true, m.clickClient(item.X + item.W / 2, m.sizes[m.clientHWND][1] - item.Y - item.H / 2)
        }
    }

    return false, nil
}

// focusRect draws a one-pel dotted outline inside the focused control.
// A push button keeps the outside BS_DEFAULT outline and raised edge intact.
func (v *ClientView) focusRect(item dialogItem) {
    const (
        buttonInset = 4 // Outer stroke, both bevels and a clear pel.
        inset       = 1 // Inside the boundary of a flat control.
        line        = 1 // Logical PM pen width.
    )

    pad := inset

    if item.Class == wcButton && item.Style & buttonKindMask == bsPushButton {
        pad = buttonInset
    }

    x, y := item.X + pad, v.Height - item.Y - item.H + pad
    w, h := item.W - 2 * pad, item.H - 2 * pad

    if w <= line || h <= line {
        return
    }

    ink := pmColor(clrBlack)

    v.Marks = append(
        v.Marks,
        Mark{X: x, Y: y, W: w, H: line, RGB: ink, Dotted: true},
        Mark{X: x, Y: y + h - line, W: w, H: line, RGB: ink, Dotted: true},
        Mark{X: x, Y: y, W: line, H: h, RGB: ink, Dotted: true},
        Mark{X: x + w - line, Y: y, W: line, H: h, RGB: ink, Dotted: true},
    )
}
