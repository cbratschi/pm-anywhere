package pm

import (
    "slices"
    "sort"
)

// LM_INSERTITEM interprets a signed SHORT as an insertion position. Return
// codes use a separate namespace even where the numeric values coincide.
const (
    litEnd            = -1 // LIT_END
    litSortAscending  = -2 // LIT_SORTASCENDING
    litSortDescending = -3 // LIT_SORTDESCENDING
    litMemError       = -2 // LIT_MEMERROR

    maxListItems = 1024 // Existing per-control allocation bound on guest insertions.
)

// insertListItem inserts one row in a list or combo box. A sorted insertion
// uses WinCompareStrings order without rearranging the existing rows. Equal
// rows retain insertion order. A failure leaves the entire control unchanged.
func (m *Machine) insertListItem(c *standardControl, position, address int) int {
    if position < litSortDescending || position > len(c.items) {
        return litError
    }

    if len(c.items) >= maxListItems {
        return litMemError
    }

    text, ok := m.pmStringAt(address, m.queueEncoding())

    if !ok {
        return litError
    }

    switch position {
        case litEnd:
            position = len(c.items)

        case litSortAscending, litSortDescending:
            order := m.pmCollation(defaultPMCountry)
            ascending := position == litSortAscending

            //find the first row strictly beyond the new key in display order
            position = sort.Search(len(c.items), func(row int) bool {
                relation := order.CompareString(c.items[row], text)

                if ascending {
                    return relation > 0
                }

                return relation < 0
            })
    }

    m.insertListRow(c, position, text)

    return position
}

// insertListRow adds one validated row and shifts the selected indices in
// lockstep with the labels and owner data for either list insertion message.
func (m *Machine) insertListRow(c *standardControl, position int, text string) {
    c.items = slices.Insert(c.items, position, text)
    c.handles = slices.Insert(c.handles, position, nullHandle)

    c.moveListRows(position, false)
    m.measureListItem(c, position)
}
