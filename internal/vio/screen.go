// Package vio shares text-mode cell rendering and keyboard translation
// between the Tk and WebAssembly terminals. The IDE owns the screen.
package vio

import (
    "slices"
    "strconv"
    "strings"
    "unicode"
    "unicode/utf8"

    "golang.org/x/text/encoding/charmap"
)

// Run is a contiguous span with common VGA foreground and background colors.
type Run struct{ Text, Fore, Back string }

// palette maps the 16 VGA text colors to host RGB strings.
var palette = [...]string{
    "#000000", "#0000aa", "#00aa00", "#00aaaa", "#aa0000", "#aa00aa", "#aa5500", "#aaaaaa",
    "#555555", "#5555ff", "#55ff55", "#55ffff", "#ff5555", "#ff55ff", "#ffff55", "#ffffff",
}

// symbols maps the low character codes to their VGA display glyphs.
var symbols = []rune(" ☺☻♥♦♣♠•◘○◙♂♀♪♫☼►◄↕‼¶§▬↨↑↓→←∟↔▲▼")

// DeleteCode is the VGA code for the house symbol when DEL is displayed.
const DeleteCode = 0x7f

// DisplaySymbol returns the display form of a PC control byte. Ordinary
// characters use the caller's selected code page instead.
func DisplaySymbol(code byte) (rune, bool) {
    if int(code) < len(symbols) {
        return symbols[code], true
    }

    if code == DeleteCode {
        return '⌂', true
    }

    return 0, false
}

// SymbolCode finds a PC display glyph's control byte. Prefer a normal
// code page encoding when the same character is available in both ranges.
func SymbolCode(ch rune) (byte, bool) {
    if ch == '⌂' {
        return DeleteCode, true
    }

    if code := slices.Index(symbols, ch); code >= 0 {
        return byte(code), true
    }

    return 0, false
}

// Render decodes 80x25 interleaved character and attribute cells. The
// control range here holds VGA symbols, never host terminal escape codes.
func Render(cells []byte, cursor int) []Run {
    if len(cells) != 4000 {
        return nil
    }

    var runs []Run
    var span strings.Builder

    last := -1
    flush := func() {
        if span.Len() > 0 {
            runs = append(runs, Run{span.String(), palette[last & 15], palette[last >> 4]})

            span.Reset()
        }
    }

    for i := range 2000 {
        b, attr := cells[2 * i], int(cells[2 * i + 1])

        if i == cursor {
            attr ^= 0x77
        }

        if attr != last || i % 80 == 0 {
            flush()

            last = attr
        }

        r, display := DisplaySymbol(b)

        if !display {
            r = charmap.CodePage850.DecodeByte(b)
        }

        span.WriteRune(r)

        if i % 80 == 79 && i != 1999 {
            span.WriteByte('\n')
        }
    }

    flush()

    return runs
}

// Navigation and editing keys use the original PC scan codes.
var special = map[string]int{
    "Enter":      0x1c0d,
    "Escape":     0x011b,
    "Backspace":  0x0e08,
    "Tab":        0x0f09,
    "ArrowUp":    0x4800,
    "ArrowDown":  0x5000,
    "ArrowLeft":  0x4b00,
    "ArrowRight": 0x4d00,
    "Insert":     0x5200,
    "Delete":     0x5300,
    "Home":       0x4700,
    "End":        0x4f00,
    "PageUp":     0x4900,
    "PageDown":   0x5100,
}

// Key packs a CP850 character, scan code and OS/2 shift state. The modifier
// bits are Shift=1, Ctrl=4, Alt=8. Zero denotes an unhandled key.
func Key(name string, mods int) int {
    mods &= 13
    value := special[name]

    if strings.HasPrefix(name, "F") && len(name) > 1 {
        n, err := strconv.Atoi(name[1:])

        if err != nil || n < 1 || n > 10 {
            return 0
        }

        base := 0x3a

        switch {
            case mods & 8 != 0:
                base = 0x67

            case mods & 4 != 0:
                base = 0x5d

            case mods & 1 != 0:
                base = 0x53
        }

        value = (base + n) << 8
    } else if utf8.RuneCountInString(name) == 1 {
        r, _ := utf8.DecodeRuneInString(name)
        ch, ok := charmap.CodePage850.EncodeRune(r)

        if !ok {
            return 0
        }

        upper := unicode.ToUpper(r)
        scan := 0

        if upper >= 'A' && upper <= 'Z' {
            scan = []int{30, 48, 46, 32, 18, 33, 34, 35, 23, 36, 37, 38, 50, 49, 24, 25, 16, 19, 31, 20, 22, 47, 17, 45, 21, 44}[upper - 'A']

            if mods & 8 != 0 {
                ch = 0
            } else if mods & 4 != 0 {
                ch = byte(upper - 'A' + 1)
            }
        } else if ch == ' ' {
            scan = 57
        }

        value = scan << 8 | int(ch)
    }

    if value == 0 {
        return 0
    }

    return value | mods << 16
}
