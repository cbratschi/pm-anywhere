package pm

import (
    "strconv"
    "strings"
)

// ansiEscape starts a sequence the OS/2 text driver consumes before updating video
// memory. Bound each control sequence, including malformed split writes.
const (
    ansiEscape        = '\x1b'
    ansiBell          = '\a'
    ansiTab           = 8   // PC tab stops in character columns.
    ansiSequenceLimit = 96  // Enough for the standard mode and color parameters.
    ansiFirstFinal    = '@' // CSI final bytes occupy 0x40 through 0x7e.
    ansiLastFinal     = '~'
    ansiWrap          = 7  // DECAWM or ANSI.SYS mode =7.
    ansiCursor        = 25 // DECTCEM
    ansiRadix         = 10 // CSI numeric arguments use decimal digits.
    ansiDefault       = 0  // Default or absent CSI argument.
    ansiOrigin        = 1  // CUP positions are one based.
)

// writeTTYByte handles controls and wraps at the last visible column.
// Escape sequences never reach the host terminal or an interpreter.
func (t *terminal) writeTTYByte(cells []byte, pos *int, ch byte) {
    d := &t.display

    if d.ansi == ansiOn && (len(d.sequence) > 0 || ch == ansiEscape) {
        t.escapeByte(cells, pos, ch)

        return
    }

    if !d.graphic {
        switch ch {
            case ansiBell:
                return

            case '\b':
                *pos = max(firstCell, *pos - 1)
                d.pendingWrap = false

                return

            case '\t':
                *pos = min(textCells - 1, (*pos / ansiTab + 1) * ansiTab)
                d.pendingWrap = false

                return

            case '\n':
                *pos += textColumns
                d.pendingWrap = false

                t.scrollTTY(cells, pos)

                return

            case '\r':
                *pos -= *pos % textColumns
                d.pendingWrap = false

                return
        }
    }

    if d.pendingWrap && d.wrap {
        *pos++

        t.scrollTTY(cells, pos)
    }

    offset := *pos * cellBytes
    cells[offset], cells[offset + cellAttribute] = ch, d.color()
    d.pendingWrap = *pos % textColumns == textColumns - 1

    if !d.pendingWrap {
        *pos++
    }
}

// scrollTTY saves the displaced row and clears the newly exposed line.
func (t *terminal) scrollTTY(cells []byte, pos *int) {
    if *pos >= textCells {
        const lineFeedRows = 1 // One row per LF or wrap.

        t.saveRows(cells, lineFeedRows)
        copy(cells, cells[terminalRowBytes:])
        t.display.clearCells(cells, textCells - textColumns, textCells)

        *pos -= textColumns
    }
}

// clearCells fills an exclusive cell range with the current attribute.
func (d *textDisplay) clearCells(cells []byte, first, end int) {
    color := d.color()

    for i := first * cellBytes; i < end * cellBytes; i += cellBytes {
        cells[i], cells[i + cellAttribute] = ' ', color
    }
}

// escapeByte collects a CSI command across calls. Consume character-set
// designations without treating their trailing byte as a printed character.
func (t *terminal) escapeByte(cells []byte, pos *int, ch byte) {
    const introBytes = 2 // ESC followed by '[' or a character-set introducer.

    d := &t.display

    if ch == ansiEscape {
        d.sequence = append(d.sequence[:0], ch)

        return
    }

    d.sequence = append(d.sequence, ch)

    if len(d.sequence) > ansiSequenceLimit {
        d.sequence = nil

        return
    }

    if len(d.sequence) == introBytes {
        switch ch {
            case '[', '(', ')':
                return

            case '7':
                d.saved = *pos

            case '8':
                *pos = d.saved
                d.pendingWrap = false
        }
    } else if d.sequence[1] == '[' {
        if ch < ansiFirstFinal || ch > ansiLastFinal {
            return
        }

        raw := string(d.sequence[introBytes : len(d.sequence) - 1])

        t.controlSequence(cells, pos, raw, ch)
    }

    d.sequence = d.sequence[:0]
}

