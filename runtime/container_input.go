package pm

import (
    "image"
    "slices"
)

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

        m.focus = h

        m.post(event{h, cmSetRecordEmphasis, row.address, 5 << wordBits | 1})

        return m.Run()
    }

    return nil
}

// activeDialogItem returns a live control's ID and guest bounds.
func (p *Presentation) activeDialogItem(h int) (dialogItem, bool) {
    for _, item := range p.dialogItems {
        if item.Handle == h {
            return item, true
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

    owner := m.owners[h]

    if owner == 0 {
        owner = m.parents[h]
    }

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

        m.words(record + 4, next)
        m.words(ptr, h, record, next ^ old)
        m.notifyContainer(h, 108, ptr)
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
