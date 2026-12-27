package pm

import (
    "sync"

    "pmanywhere/internal/pmfont"
)

// The virtual text adapter exposes a single CP850 page of character and
// attribute pairs. All addresses, including the linear buffer, are guest-only.
const (
    textColumns      = 80
    textRows         = 25
    textCells        = textColumns * textRows
    textBytes        = textCells * cellBytes
    cellBytes        = 2             // Character followed by its attribute.
    cellAttribute    = 1             // Offset of the color byte in a cell.
    defaultAttribute = 7             // Light gray on black.
    vioHandle        = 0             // The current text display is the only virtual screen group.
    fontWidth        = 8             // Pixels per fixed-width glyph.
    fontHeight       = 16            // Pixel rows per glyph.
    firstCell        = 0             // Origin of the visible text page.
    noCursor         = -1            // Cursor hidden or position not yet set.
    cursorInfoBytes  = 4 * wordBytes // VIOCURSORINFO.yStart, cEnd, cx and attr.
)

// resetVideo clears the text screen to light gray on black.
func (m *Machine) resetVideo() {
    cells := make([]byte, textBytes)

    for i := 0; i < len(cells); i += 2 {
        cells[i], cells[i + 1] = ' ', 7
    }

    m.write(video, cells)
}

// videoCall handles the text-mode VIO interface. Mode changes are limited
// to the fixed 80 by 25 display used by both native and browser terminals.
func (m *Machine) videoCall(api string, a farArgs) int {
    device := m.console

    if a.word(0) != 0 {
        return rcVIOInvalidHandle
    }

    switch api {
        case "VioGetMode", "VioSetMode", "VioGetConfig", "VioGetFont":
            return m.videoInfo(api, a)

        case "VioGetBuf":
            m.words(m.farPointer(a, 6), m.tilePointer(video))
            m.putShort(m.farPointer(a, 2), textBytes)

        case "VioShowBuf":
            //the mapped buffer is already visible at the next host yield
            if a.word(4) + a.word(2) > textBytes {
                return rcVIOInvalidLength
            }

        case "VioGetCurType":
            data := device.cursorType

            m.write(m.farPointer(a, 2), data[:])

        case "VioSetCurType":
            data := m.read(m.farPointer(a, 2), 8)
            device.hidden = le.Uint16(data[6:]) == 0xffff

            copy(device.cursorType[:], data)

        case "VioGetCurPos":
            pos := max(0, device.cursor)

            m.putShort(m.farPointer(a, 2), pos % textColumns)
            m.putShort(m.farPointer(a, 6), pos / textColumns)

        case "VioSetCurPos":
            if a.word(4) >= textRows {
                return rcVIORow
            }

            if a.word(2) >= textColumns {
                return rcVIOCol
            }

            device.cursor = a.word(4) * textColumns + a.word(2)

        case "VioPopUp":
            if device.popup != nil {
                return rcVIOExistingPopup
            }

            flags := le.Uint16(m.read(m.farPointer(a, 2), 2))

            if flags &^ 3 != 0 {
                return rcVIOInvalidMask
            }

            device.savedCursor = device.cursor
            device.popup = m.read(video, textBytes)

            if flags & 2 == 0 {
                device.cursor = 0

                m.resetVideo()
            }

        case "VioEndPopUp":
            if device.popup == nil {
                return rcVIONoPopup
            }

            m.write(video, device.popup)

            device.popup = nil
            device.cursor = device.savedCursor

        case "VioWrtTTY":
            data := m.read(m.farPointer(a, 4), a.word(2))

            m.videoTTY(data)

        case "VioScrollUp":
            return m.scrollVideo(a)

        case "VioWrtCharStrAtt", "VioWrtNAttr", "VioReadCellStr":
            return m.videoCells(api, a)

        default:
            return rcVIOMode
    }

    return 0
}

// vioGetBuf returns the private text buffer as a far address and byte count.
func (m *Machine) vioGetBuf(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    length := m.popPointer(&a)
    address := m.popPointer(&a)

    m.words(address, m.tilePointer(video))
    m.putShort(length, textBytes)

    return rcOK
}

// vioShowBuf checks that a visible byte range fits the virtual page.
func (m *Machine) vioShowBuf(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    count := a.popWord()
    start := a.popWord()

    //the mapped buffer is already visible at the next host yield
    if start + count > textBytes {
        return rcVIOInvalidLength
    }

    return rcOK
}

