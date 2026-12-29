package pm

// initCells decodes the row and column counts of a bounded WC_VALUESET.
func (c *standardControl) initCells(size int) {
    rows, cols := size & wordMask, size >> wordBits & wordMask

    if rows == 0 || cols == 0 || rows > 64 || cols > 64 || rows * cols > 256 {
        return
    }

    c.rows, c.columns = rows, cols
    c.cells = make([]int, rows * cols)
}

// valueMessage translates the one-based PM row and column packed in MPARAM.
// VM_QUERYSELECTEDITEM returns zero when no cell is selected.
func (c *standardControl) valueMessage(msg, a, b int) (int, bool) {
    if msg == vmQuerySelectedItem {
        return max(0, c.selection), true
    }

    row, col := a & wordMask, a >> wordBits & wordMask

    if row < 1 || row > c.rows || col < 1 || col > c.columns {
        return 0, false
    }

    i := (row - 1) * c.columns + col - 1

    switch msg {
        case vmQueryItem:
            return c.cells[i], true

        case vmSelectItem:
            c.selection = a

        case vmSetItem:
            c.cells[i] = int(int32(b))

        default:
            return 0, false
    }

    return 1, true
}

// selectCell converts a local top-left click into a VN_SELECT notification.
func (m *Machine) selectCell(
    c *standardControl,
    item dialogItem,
    x, y int,
) error {
    if len(c.cells) == 0 {
        return nil
    }

    row := ((y + 1) * c.rows - 1) / item.H + 1
    col := ((x + 1) * c.columns - 1) / item.W + 1
    address := row | col << wordBits

    if address == c.selection {
        return nil
    }

    c.selection = address

    const vnSelect = 120 // VN_SELECT in the high USHORT of WM_CONTROL.

    m.postControl(event{c.owner, wmControl, c.ID & wordMask | vnSelect << wordBits, address})

    return m.Run()
}