// controlSequence translates ANSI positions, erasures, modes and colors
// into bounded operations on this guest's text page.
func (t *terminal) controlSequence(cells []byte, pos *int, raw string, command byte) {
    private := strings.HasPrefix(raw, "?") || strings.HasPrefix(raw, "=")

    if private {
        raw = raw[1:]
    }

    fields := strings.Split(raw, ";")
    args := make([]int, len(fields))

    for i, field := range fields {
        if field == "" {
            continue
        }

        value, err := strconv.ParseUint(field, ansiRadix, wordBits)

        if err != nil {
            return
        }

        args[i] = int(value)
    }

    d := &t.display

    if private {
        enabled := command == 'h'

        if enabled || command == 'l' {
            for _, option := range args {
                switch option {
                    case ansiWrap:
                        d.wrap, d.pendingWrap = enabled, false

                    case ansiCursor:
                        t.hidden = !enabled
                }
            }
        }

        return
    }

    row, col := *pos / textColumns, *pos % textColumns
    count := max(ansiOrigin, args[0])

    switch command {
        case 'H', 'f':
            row, col = count - ansiOrigin, firstCell

            if len(args) > 1 {
                col = max(ansiOrigin, args[1]) - ansiOrigin
            }

        case 'A':
            row -= count

        case 'B':
            row += count

        case 'C':
            col += count

        case 'D':
            col -= count

        case 'G':
            col = count - ansiOrigin

        case 'd':
            row = count - ansiOrigin

        case 's':
            d.saved = *pos

            return

        case 'u':
            row, col = d.saved / textColumns, d.saved % textColumns

        case 'J', 'K':
            first, end := firstCell, textCells

            if command == 'K' {
                first, end = row * textColumns, (row + 1) * textColumns
            }

            const (
                eraseThroughCursor = 1
                eraseWhole         = 2
            )

            switch args[0] {
                case ansiDefault:
                    first = *pos

                case eraseThroughCursor:
                    end = *pos + 1

                case eraseWhole:
                    //keep the entire selected range

                default:
                    return
            }

            d.clearCells(cells, first, end)

        case 'X':
            d.clearCells(cells, *pos, min((row + 1) * textColumns, *pos + count))

        case 'm':
            for _, option := range args {
                d.rendition(option)
            }

            return

        default:
            return
    }

    *pos = min(textRows - 1, max(firstCell, row)) * textColumns + min(textColumns - 1, max(firstCell, col))
    d.pendingWrap = false
}

// color resolves reverse and hidden text without destroying the selected
// foreground or background when one mode is cleared.
func (d *textDisplay) color() byte {
    fore, back := d.attribute & colorMask, d.attribute >> backgroundShift

    if d.reverse {
        fore, back = back, fore
    }

    if d.concealed {
        fore = back
    }

    return fore | back << backgroundShift
}

// rendition handles the commonly used SGR parameters, including the
// DOS alternate character set used for PC line-drawing characters.
func (d *textDisplay) rendition(option int) {
    const (
        sgrBright            = 1
        sgrReverse           = 7
        sgrConceal           = 8
        sgrPrimary           = 10
        sgrAlternate         = 11
        sgrNormal            = 22
        sgrPositive          = 27
        sgrVisible           = 28
        sgrForeground        = 30
        sgrDefaultForeground = 39
        sgrBackground        = 40
        sgrDefaultBackground = 49
        sgrBrightForeground  = 90
        sgrBrightBackground  = 100
    )

    //ANSI uses RGB order, VGA encodes the same bits in BGR order
    colors := [...]byte{0, 4, 2, 6, 1, 5, 3, 7}

    switch option {
        case ansiDefault:
            d.attribute, d.reverse, d.concealed, d.graphic = defaultAttribute, false, false, false

        case sgrBright:
            d.attribute |= brightBit

        case sgrNormal:
            d.attribute &^= brightBit

        case sgrReverse, sgrPositive:
            d.reverse = option == sgrReverse

        case sgrConceal, sgrVisible:
            d.concealed = option == sgrConceal

        case sgrPrimary, sgrAlternate:
            d.graphic = option == sgrAlternate

        case sgrDefaultForeground:
            d.attribute = d.attribute &^ colorMask | defaultAttribute

        case sgrDefaultBackground:
            d.attribute &= colorMask

        default:
            switch {
                case option >= sgrForeground && option < sgrForeground + len(colors):
                    d.attribute = d.attribute &^ (colorMask &^ brightBit) | colors[option - sgrForeground]

                case option >= sgrBackground && option < sgrBackground + len(colors):
                    d.attribute = d.attribute & colorMask | colors[option - sgrBackground] << backgroundShift

                case option >= sgrBrightForeground && option < sgrBrightForeground + len(colors):
                    d.attribute = d.attribute &^ colorMask | brightBit | colors[option - sgrBrightForeground]

                case option >= sgrBrightBackground && option < sgrBrightBackground + len(colors):
                    d.attribute = d.attribute & colorMask | (brightBit | colors[option - sgrBrightBackground]) << backgroundShift
            }
    }
}