// vioGetCurType copies the packed VIOCURSORINFO to guest memory.
func (m *Machine) vioGetCurType(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    data := m.console.cursorType

    m.write(m.popPointer(&a), data[:])

    return rcOK
}

// vioSetCurType changes the cursor shape and visibility from VIOCURSORINFO.
func (m *Machine) vioSetCurType(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    const (
        visibilityOffset = 3 * wordBytes // attr follows yStart, cEnd and cx.
        invisible        = 0xffff        // VIO uses all bits set to suppress the cursor.
    )

    data := m.read(m.popPointer(&a), len(m.console.cursorType))
    m.console.hidden = le.Uint16(data[visibilityOffset:]) == invisible

    copy(m.console.cursorType[:], data)

    return rcOK
}

// vioGetCurPos writes the cursor column and row as separate guest words.
func (m *Machine) vioGetCurPos(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    pos := max(firstCell, m.console.cursor)

    m.putShort(m.popPointer(&a), pos % textColumns)
    m.putShort(m.popPointer(&a), pos / textColumns)

    return rcOK
}

// vioSetCurPos moves the cursor to a valid zero-based text cell.
func (m *Machine) vioSetCurPos(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    col := a.popWord()
    row := a.popWord()

    if row >= textRows {
        return rcVIORow
    }

    if col >= textColumns {
        return rcVIOCol
    }

    m.console.cursor = row * textColumns + col

    return rcOK
}

// vioPopUp saves the display, clearing it for an opaque popup only.
func (m *Machine) vioPopUp(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    const (
        popupWait   = 0x01 // Popup wait option.
        transparent = 0x02 // Preserve visible cells behind the popup.
    )

    device := m.console

    if device.popup != nil {
        return rcVIOExistingPopup
    }

    flags := le.Uint16(m.read(m.popPointer(&a), wordBytes))

    if flags &^ (popupWait | transparent) != 0 {
        return rcVIOInvalidMask
    }

    device.savedCursor = device.cursor
    device.popup = m.read(video, textBytes)

    if flags & transparent == 0 {
        device.cursor = firstCell

        m.resetVideo()
    }

    return rcOK
}

// vioEndPopUp restores the saved text page and cursor position.
func (m *Machine) vioEndPopUp(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    device := m.console

    if device.popup == nil {
        return rcVIONoPopup
    }

    m.write(video, device.popup)

    device.popup = nil
    device.cursor = device.savedCursor

    return rcOK
}

// vioWrtTTY writes a byte stream using the terminal control characters.
func (m *Machine) vioWrtTTY(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    count := a.popWord()
    data := m.read(m.popPointer(&a), count)

    m.videoTTY(data)

    return rcOK
}

// videoInfo respects the caller's structure length and never publishes a
// host pointer. A VIO font request reads glyphs from the bundled fixed face.
func (m *Machine) videoInfo(api string, a farArgs) int {
    addr := m.farPointer(a, 2)

    if addr == 0 {
        return rcVIOPointer
    }

    size := int(le.Uint16(m.read(addr, 2)))

    if size < 4 {
        return rcVIOInvalidLength
    }

    var data [34]byte

    le.PutUint16(data[:], uint16(size))

    switch api {
        case "VioGetMode":
            copy(data[2:], []byte{1, 4, 80, 0, 25, 0, 128, 2, 144, 1, 1, 1})
            le.PutUint32(data[14:], uint32(m.tilePointer(video)))
            le.PutUint32(data[18:], textBytes)
            le.PutUint32(data[22:], textBytes)
            le.PutUint32(data[26:], textBytes)

        case "VioSetMode":
            if size < 8 {
                return rcVIOInvalidLength
            }

            mode := farArgs(m.read(addr, 8))

            if mode[2] & 2 != 0 || mode.word(4) != textColumns || mode.word(6) != textRows {
                return rcVIOMode
            }

            m.resetVideo()

            m.console.cursor = 0

            return 0

        case "VioGetConfig":
            if a.word(6) > 1 {
                return rcVIOInvalidParams
            }

            data[2], data[4] = 3, 3

            le.PutUint32(data[6:], 256 * 1024)
            le.PutUint32(data[16:], textBytes)
            le.PutUint32(data[20:], textBytes)
            le.PutUint32(data[24:], textBytes)

            size = min(size, 32)

        case "VioGetFont":
            if size < 14 {
                return rcVIOInvalidLength
            }

            info := farArgs(m.read(addr, 14))

            if info.word(2) > 1 {
                return rcVIOFont
            }

            font := terminalFont()
            out := m.farPointer(info, 8)

            m.putShort(addr + 4, 8)
            m.putShort(addr + 6, 16)
            m.putShort(addr + 12, len(font))

            if out != 0 {
                if info.word(12) < len(font) {
                    return rcVIOInvalidLength
                }

                m.write(out, font)
            }

            return 0
    }

    m.write(addr, data[:min(size, len(data))])

    return 0
}

