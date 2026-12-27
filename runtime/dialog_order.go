package pm

import "sort"

// enumDialogItem enumerates live children in creation order for WinEnumDlgItem.
// Tab navigation skips hidden or disabled controls and wraps at the ends.
func (m *Machine) enumDialogItem(parent, current, code int) int {
    if code < 0 || code > 7 {
        return 0
    }

    var items []int

    for hwnd, owner := range m.parents {
        style := m.values[pair{hwnd, qwlStyle}]

        if owner == parent && !m.destroying[hwnd] &&
            (code >= 4 ||
                style & (wsVisible | wsDisabled | wsTabStop) == wsVisible | wsTabStop && !m.Disabled[hwnd]) {
            items = append(items, hwnd)
        }
    }

    if len(items) == 0 {
        return 0
    }

    sort.Ints(items)

    i := sort.SearchInts(items, current)

    if code >= 4 && i < len(items) && items[i] == current {
        first, last := i, i + 1

        for first > 0 && m.values[pair{items[first], qwlStyle}] & wsGroup == 0 {
            first--
        }

        for last < len(items) && m.values[pair{items[last], qwlStyle}] & wsGroup == 0 {
            last++
        }

        items = items[first:last]
        i -= first
    }

    switch code & 3 {
        case 0:
            return items[0]

        case 1:
            return items[len(items) - 1]

        case 2:
            if i < len(items) && items[i] == current {
                i++
            }

            return items[i % len(items)]

        default:
            return items[(i + len(items) - 1) % len(items)]
    }
}
