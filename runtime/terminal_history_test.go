package pm

import (
    "bytes"
    "testing"
)

// TestWindowedVIO checks that wheel input reveals the original VGA cells
// without moving the guest cursor, even while the guest keeps writing.
func TestWindowedVIO(t *testing.T) {
    const (
        height = 400 // Height of a 25-row VGA display in pels.
        up     = -1  // A wheel moves towards earlier output.
        down   = 1
        red    = 4 // ANSI red on the VGA palette.
    )

    m := newAPIMachine(t)

    if err := m.EnableWindowedTerminal(); err != nil {
        t.Fatal(err)
    }

    m.videoTTY([]byte("\x1b[31mA\r\nB"))
    m.videoTTY(bytes.Repeat([]byte("\r\n"), textRows - 1))

    live, cursor, err := m.TerminalScreen()

    if err != nil || live[0] != 'B' {
        t.Fatal("unexpected live page", err)
    }

    if layer, _ := m.TerminalBar(height, logicalDPI, "wheel", up, 0); layer == nil {
        t.Fatal("windowed session lost its bar")
    }

    past, hidden, err := m.TerminalViewport()

    if err != nil || hidden != noCursor || past[0] != 'A' || past[cellAttribute] != red {
        t.Fatal("scrollback lost its text, color or cursor state", err)
    }

    current, position, err := m.TerminalScreen()

    if err != nil || cursor != position || !bytes.Equal(live, current) {
        t.Fatal("host wheel modified the guest screen", err)
    }

    m.videoTTY([]byte("C\r\n"))

    past, _, err = m.TerminalViewport()

    if err != nil || past[0] != 'A' {
        t.Fatal("new output moved the viewed row", err)
    }

    m.TerminalBar(height, logicalDPI, "wheel", down, 0)

    past, _, err = m.TerminalViewport()

    if err != nil || past[0] != 'B' {
        t.Fatal("reverse scroll", err)
    }

    editor := newAPIMachine(t)

    if err := editor.EnableTerminal(); err != nil {
        t.Fatal(err)
    }

    editor.videoTTY(bytes.Repeat([]byte("\r\n"), textRows))

    if layer, _ := editor.TerminalBar(height, logicalDPI, "open", 0, 0); layer != nil ||
        len(editor.term.history.rows) != 0 {
        t.Fatal("full-screen editor acquired host scrollback")
    }
}

// TestTerminalHistory verifies bounded wraparound, screen clearing and
// the distinction between popup text and ordinary console lines.
func TestTerminalHistory(t *testing.T) {
    const oneRow = 1 // A normal single-line upward scroll.

    device := terminal{windowed: true}
    row := make([]byte, terminalRowBytes)

    for i := range terminalHistoryRows + oneRow {
        row[0] = byte(i)

        device.saveRows(row, oneRow)
    }

    device.saveRows(row, textRows)

    device.popup = row

    device.saveRows(row, oneRow)

    if len(device.history.rows) != terminalHistoryRows * terminalRowBytes || device.history.next != oneRow {
        t.Fatal("history limit, clear or popup handling")
    }
}