// vioInfoHeader is the length and first option word common to VIO queries.
const vioInfoHeader = 2 * wordBytes

// modeTypeOffset and the following fields form the shared VIOMODEINFO
// prefix used by VioGetMode and VioSetMode. The two byte flags precede col.
const (
    modeTypeOffset    = wordBytes
    modeColorOffset   = modeTypeOffset + 1
    modeColumnsOffset = modeColorOffset + 1
    modeRowsOffset    = modeColumnsOffset + wordBytes
    modePrefix        = modeRowsOffset + wordBytes
)

// terminalFont caches one read-only copy of the screen font across VIO sessions.
var terminalFont = sync.OnceValue(rasterizeTerminalFont)

// rasterizeTerminalFont packs each printable CP850 glyph into sixteen rows
// with the leftmost column in the high bit. Control codes remain blank.
func rasterizeTerminalFont() []byte {
    var painter pmfont.Painter

    face := pmfont.Face{Mono: true, Em: 13}
    data := make([]byte, 256 * 16)

    for code := 32; code < 256; code++ {
        glyph := painter.Draw(face, decode([]byte{byte(code)}), 0xffffff, 96, 8)

        for y := 0; y < 16; y++ {
            for x := 0; x < 8; x++ {
                if glyph.RGBAAt(x, y).A >= 96 {
                    data[16 * code + y] |= 0x80 >> x
                }
            }
        }
    }

    return data
}

// videoCells reads or modifies contiguous cells without wrapping beyond
// the last row. Character counts and interleaved byte counts are distinct.
func (m *Machine) videoCells(api string, a farArgs) int {
    start := 2

    if api == "VioWrtCharStrAtt" {
        start = 6
    }

    col, row := a.word(start), a.word(start + 2)

    if row >= textRows {
        return rcVIORow
    }

    if col >= textColumns {
        return rcVIOCol
    }

    offset := row * textColumns + col
    addr := video + offset * 2
    left := textCells - offset

    if api == "VioReadCellStr" {
        length := m.farPointer(a, 6)
        n := min(left * 2, int(le.Uint16(m.read(length, 2)))) &^ 1

        m.write(m.farPointer(a, 10), m.read(addr, n))
        m.putShort(length, n)

        return 0
    }

    n := min(left, a.word(start + 4))
    cells := m.read(addr, 2 * n)

    var attr byte

    if api == "VioWrtCharStrAtt" {
        text := m.read(m.farPointer(a, 12), n)
        attr = m.read(m.farPointer(a, 2), 1)[0]

        for i, c := range text {
            cells[2 * i] = c
        }

        if m.term == nil {
            if len(m.outputBytes) > 0 && (row != m.row || col == 0) {
                m.output([]byte{'\n'})
            }

            m.row = row

            m.output(text)
        }
    } else {
        attr = m.read(m.farPointer(a, 8), 1)[0]
    }

    for i := range n {
        cells[2 * i + 1] = attr
    }

    m.write(addr, cells)

    return 0
}

// scrollVideo scrolls an inclusive text rectangle, filling vacated cells
// with the supplied character and attribute. A zero count clears the area.
func (m *Machine) scrollVideo(a farArgs) int {
    top, left := a.word(14), a.word(12)
    bottom, right := min(textRows - 1, a.word(10)), min(textColumns - 1, a.word(8))
    lines := a.word(6)

    if left > right || top > bottom {
        return rcVIOInvalidParams
    }

    if lines == 0 {
        lines = bottom - top + 1
    }

    fill := m.read(m.farPointer(a, 2), 2)
    page := m.read(video, textBytes)

    for row := top; row <= bottom; row++ {
        for col := left; col <= right; col++ {
            index := 2 * (row * textColumns + col)
            source := fill

            if row + lines <= bottom {
                source = page[index + 2 * lines * textColumns:]
            }

            page[index], page[index + 1] = source[0], source[1]
        }
    }

    m.write(video, page)

    return 0
}

