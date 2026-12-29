package pm

// multilineBars holds the standard PM strips attached to one WC_MLE.
// They share the editor handle and retain their own direction for capture.
type multilineBars struct {
    vertical, horizontal scrollTarget
}

// axis returns the requested bar or an empty target for an absent style.
func (bars multilineBars) axis(horizontal bool) scrollTarget {
    if horizontal {
        return bars.horizontal
    }

    return bars.vertical
}

// multilineBars computes the same ranges and rectangles for drawing,
// mouse tracking and wheel input. Vertical units are visual rows. The
// horizontal range uses PM pels for proportional fonts.
func (p *Presentation) multilineBars(item dialogItem, height int) multilineBars {
    h := item.Handle
    entry := p.entries[h]

    if item.Class != wcMLE || item.Style & wsVisible == 0 || item.Style & mlsScrollbars == 0 ||
        entry == nil || p.inlineEditor(h) {
        return multilineBars{}
    }

    rows := entry.multilinePage(item, p.face(h).Metrics())
    page := rows.page
    x, y := item.X, height - item.Y - item.H
    bars := multilineBars{}

    if page.Width < item.W {
        visible := max(1, (page.Height - 2 * mleInsetY) / page.RowHeight)
        rangeY := scrollbar{
            position: page.TopRow,
            last:     max(0, len(rows.starts) - visible),
            visible:  visible,
            total:    len(rows.starts),
        }
        box := ControlBox{
            X: x + page.Width,
            Y: y,
            W: item.W - page.Width,
            H: page.Height,
        }
        bars.vertical = p.controlBar(h, wmVScroll, box, rangeY)
    }

    if page.Height < item.H {
        visible := max(1, page.Width - 2 * mleInsetX)
        rangeX := scrollbar{
            position: page.Left,
            last:     max(0, page.TextWidth - visible),
            visible:  visible,
            total:    page.TextWidth,
        }

        if item.Style & mlsWordWrap != 0 {
            rangeX.last = 0
        }

        box := ControlBox{
            X: x,
            Y: y + page.Height,
            W: page.Width,
            H: item.H - page.Height,
        }
        bars.horizontal = p.controlBar(h, wmHScroll, box, rangeX)
    }

    return bars
}

// scrollMultiline moves a stock editor without changing its selection.
// Its owner receives one MLN_*SCROLL notification for each actual change.
func (m *Machine) scrollMultiline(target scrollTarget, code, position int) error {
    h := target.handle
    entry := m.entries[h]
    control := m.controls[h]
    bar := target.bar

    if entry == nil || entry.rows == nil || control == nil || bar.length == 0 {
        return nil
    }

    const oneRow = 1 // The vertical line command advances one visible row.

    step, notification := oneRow, mlnVScroll

    if target.message == wmHScroll {
        step, notification = max(1, entry.rows.metrics.Average), mlnHScroll
    }

    position = bar.destination(code, position, step)

    if position == bar.position {
        return nil
    }

    if target.message == wmHScroll {
        entry.left = position
    } else {
        entry.top = entry.rows.starts[position]
    }

    entry.reveal = false

    m.paintSerial++

    if control.owner != nullHandle {
        m.post(event{control.owner, wmControl, control.ID & wordMask | notification << wordBits, h})

        return m.Run()
    }

    return nil
}
