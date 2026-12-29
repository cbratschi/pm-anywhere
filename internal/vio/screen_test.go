package vio

import (
    "strings"
    "testing"
)

// TestScreen verifies the glyph, line, attribute and cursor boundaries.
func TestScreen(t *testing.T) {
    cells := make([]byte, 4000)
    cells[0], cells[1], cells[2], cells[3] = 201, 0x1f, 18, 0x1f
    runs := Render(cells, 1)

    if runs[0].Text != "╔" || runs[1].Text != "↕" || runs[0].Back == runs[1].Back {
        t.Fatal(runs[:2])
    }

    var b strings.Builder

    for _, r := range runs {
        b.WriteString(r.Text)
    }

    if len(strings.Split(b.String(), "\n")) != 25 {
        t.Fatal("missing rows")
    }
}

// TestDisplaySymbols verifies every low PC glyph and DEL in both directions.
func TestDisplaySymbols(t *testing.T) {
    for code, symbol := range symbols {
        decoded, ok := DisplaySymbol(byte(code))
        encoded, found := SymbolCode(symbol)

        if !ok || !found || decoded != symbol || int(encoded) != code {
            t.Fatalf("PC symbol %q at %d failed to round-trip", symbol, code)
        }
    }

    if house, ok := DisplaySymbol(DeleteCode); !ok || house != '⌂' {
        t.Fatal("missing house glyph")
    }

    if _, ok := DisplaySymbol('A'); ok {
        t.Fatal("ordinary code-page byte was replaced")
    }
}

// TestKeys checks scan codes, CP850 text and modifier flags for guest keyboard input.
func TestKeys(t *testing.T) {
    if Key("F9", 0) != 0x4300 ||
        Key("Enter", 0) != 0x1c0d ||
        Key("ü", 0) != 129 ||
        Key("q", 8) != 0x81000 ||
        Key("Escape", 0) != 0x11b {
        t.Fatal("bad keyboard translation")
    }
}
