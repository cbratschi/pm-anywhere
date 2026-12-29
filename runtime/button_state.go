package pm

// buttonHighlighted combines the button's explicit BM_SETHILITE state
// with the temporary depressed appearance during pointer tracking.
func (p *Presentation) buttonHighlighted(h int) bool {
    c := p.controls[h]

    return h != nullHandle && (p.pressed == h || c != nil && c.highlighted)
}

// buttonState packs USERBUTTON.fsState from the same values used when
// painting a stock button. The low byte contains the check state.
func (p *Presentation) buttonState(h int) int {
    state := p.checks[h]

    if p.windowDisabled(h) {
        state |= bdsDisabled
    }

    if p.buttonHighlighted(h) {
        state |= bdsHilited
    }

    if p.values[pair{h, qwlStyle}] & bsDefault != 0 {
        state |= bdsDefault
    }

    return state
}

// setButtonState applies a WC_BUTTON request and returns the old check
// or highlight state. BM_SETDEFAULT instead reports whether the style
// supports a default indicator. BS_USERBUTTON owners receive BN_PAINT
// synchronously so their callback sees both sides of the transition.
func (m *Machine) setButtonState(c *standardControl, msg, value int) int {
    h := c.Handle
    old := m.buttonState(h)
    result := pmFalse

    switch msg {
        case bmSetHilite:
            result = guestBool(old & bdsHilited != 0)
            c.highlighted = value != pmFalse

            if !c.highlighted && m.pressed == h {
                m.pressed = nullHandle
            }

        case bmSetDefault:
            if !c.pushButton() {
                return pmFalse
            }

            var style int

            if value != pmFalse {
                style = bsDefault
            }

            m.setWindowStyle(h, style, bsDefault)

            result = pmTrue

        case bmSetCheck:
            result = m.setButtonCheck(c.dialogItem, value)
    }

    if old != m.buttonState(h) {
        m.paintSerial++

        m.positionToolbarControl(h)
    }

    if m.userButton(h) {
        m.values[pair{h, buttonDrawState}] = old

        m.paintUserButton(h)
    }

    return result
}
