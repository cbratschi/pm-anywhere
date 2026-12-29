package pm

import (
    "image"
    "slices"
)

// recordAt returns the visible record under a top-down container point.
// Empty space, filtered records and detail headings have no RECORDCORE.
func (m *Machine) recordAt(item dialogItem, view *containerView, point image.Point) int {
    const craDisabled = 0x1000 // CRA_DISABLED in RECORDCORE.flRecordAttr.

    if view.attributes & cvTree != 0 {
        for _, row := range view.tree {
            if row.flags & craDisabled == 0 && (point.In(row.icon) || point.In(row.text)) {
                return row.address
            }
        }

        return nullPointer
    }

    height := m.face(item.Handle).Metrics().Height()
    first, pitch := view.rowLayout(height)

    if point.Y < first || pitch <= 0 {
        return nullPointer
    }

    row := (point.Y - first) / pitch

    if row >= len(view.rowRecords) || first + row * pitch + height > item.H ||
        view.rowFlags[row] & (craDisabled | craFiltered) != 0 {
        return nullPointer
    }

    return view.rowRecords[row]
}

// containerContext forwards WM_CONTEXTMENU to the owner as CN_CONTEXTMENU.
// MPARAM1 packs signed, bottom-up window coordinates. The record pointer
// remains valid for the duration of the synchronous WM_CONTROL callback.
func (m *Machine) containerContext(h, position int) int {
    const cnContextMenu = 119 // CN_CONTEXTMENU in PMSTDDLG.H.

    item, ok := m.activeDialogItem(h)
    view := m.containers[h]

    if !ok || view == nil {
        return unhandledMessage
    }

    point := image.Pt(int(int16(position)), item.H - 1 - int(int16(position >> wordBits)))

    m.notifyContainer(h, cnContextMenu, m.recordAt(item, view, point))

    return pmTrue
}

// clickRecord selects one visible text or detail row. CM_SETRECORDEMPHASIS
// updates the original record before its owner receives CN_EMPHASIS.
// It returns any error from dispatching the guest messages.
func (m *Machine) clickRecord(item dialogItem, view *containerView, y int) error {
    const emphasis = craSelected | craCursored

    record := m.recordAt(item, view, image.Point{Y: y})

    if record == nullPointer {
        return nil
    }

    m.inputFocus = item.Handle

    m.post(event{item.Handle, cmSetRecordEmphasis, record, emphasis << wordBits | pmTrue})

    return m.Run()
}

// clickTree routes a click through the container's own message queue.
// Expansion and cursor changes can cause a directory reload in the owner.
func (m *Machine) clickTree(h int, c *containerView, x, y int) error {
    point := image.Pt(x, y)

    for _, row := range c.tree {
        if !point.In(row.line) {
            continue
        }

        if row.children && x < row.line.Min.X + max(11, c.treeSize[0]) + 2 {
            message := cmExpandTree

            if row.flags & 0x80 != 0 {
                message = cmCollapseTree
            }

            m.post(event{h, message, row.address})

            return m.Run()
        }

        if !point.In(row.icon) && !point.In(row.text) || row.flags & 0x1000 != 0 {
            return nil
        }

        m.inputFocus = h

        m.post(event{h, cmSetRecordEmphasis, row.address, 5 << wordBits | 1})

        return m.Run()
    }

    return nil
}

// activeDialogItem returns a live control's ID and guest bounds. It uses
// the same client coordinates as painting, including the active notebook page.
func (p *Presentation) activeDialogItem(h int) (dialogItem, bool) {
    if p.destroying[h] {
        return dialogItem{}, false
    }

    for _, item := range p.focusItems(h) {
        if item.Handle == h {
            return item, true
        }

        if book := p.books[item.Handle]; book != nil && item.Style & wsVisible != 0 {
            _, page := p.bookLayout(item, book)

            for _, child := range page {
                if child.Handle == h {
                    return child, true
                }
            }
        }
    }

    return dialogItem{}, false
}

// notifyContainer sends WM_CONTROL synchronously, while the record and
// optional notification structure are valid for the guest callback.
func (m *Machine) notifyContainer(h, code, data int) {
    item, ok := m.activeDialogItem(h)

    if !ok {
        return
    }

    owner := m.controlOwner(h)

    m.send(owner, wmControl, item.ID & wordMask | code << wordBits, data)
}

// expandRecord changes the node state before notifying the owner. An
// application may add or delete child records during the notification.
func (m *Machine) expandRecord(h int, c *containerView, record int, expand bool) int {
    if c.attributes & 0x40 == 0 || !slices.Contains(c.records, record) {
        return 0
    }

    attrs := m.word(record + 4)
    code, flag := 116, 0x100

    if expand {
        code, flag = 117, 0x80
    }

    if attrs & flag == 0 {
        m.words(record + 4, attrs &^ 0x180 | flag)

        c.dirty = true

        m.notifyContainer(h, code, record)
    }

    return 1
}

// setRecordEmphasis maintains a single cursor and honors single-selection
// containers. Only changed flags appear in a CN_EMPHASIS notification.
func (m *Machine) setRecordEmphasis(h int, c *containerView, record, options int) int {
    if !slices.Contains(c.records, record) {
        return 0
    }

    mask := options >> 16
    old := m.word(record + 4)
    next := old &^ mask

    if options & wordMask != 0 {
        next |= mask
        exclusive := mask & 4

        if m.values[pair{h, qwlStyle}] & 6 == 4 {
            exclusive |= mask & 1
        }

        if exclusive != 0 {
            for _, previous := range c.records {
                if previous != record {
                    flags := m.word(previous + 4)

                    if flags & exclusive != 0 {
                        m.words(previous + 4, flags &^ exclusive)

                        c.dirty = true
                    }
                }
            }
        }
    }

    if next != old {
        c.dirty = true
        ptr := frameSWP + frameScratchSize + notificationStride * m.depth

        const cnEmphasis = 108 // CN_EMPHASIS

        m.words(record + recordFlagsOffset, next)

        for i, address := range c.rowRecords {
            c.rowFlags[i] = m.word(address + recordFlagsOffset)
        }

        m.words(ptr, h, record, next ^ old)
        m.notifyContainer(h, cnEmphasis, ptr)
    }

    return 1
}

// queryRecordRect writes the visible node's icon or text extent in PM
// coordinates. Hidden records leave the caller's rectangle untouched.
func (m *Machine) queryRecordRect(h int, c *containerView, out, query int) int {
    if out == 0 || query == 0 || m.word(query) < 16 || c.attributes & 0x40 == 0 {
        return 0
    }

    item, ok := m.activeDialogItem(h)

    if !ok {
        return 0
    }

    if c.dirty && c.target == nil {
        m.layoutTree(item, c)
    }

    record, extent := m.word(query + 4), m.word(query + 12)

    for _, row := range c.tree {
        if row.address != record {
            continue
        }

        bounds := row.icon.Union(row.text)

        switch extent & 0x1800 {
            case 0x800:
                bounds = row.icon

            case 0x1000:
                bounds = row.text
        }

        if bounds.Empty() {
            return 0
        }

        m.words(out, bounds.Min.X, item.H - bounds.Max.Y, bounds.Max.X, item.H - bounds.Min.Y)

        return 1
    }

    return 0
}
