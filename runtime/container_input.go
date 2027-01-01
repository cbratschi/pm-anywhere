package pm

import (
    "image"
    "iter"
    "slices"
)

// recordAt returns the visible record under a top-down container point.
// Empty space, filtered records and detail headings have no RECORDCORE.
func (m *Machine) recordAt(item dialogItem, view *containerView, point image.Point) int {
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

// selectContainerRecord applies the default WM_BUTTON1CLICK action after a
// subclass has had the opportunity to consume the original mouse messages.
// Expansion and selection can reload the tree, so queue the action by address.
func (m *Machine) selectContainerRecord(h, position int) int {
    const emphasis = craSelected | craCursored

    item, ok := m.activeDialogItem(h)
    view := m.containers[h]

    if !ok || view == nil {
        return unhandledMessage
    }

    point := image.Pt(int(int16(position)), item.H - 1 - int(int16(position >> wordBits)))

    if view.attributes & cvTree != 0 {
        for _, row := range view.tree {
            if row.children && point.In(row.line) && point.X < row.icon.Union(row.text).Min.X {
                message := cmExpandTree

                if row.flags & craExpanded != 0 {
                    message = cmCollapseTree
                }

                m.post(event{h, message, row.address})

                return pmTrue
            }
        }
    }

    record := m.recordAt(item, view, point)

    if record == nullPointer {
        return unhandledMessage
    }

    m.inputFocus = h

    m.post(event{h, cmSetRecordEmphasis, record, emphasis << wordBits | pmTrue})

    return pmTrue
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
    owner := m.controlOwner(h)

    if owner != nullHandle && !m.destroying[h] {
        m.sendWindowMessage(params{owner, wmControl, m.windowID(h) & wordMask | code << wordBits, data})
    }
}

// initialContainerCursor establishes a keyboard cursor when an empty
// container acquires its first visible records. Preserve an explicit cursor
// and keep selection independent. Notify after linking the entire batch,
// since the owner can query or remove records during CN_EMPHASIS.
func (m *Machine) initialContainerCursor(h int, view *containerView) {
    first := nullPointer

    for _, record := range view.records {
        flags := m.word(record + recordFlagsOffset)

        if flags & craCursored != 0 {
            return
        }

        if first == nullPointer && flags & (craFiltered | craIgnore) == 0 {
            first = record
        }
    }

    if first != nullPointer {
        m.setRecordEmphasis(h, view, first, craCursored << wordBits | pmTrue)
    }
}

// expandRecord changes the node state before notifying the owner. An
// application may add or delete child records during the notification.
func (m *Machine) expandRecord(h int, c *containerView, record int, expand bool) int {
    const (
        cnCollapseTree = 116    // CN_COLLAPSETREE
        cnExpandTree   = 117    // CN_EXPANDTREE
        craCollapsed   = 0x0100 // CRA_COLLAPSED
    )

    if c.attributes & cvTree == 0 || !slices.Contains(c.records, record) {
        return pmFalse
    }

    attrs := m.word(record + recordFlagsOffset)
    code, flag := cnCollapseTree, craCollapsed

    if expand {
        code, flag = cnExpandTree, craExpanded
    }

    if attrs & flag == 0 {
        m.words(record + recordFlagsOffset, attrs &^ (craCollapsed | craExpanded) | flag)

        c.dirty = true

        m.notifyContainer(h, code, record)
    }

    return pmTrue
}

// setRecordEmphasis maintains a single cursor and honors single-selection
// containers. Only changed flags appear in a CN_EMPHASIS notification.
func (m *Machine) setRecordEmphasis(h int, c *containerView, record, options int) int {
    const (
        ccsMultipleSel = 0x02 // CCS_MULTIPLESEL
        ccsSingleSel   = 0x04 // CCS_SINGLESEL
        cnEmphasis     = 108  // CN_EMPHASIS
    )

    if !slices.Contains(c.records, record) {
        return pmFalse
    }

    mask := options >> wordBits
    old := m.word(record + recordFlagsOffset)
    next := old &^ mask

    if options & wordMask != 0 {
        next |= mask
        exclusive := mask & craCursored

        if m.values[pair{h, qwlStyle}] & (ccsMultipleSel | ccsSingleSel) == ccsSingleSel {
            exclusive |= mask & craSelected
        }

        if exclusive != 0 {
            for _, previous := range c.records {
                if previous != record {
                    flags := m.word(previous + recordFlagsOffset)

                    if flags & exclusive != 0 {
                        m.words(previous + recordFlagsOffset, flags &^ exclusive)

                        c.dirty = true
                    }
                }
            }
        }
    }

    if next != old {
        c.dirty = true
        ptr := frameSWP + frameScratchSize + notificationStride * m.depth

        m.words(record + recordFlagsOffset, next)

        for i, address := range c.rowRecords {
            c.rowFlags[i] = m.word(address + recordFlagsOffset)
        }

        m.words(ptr, h, record, next ^ old)
        m.notifyContainer(h, cnEmphasis, ptr)
    }

    return pmTrue
}

// containerBounds returns a visible record extent in bottom-up coordinates.
// Both rectangle queries use the same measured positions as hit testing.
func (m *Machine) containerBounds(item dialogItem, view *containerView, index, extent int) image.Rectangle {
    if view.attributes & cvTree != 0 {
        row := view.tree[index]
        bounds := row.icon.Union(row.text)

        switch extent & (cmaIcon | cmaText) {
            case cmaIcon:
                bounds = row.icon

            case cmaText:
                bounds = row.text
        }

        return bitmapRows(bounds, item.H)
    }

    if view.rowFlags[index] & (craFiltered | craIgnore) != 0 {
        return image.Rectangle{}
    }

    font := m.face(item.Handle).Metrics()
    height := font.Height()
    first, pitch := view.rowLayout(height)
    top := item.H - first - index * pitch
    left, right := containerInset, item.W - containerInset

    if view.attributes & cvDetail == 0 {
        left = containerTextInset
        right = min(right, left + font.Width(view.rows[index][0]))
    }

    return image.Rectangle{Min: image.Pt(left, top - height), Max: image.Pt(right, top)}
}

// recordExtents visits the visible record sequence without calling the
// owner. WM_DRAWITEM can query the tree recursively while painting a row.
func (m *Machine) recordExtents(h int, view *containerView, extent int) iter.Seq2[int, image.Rectangle] {
    return func(yield func(int, image.Rectangle) bool) {
        item, ok := m.activeDialogItem(h)

        if !ok {
            return
        }

        if view.attributes & cvTree != 0 {
            if view.dirty && view.target == nil {
                m.layoutTree(item, view)
            }

            for i, row := range view.tree {
                if !yield(row.address, m.containerBounds(item, view, i, extent)) {
                    return
                }
            }

            return
        }

        for i, record := range view.rowRecords {
            if !yield(record, m.containerBounds(item, view, i, extent)) {
                return
            }
        }
    }
}

// queryRecordFromRect implements CM_QUERYRECORDFROMRECT. The previous record
// is excluded on subsequent calls. Detail views ignore the horizontal range.
// Visible rows do not overlap, so item order and Z order traverse the same rows.
func (m *Machine) queryRecordFromRect(h int, view *containerView, previous, query int) int {
    const (
        rectOffset   = dwordBytes // QUERYRECFROMRECT.cb precedes RECTL.
        searchOffset = rectOffset + rectBytes
        queryBytes   = searchOffset + dwordBytes
        queryError   = -1 // PM returns (PRECORDCORE)-1 for an invalid query.
    )

    if query == nullPointer || !m.guestBuffer(query, queryBytes, readAccess) || m.word(query) < queryBytes {
        return queryError
    }

    flags := m.word(query + searchOffset)
    order := flags & (cmaItemOrder | cmaZOrder)
    coverage := flags & (cmaPartial | cmaComplete)

    if order != cmaItemOrder && order != cmaZOrder || coverage != cmaPartial && coverage != cmaComplete {
        return queryError
    }

    area := m.gpiRect(query + rectOffset)
    search := previous == cmaFirst

    for record, bounds := range m.recordExtents(h, view, cmaIcon | cmaText) {
        if !search {
            search = previous == record

            continue
        }

        if view.attributes & cvDetail != 0 {
            area.Min.X, area.Max.X = bounds.Min.X, bounds.Max.X
        }

        if !bounds.Empty() && (bounds.In(area) || coverage == cmaPartial && bounds.Overlaps(area)) {
            return record
        }
    }

    if !search {
        return queryError
    }

    return nullPointer
}

// queryRecordRect writes a visible record's icon or text extent in PM
// coordinates. Hidden records leave the caller's rectangle untouched.
func (m *Machine) queryRecordRect(h int, view *containerView, out, query int) int {
    const (
        recordOffset = dwordBytes                             // QUERYRECORDRECT.pRecord follows cb.
        extentOffset = recordOffset + dwordBytes + dwordBytes // Skip fRightSplitWindow.
        queryBytes   = extentOffset + dwordBytes
    )

    if out == nullPointer || query == nullPointer || !m.guestBuffer(query, queryBytes, readAccess) ||
        !m.guestBuffer(out, rectBytes, writeAccess) || m.word(query) < queryBytes {
        return pmFalse
    }

    target := m.word(query + recordOffset)
    extent := m.word(query + extentOffset)

    for record, bounds := range m.recordExtents(h, view, extent) {
        if record == target && !bounds.Empty() {
            m.putGPIRect(out, bounds)

            return pmTrue
        }
    }

    return pmFalse
}
