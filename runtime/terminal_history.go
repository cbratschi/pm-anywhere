package pm

import "image"

// terminalHistoryRows caps each private window at 2,000 VGA lines (320 KB).
// This stays below the PM scrollbar's unsigned 16-bit total line count.
const (
    terminalHistoryRows = 2000
    terminalRowBytes    = textColumns * cellBytes
    liveTerminal        = 0 // Number of lines above the bottom when following output.
)

// terminalHistory keeps a ring of complete rows outside guest memory.
// The first row stays anchored during output unless evicted by the limit.
type terminalHistory struct {
    rows  []byte
    next  int // Next ring slot to overwrite, in rows.
    above int // Distance from the live display, in rows.
    drag  *scrollDrag
}

// saveRows retains only lines displaced by an upward whole-screen scroll.
// A popup, a full clear and a full-screen editor have no console history.
func (t *terminal) saveRows(cells []byte, lines int) {
    if !t.windowed || t.popup != nil || lines <= 0 || lines >= textRows {
        return
    }

    h := &t.history

    for row := range lines {
        data := cells[row * terminalRowBytes : (row + 1) * terminalRowBytes]

        if len(h.rows) < terminalHistoryRows * terminalRowBytes {
            h.rows = append(h.rows, data...)
        } else {
            copy(h.rows[h.next * terminalRowBytes:], data)
        }

        h.next = (h.next + 1) % terminalHistoryRows
    }

    if h.above != liveTerminal {
        h.above = min(h.above + lines, len(h.rows) / terminalRowBytes)
    }
}

// TerminalViewport returns the host view over the live screen and saved
// lines. It hides the cursor in history and never writes guest video RAM.
func (m *Machine) TerminalViewport() ([]byte, int, error) {
    m = m.ActiveTerminal()
    cells, cursor, err := m.TerminalScreen()

    if err != nil || m.term.history.above == liveTerminal {
        return cells, cursor, err
    }

    h := &m.term.history
    visible := min(h.above, textRows)
    start := (h.next + terminalHistoryRows - h.above) % terminalHistoryRows
    saved := cells[:visible * terminalRowBytes]

    copy(cells[len(saved):], cells)

    copied := copy(saved, h.rows[start * terminalRowBytes:])

    copy(saved[copied:], h.rows)
    m.term.display.applyColors(saved)

    return cells, noCursor, nil
}

// TerminalBar routes host actions to the shared PM scrollbar in logical
// pels. A wheel carries signed rows in x. The returned delay is in ms.
// Only windowed VIO sessions provide a scrollbar.
func (m *Machine) TerminalBar(height, dpi int, action string, x, y int) (*image.RGBA, int) {
    m = m.ActiveTerminal()

    if !m.WindowedTerminal() {
        return nil, noScrollRepeat
    }

    h := &m.term.history
    count := len(h.rows) / terminalRowBytes
    view := ChoiceViewport{
        First:      count - h.above,
        Visible:    textRows,
        Total:      count + textRows,
        Height:     height,
        ListHandle: m.frameHWND,
    }
    host := Presentation{choiceDrag: h.drag, ecs: m.ecs}
    layer, first, delay := host.ChoiceBar(view, dpi, action, x, y)

    h.above = count - first
    h.drag = host.choiceDrag

    return layer, delay
}
