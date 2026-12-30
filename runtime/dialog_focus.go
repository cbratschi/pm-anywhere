package pm

// dialogStops walks the visible dialog in PM creation order. A program can
// nest an entire button row under a tab-stop static or a notebook page.
// Only the active page participates, and static frames never receive a caret.
func (p *Presentation) dialogStops(items []dialogItem) []dialogItem {
    var stops []dialogItem

    radios := make(map[int]int)

    for _, item := range items {
        if !p.dialogEnabled(item) {
            continue
        }

        if p.tabStop(item, radios) {
            stops = append(stops, item)
        }

        if book := p.books[item.Handle]; book != nil {
            _, page := p.bookLayout(item, book)

            for _, control := range page {
                if p.tabStop(control, radios) && p.dialogEnabled(control) {
                    stops = append(stops, control)
                }
            }
        }
    }

    return stops
}

// tabStop recognizes keyboard controls. A separately grouped push button
// can be the sole control of a nested group without repeating WS_TABSTOP.
func (p *Presentation) tabStop(item dialogItem, radios map[int]int) bool {
    switch item.Class {
        case wcButton:
            if item.radioButton() {
                return p.radioTabStop(item.Handle, p.focus, radios) == item.Handle
            }

            return item.Style & wsTabStop != 0 || item.Style & wsGroup != 0 && item.pushButton()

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
            return !p.windowDisabled(h)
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
    if m.windows.inputDisabled {
        return nil
    }

    if from != nullHandle && !m.isDescendant(from, m.clientHWND) {
        if _, strip := m.toolbarPosition(from); strip == nullHandle {
            return nil
        }
    }

    if m.viewer != nil || m.modal != nil && m.modal.handlesTab {
        flags := kcVirtualKey | singleKey

        if reverse {
            flags |= kcShift
        }

        m.focus = m.clientHWND

        m.post(event{m.focus, wmChar, flags, vkTab << wordBits})

        return m.Run()
    }

    if from == nullHandle {
        from = m.focus
    }

    from = m.controlTarget(from)
    stops := m.dialogStops(m.focusItems(from))

    if len(stops) == 0 {
        return nil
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

    m.inputFocus = target

    if stops[next].radioButton() {
        m.radioFocus(stops[next], false)
    }

    return m.Run()
}

// focusedButton finds the focused button on the active page before Enter
// falls back to the dialog's default command. Space can also toggle checks.
func (m *Machine) focusedButton(vk int) (bool, error) {
    if vk != vkSpace && vk != vkEnter && vk != vkNewline {
        return false, nil
    }

    item, ok := m.activeDialogItem(m.focus)

    if !ok || item.Class != wcButton || !m.dialogEnabled(item) {
        return false, nil
    }

    if item.pushButton() {
        m.postControl(m.pushNotification(item, false))
    } else if vk == vkSpace {
        m.postControl(m.choiceNotification(item))
    } else {
        return false, nil
    }

    return true, m.Run()
}

// focusRect draws a one-pel dotted outline inside the focused control.
// A push button keeps the BS_DEFAULT border. Checkboxes and radio buttons
// wrap just the painted text as in the Warp 4 System Confirmations notebook.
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

    ink := pmColor(clrBlack)

    if item.Class == wcButton && !item.pushButton() {
        const choiceFocus = 0xa0a0a0 // Dotted gray Warp 4 label cursor, distinct from the mnemonic.

        for _, run := range v.Runs {
            if run.Window != item.Handle || run.Text == "" {
                continue
            }

            //a short WC_BUTTON may have no room above or below its caption
            bottom := v.Height - item.Y

            x = max(run.Left() - line, item.X)
            y = max(run.Y - line, bottom - item.H)
            w = min(run.Left() + run.Width() + line, item.X + item.W) - x
            h = min(run.Y + run.Font.Metrics().Height() + line, bottom) - y
            ink = choiceFocus

            break
        }
    }

    v.dottedRect(x, y, w, h, ink)
}

// dottedRect traces a PM cursor within a logical top-left rectangle.
// Buttons and list rows share the same pen width and corner phase.
func (v *ClientView) dottedRect(x, y, w, h, ink int) {
    const line = 1 // Logical PM pen width.

    if w <= line || h <= line {
        return
    }

    //the four sides share a checkerboard phase, including the corners
    const period = 2 * line // One painted pel and one clear pel.

    right, bottom := x + w - line, y + h - line
    topGap := (x + y) & (period - 1)
    bottomGap := (x + bottom) & (period - 1)
    rightGap := (right + y) & (period - 1)

    v.Marks = append(
        v.Marks,
        Mark{X: x + topGap, Y: y, W: w - topGap, H: line, RGB: ink, Dotted: true},
        Mark{X: x + bottomGap, Y: bottom, W: w - bottomGap, H: line, RGB: ink, Dotted: true, anchorEnd: true},
        Mark{X: x, Y: y + topGap, W: line, H: h - topGap, RGB: ink, Dotted: true},
        Mark{X: right, Y: y + rightGap, W: line, H: h - rightGap, RGB: ink, Dotted: true, anchorEnd: true},
    )
}
