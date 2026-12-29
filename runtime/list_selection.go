package pm

import "slices"

// LS_MULTIPLESEL enables independent selection. LS_EXTENDEDSEL adds the
// range and modifier gestures described for extended selection lists.
const (
    lsMultipleSel = 0x0001 // LS_MULTIPLESEL
    lsExtendedSel = 0x0010 // LS_EXTENDEDSEL
    litCursor     = -4     // LIT_CURSOR for LM_QUERYSELECTION
    litFirst      = -1     // LIT_FIRST starts enumeration before row zero.
)

// listSelection keeps row identities in display order. Cursor and anchor
// can refer to unselected rows, so they are independent of the first choice.
type listSelection struct {
    rows           []int
    cursor, anchor int
}

// multipleList reports whether the window supports selecting multiple rows.
// Combo boxes use the same bits for unrelated behavior.
func (c *standardControl) multipleList() bool {
    return c.Class == wcListBox && c.Style & lsMultipleSel != 0
}

// listState starts multiple selection from the control's current row.
// A freshly populated list has no selected row or explicit cursor.
func (c *standardControl) listState() *listSelection {
    if c.list == nil {
        c.list = &listSelection{cursor: c.selection, anchor: c.selection}

        if c.selection != litNone {
            c.list.rows = []int{c.selection}
        }
    }

    return c.list
}

// selectedAfter implements LM_QUERYSELECTION. Only a multiple-selection list
// enumerates past a supplied row. Its cursor may remain on a deselected item.
func (c *standardControl) selectedAfter(start int) int {
    if !c.multipleList() {
        return c.selection
    }

    state := c.listState()

    if start == litCursor {
        return state.cursor
    }

    if start < litFirst {
        return litNone
    }

    next, _ := slices.BinarySearch(state.rows, start + 1)

    if next == len(state.rows) {
        return litNone
    }

    return state.rows[next]
}

// moveListRows rebases a selected row, a cursor and a range anchor after a
// list insertion or deletion. The caller has already changed the item array.
func (c *standardControl) moveListRows(at int, deleting bool) {
    rebase := func(row int) int {
        switch {
            case row < at:
                return row

            case !deleting:
                return row + 1

            case row == at:
                return litNone

            default:
                return row - 1
        }
    }

    if at < c.port.top {
        c.port.top = rebase(c.port.top)
    } else if deleting && at == c.port.top {
        c.port.top = min(at, max(0, len(c.items) - 1))
    }

    if c.list == nil {
        c.selection = rebase(c.selection)

        return
    }

    list := c.list
    rows := list.rows[:0]

    for _, item := range list.rows {
        if row := rebase(item); row != litNone {
            rows = append(rows, row)
        }
    }

    list.rows = rows
    list.cursor = rebase(list.cursor)
    list.anchor = rebase(list.anchor)
    c.selection = c.selectedAfter(litFirst)
}

// setRow adds or removes a row without changing the other selected rows.
// It reports whether a change occurred.
func (s *listSelection) setRow(row int, selected bool) bool {
    at, found := slices.BinarySearch(s.rows, row)

    if selected == found {
        return false
    }

    if selected {
        s.rows = slices.Insert(s.rows, at, row)
    } else {
        s.rows = slices.Delete(s.rows, at, at + 1)
    }

    return true
}

// listTitle tracks the topmost selected item's text in the control's title.
func (p *Presentation) listTitle(c *standardControl) {
    title := ""

    if c.selection != litNone {
        title = c.items[c.selection]
    }

    c.firstChar = entryStart
    p.titles[c.Handle] = title
}

// notifyList updates the current text before posting a single LN_SELECT.
// A combo box has its own CBN_* notification sequence.
func (p *Presentation) notifyList(c *standardControl) {
    p.listTitle(c)

    if c.Class == wcListBox {
        p.postControl(event{c.owner, wmControl, c.ID & wordMask | lnSelect << wordBits, c.Handle})
    }
}

// selectListItem applies LM_SELECTITEM to either list mode. LIT_NONE clears
// every selection regardless of the flag. Deselecting an absent row fails.
func (p *Presentation) selectListItem(c *standardControl, row int, selected bool) int {
    switch {
        case row == litNone:
            if c.selection == litNone {
                return pmTrue
            }

            c.selection = litNone
            c.list = nil

        case row < 0 || row >= len(c.items):
            return pmFalse

        case c.multipleList():
            list := c.listState()

            if !list.setRow(row, selected) {
                return guestBool(selected)
            }

            list.cursor, list.anchor = row, row
            c.selection = c.selectedAfter(litFirst)

        case selected:
            if c.selection == row {
                return pmTrue
            }

            c.selection = row

        case c.selection == row:
            c.selection = litNone

        default:
            return pmFalse
    }

    if selected {
        p.showListRow(c, row, noVirtualKey)
    }

    p.notifyList(c)

    return pmTrue
}

