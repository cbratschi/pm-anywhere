package pm

import "slices"

// LBOXINFO is four consecutive 32-bit fields, including both reserved ULONGs.
// IBM PM4 topics 609–613 limit one request independently of maxListItems.
const (
    lboxIndexOffset     = 0
    lboxCountOffset     = lboxIndexOffset + dwordBytes
    lboxReservedOffset  = lboxCountOffset + dwordBytes
    lboxReserved2Offset = lboxReservedOffset + dwordBytes
    lboxInfoBytes       = lboxReserved2Offset + dwordBytes
    lboxReserved        = 0
    maxListBatch        = 32768
)

// insertListBatch handles LM_INSERTMULTITEMS. Return the number of rows
// inserted, including any valid prefix before a bad PSZ or allocation limit.
// A null array requests empty rows, including for owner-drawn list boxes.
func (m *Machine) insertListBatch(c *standardControl, info, array int) int {
    if !m.guestBuffer(info, lboxInfoBytes, readAccess) {
        return 0
    }

    position := int(int32(m.word(info + lboxIndexOffset)))
    count := m.word(info + lboxCountOffset)

    if count <= 0 || count > maxListBatch ||
        m.word(info + lboxReservedOffset) != lboxReserved ||
        m.word(info + lboxReserved2Offset) != lboxReserved {
        return 0
    }

    if position < litSortDescending || position >= len(c.items) {
        return 0
    }

    at := len(c.items)

    //numeric LBOXINFO indices identify the row preceding the batch
    if position >= 0 {
        at = position + 1
    }

    inserted := 0

    for inserted < count && len(c.items) < maxListItems {
        var text string

        if array != nullPointer {
            pointer := array + inserted * dwordBytes

            if !m.guestBuffer(pointer, dwordBytes, readAccess) {
                break
            }

            var ok bool

            text, ok = m.pmStringAt(m.word(pointer), m.queueEncoding())

            if !ok {
                break
            }
        }

        next := at + inserted

        m.insertListRow(c, next, text)

        inserted++

        // WM_MEASUREITEM may clear or destroy the list before insertion resumes.
        if m.controls[c.Handle] != c || next >= len(c.items) {
            return inserted
        }
    }

    //PM3 topic 2232 sorts the complete list after insertion
    if inserted != 0 && (position == litSortAscending || position == litSortDescending) {
        m.sortListRows(c, position == litSortDescending)
    }

    return inserted
}

// sortListRows orders all rows by WinCompareStrings, including rows that
// predate the batch. Each handle and selection follows its original row.
// Equal keys retain their relative order, without a new LN_SELECT.
func (m *Machine) sortListRows(c *standardControl, descending bool) {
    type row struct {
        text             string
        handle, original int
    }

    rows := make([]row, len(c.items))

    for i, text := range c.items {
        rows[i] = row{text, c.handles[i], i}
    }

    order := m.pmCollation(defaultPMCountry)

    slices.SortStableFunc(rows, func(a, b row) int {
        if descending {
            return order.CompareString(b.text, a.text)
        }

        return order.CompareString(a.text, b.text)
    })

    positions := make([]int, len(rows))

    for i, item := range rows {
        c.items[i], c.handles[i] = item.text, item.handle
        positions[item.original] = i
    }

    if c.list == nil {
        if c.selection != litNone {
            c.selection = positions[c.selection]
        }

        return
    }

    list := c.list

    if list.cursor != litNone {
        list.cursor = positions[list.cursor]
    }

    if list.anchor != litNone {
        list.anchor = positions[list.anchor]
    }

    for i, item := range list.rows {
        list.rows[i] = positions[item]
    }

    slices.Sort(list.rows)

    c.selection = c.selectedAfter(litFirst)

    m.listTitle(c)
}
