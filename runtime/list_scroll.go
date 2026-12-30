package pm

// listInset is the horizontal margin between a text item and the inside
// of its list box. The text and the horizontal range use the same margin.
const listInset = 2

// listBarHeight reserves space for LS_HORZSCROLL while keeping the list
// interior nonempty in a control that is still being laid out.
func (c *standardControl) listBarHeight(height int) int {
    if c == nil || !c.horizontalList() {
        return 0
    }

    return min(listHorizontalHeight, max(0, height - 2 * listRim - 1))
}

// listWidth measures ordinary rows in the list's current font. A width
// supplied by LM_SETITEMWIDTH takes precedence over the string extents.
func (p *Presentation) listWidth(c *standardControl) int {
    if c.port.width > 0 {
        return c.port.width
    }

    metrics := p.face(c.Handle).Metrics()
    widest := 0

    for _, text := range c.items {
        widest = max(widest, metrics.Width(text))

        if widest >= maxSurfaceAxis {
            return maxSurfaceAxis
        }
    }

    return min(maxSurfaceAxis, widest + 2 * listInset)
}

// listBar returns the same LS_HORZSCROLL strip for painting and hit tests.
// The strip extends two pels under the vertical bar's left bevel, as in
// the Warp 4 Open dialog. Only the interior width determines text travel.
func (p *Presentation) listBar(item dialogItem, height int) scrollTarget {
    c := p.controls[item.Handle]
    strip := c.listBarHeight(item.H)

    if strip == 0 || item.Style & wsVisible == 0 || item.W <= ChoiceBarWidth + 2 * listRim {
        return scrollTarget{}
    }

    box := ControlBox{
        X: item.X + listEdge,
        Y: height - item.Y - strip - listEdge,
        W: item.W - ChoiceBarWidth,
        H: strip,
    }
    visible := box.W - 2 * listRim
    total := p.listWidth(c)
    last := max(0, total - visible)
    c.port.left = min(c.port.left, last)
    state := scrollbar{
        position: c.port.left,
        last:     last,
        visible:  visible,
        total:    total,
    }

    return p.controlBar(item.Handle, wmHScroll, box, state)
}

// PanList moves the addressed LS_HORZSCROLL list by signed logical pels.
// Positive deltas move the thumb right. The scrollbar clamps the position
// and sends LN_SCROLL only for actual movement.
func (m *Machine) PanList(handle, delta int) error {
    c := m.controls[handle]

    if c == nil || !c.horizontalList() || m.windows.inputDisabled ||
        !m.visibleField(c) || m.windowDisabled(handle) {
        return nil
    }

    item, ok := m.activeDialogItem(handle)

    if !ok {
        return nil
    }

    target := m.listBar(item, m.scrollBaseline(handle))
    position := target.bar.position + min(target.bar.last, max(-target.bar.last, delta))

    return m.scrollList(target, scrollPosition, position)
}

// scrollList moves a list in pels without changing its selected items.
// PM Reference, Volume II, LN_SCROLL applies to horizontal scrolling only.
func (m *Machine) scrollList(target scrollTarget, code, position int) error {
    c := m.controls[target.handle]
    bar := target.bar

    if c == nil || !c.horizontalList() || bar.length == 0 {
        return nil
    }

    step := max(1, m.face(c.Handle).Metrics().Average)
    position = bar.destination(code, position, step)

    if position == bar.position {
        return nil
    }

    c.port.left = position

    m.paintSerial++

    if c.owner != nullHandle {
        m.postControl(event{c.owner, wmControl, c.ID & wordMask | lnScroll << wordBits, c.Handle})

        return m.Run()
    }

    return nil
}