// videoRun locates a contiguous run without wrapping beyond the last row.
// The available count is in cells, independent of the caller's byte count.
func videoRun(row, col int) (addr, left, code int) {
    if row >= textRows {
        return nullPointer, 0, rcVIORow
    }

    if col >= textColumns {
        return nullPointer, 0, rcVIOCol
    }

    offset := row * textColumns + col

    return video + offset * cellBytes, textCells - offset, rcOK
}

// vioReadCellStr copies whole character and attribute pairs and reports bytes read.
func (m *Machine) vioReadCellStr(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    col := a.popWord()
    row := a.popWord()
    addr, left, code := videoRun(row, col)

    if code != rcOK {
        return code
    }

    length := m.popPointer(&a)
    capacity := int(le.Uint16(m.read(length, wordBytes)))
    count := min(left, capacity / cellBytes) * cellBytes

    m.write(m.popPointer(&a), m.read(addr, count))
    m.putShort(length, count)

    return rcOK
}

// vioWrtNAttr changes only the attribute of each cell in the requested run.
func (m *Machine) vioWrtNAttr(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    col := a.popWord()
    row := a.popWord()
    addr, left, code := videoRun(row, col)

    if code != rcOK {
        return code
    }

    count := min(left, a.popWord())
    cells := m.read(addr, count * cellBytes)
    attr := m.read(m.popPointer(&a), 1)[0]

    for i := range count {
        cells[i * cellBytes + cellAttribute] = attr
    }

    m.write(addr, cells)

    return rcOK
}

// vioWrtCharStrAtt writes text with one attribute, mirroring redirected output.
func (m *Machine) vioWrtCharStrAtt(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    attribute := m.popPointer(&a)
    col := a.popWord()
    row := a.popWord()
    addr, left, code := videoRun(row, col)

    if code != rcOK {
        return code
    }

    count := min(left, a.popWord())
    cells := m.read(addr, count * cellBytes)
    text := m.read(m.popPointer(&a), count)
    attr := m.read(attribute, 1)[0]

    for i, ch := range text {
        cells[i * cellBytes], cells[i * cellBytes + cellAttribute] = ch, attr
    }

    if m.term == nil {
        if len(m.outputBytes) > 0 && (row != m.row || col == 0) {
            m.output([]byte{'\n'})
        }

        m.row = row

        m.output(text)
    }

    m.write(addr, cells)

    return rcOK
}

// vioScrollUp scrolls an inclusive cell rectangle, filling vacated rows.
func (m *Machine) vioScrollUp(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    const clearArea = 0 // A zero line count requests a full clear.

    fillAddress := m.popPointer(&a)
    lines := a.popWord()
    right := min(textColumns - 1, a.popWord())
    bottom := min(textRows - 1, a.popWord())
    left := a.popWord()
    top := a.popWord()

    if left > right || top > bottom {
        return rcVIOInvalidParams
    }

    if lines == clearArea {
        lines = bottom - top + 1
    }

    fill := m.read(fillAddress, cellBytes)
    page := m.read(video, textBytes)

    for row := top; row <= bottom; row++ {
        for col := left; col <= right; col++ {
            index := cellBytes * (row * textColumns + col)
            source := fill

            if row + lines <= bottom {
                source = page[index + cellBytes * lines * textColumns:]
            }

            page[index], page[index + cellAttribute] = source[0], source[1]
        }
    }

    m.write(video, page)

    return rcOK
}

// videoTTY interprets common teletype controls on the screen and preserves
// the original byte stream when console output has been redirected.
func (m *Machine) videoTTY(data []byte) {
    page := m.read(video, textBytes)
    pos := max(0, m.console.cursor)

    if m.term == nil {
        m.output(data)
    }

    for _, ch := range data {
        switch ch {
            case 7:
                continue

            case 8:
                pos = max(0, pos - 1)

            case 9:
                pos = (pos + 8) &^ 7

            case 10:
                pos += textColumns

            case 13:
                pos -= pos % textColumns

            default:
                page[pos * 2] = ch

                pos++
        }

        if pos >= textCells {
            copy(page, page[2 * textColumns:])

            for i := textBytes - 2 * textColumns; i < textBytes; i += 2 {
                page[i], page[i + 1] = ' ', 7
            }

            pos -= textColumns
        }
    }

    m.console.cursor = pos

    m.write(video, page)
}