// extend selects a contiguous interval from the range anchor. Ctrl+Shift
// keeps prior selected rows outside that interval.
func (s *listSelection) extend(row int, keep bool) bool {
    if s.anchor == litNone {
        s.anchor = max(0, s.cursor)
    }

    first, last := min(s.anchor, row), max(s.anchor, row)
    from, _ := slices.BinarySearch(s.rows, first)
    to, _ := slices.BinarySearch(s.rows, last + 1)
    size := last - first + 1

    if to - from == size && (keep || len(s.rows) == size) {
        return false
    }

    rows := make([]int, size)

    for i := range rows {
        rows[i] = first + i
    }

    if keep {
        s.rows = slices.Replace(s.rows, from, to, rows...)
    } else {
        s.rows = rows
    }

    return true
}

// choose applies one mouse or keyboard gesture to the shared PM list state.
// The cursor can move independently of the selection with Ctrl+Arrow or in
// the simple multiple-selection mode. Space toggles the current item.
func (s *listSelection) choose(row, key, flags int, extended bool) bool {
    control, shift := flags & kcCtrl != 0, flags & kcShift != 0
    moving := key != noVirtualKey && key != vkSpace
    changed := false

    switch {
        case extended && shift:
            changed = s.extend(row, control)

        case moving && (!extended || control):
            //only the cursor moves

        case !extended || control || key == vkSpace:
            _, found := slices.BinarySearch(s.rows, row)
            changed = s.setRow(row, !found)
            s.anchor = row

        default:
            changed = len(s.rows) != 1 || s.rows[0] != row
            s.rows = []int{row}
            s.anchor = row
    }

    s.cursor = row

    return changed
}

// listKeyRow returns the next visible row for the OS/2 navigation key.
// Page movement uses whole font cells inside both list borders.
func (p *Presentation) listKeyRow(c *standardControl, key int) int {
    return nextListRow(c.selectedAfter(litCursor), len(c.items), p.listPage(c), key)
}

// nextListRow applies PM keyboard navigation to a permanent list or an
// open drop-down. A cursor of LIT_NONE starts before the first row.
func nextListRow(cursor, total, visible, key int) int {
    if total <= 0 || cursor < litNone || cursor >= total || visible < 1 {
        return litNone
    }

    last := total - 1
    row := max(0, cursor)

    switch key {
        case vkHome:
            return 0

        case vkEnd:
            return last

        case vkSpace:
            return row

        case vkUp:
            return max(0, row - 1)

        case vkDown:
            return min(last, cursor + 1)

        case vkPageUp, vkPageDown:
            if key == vkPageUp {
                return max(0, row - visible)
            }

            return min(last, row + visible)
    }

    return litNone
}

// activateList sends LN_ENTER or CBN_ENTER to the owner after selection.
// A double-click identifies the cursor row. Ignore a delayed click after
// the list or its row changed. A keyboard action uses the current focus.
func (m *Machine) activateList(handle, row int) error {
    c := m.fieldControl(handle)

    if c == nil || m.systemClasses[handle] != wcListBox || m.windows.inputDisabled ||
        !m.visibleField(c) || m.windowDisabled(handle) || c.Style & wsVisible == 0 {
        return nil
    }

    if row != litNone && (row < 0 || row >= len(c.items) || row != c.selectedAfter(litCursor)) {
        return nil
    }

    notification := lnEnter

    if c.simpleCombo() {
        if c.selection == litNone {
            return nil
        }

        notification = cbnEnter
    }

    m.inputFocus = handle

    m.postControl(event{c.owner, wmControl, c.ID & wordMask | notification << wordBits, c.Handle})

    return m.Run()
}

// SelectListRow routes Return and keypad Enter through normal PM accelerators.
// The same keys with an explicit row mean a pointer double-click. Other keys
// and pointer actions select a list or CBS_SIMPLE row. Only LS_MULTIPLESEL
// uses PM modifiers to change the set of selected rows.
func (m *Machine) SelectListRow(handle, row, key, flags int) error {
    if key == vkNewline || key == vkEnter {
        if row != litNone {
            return m.activateList(handle, row)
        }

        if m.focus != handle || m.systemClasses[handle] != wcListBox || m.fieldControl(handle) == nil {
            return nil
        }

        return m.Key(noCharacter, key, flags)
    }

    c := m.fieldControl(handle)

    if c == nil || m.systemClasses[handle] != wcListBox || m.windows.inputDisabled ||
        !m.visibleField(c) || m.windowDisabled(handle) || c.Style & wsVisible == 0 || len(c.items) == 0 {
        return nil
    }

    if key != noVirtualKey {
        row = m.listKeyRow(c, key)
    }

    if row < 0 || row >= len(c.items) {
        return nil
    }

    if !c.multipleList() {
        m.showListRow(c, row, key)

        if row == c.selection {
            _, err := m.FocusField(handle)

            return err
        }

        return m.SetField(handle, c.items[row], row)
    }

    changed := c.listState().choose(row, key, flags, c.Style & lsExtendedSel != 0)

    m.showListRow(c, row, key)

    if !changed && m.focus == handle {
        return nil
    }

    m.inputFocus = handle

    if !changed {
        return m.Run()
    }

    c.selection = c.selectedAfter(litFirst)

    m.notifyList(c)

    return m.Run()
}
