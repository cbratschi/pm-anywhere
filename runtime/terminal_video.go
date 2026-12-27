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

    for i := 0; i < len(cells); i += cellBytes {
        cells[i], cells[i + cellAttribute] = ' ', defaultAttribute
    }

    m.write(video, cells)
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

// videoInfo checks a length-prefixed VIO structure without publishing
// host pointers. The caller selects the minimum readable guest layout.
func (m *Machine) videoInfo(a *farArgs, minimum int) (addr, size, code int) {
    if a.popWord() != vioHandle {
        return nullPointer, 0, rcVIOInvalidHandle
    }

    addr = m.popPointer(a)

    if addr == nullPointer {
        return nullPointer, 0, rcVIOPointer
    }

    size = int(le.Uint16(m.read(addr, wordBytes)))

    if size < minimum {
        return addr, size, rcVIOInvalidLength
    }

    return addr, size, rcOK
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

// vioGetMode reports the fixed text page in the caller's VIOMODEINFO.
func (m *Machine) vioGetMode(a farArgs) int {
    const (
        modeSize        = 34                      // Packed VIOMODEINFO bytes including the extension field.
        pixelWidth      = modePrefix              // VIOMODEINFO.hres in pixels.
        pixelHeight     = pixelWidth + wordBytes  // vres in pixels.
        formatOffset    = pixelHeight + wordBytes // fmt_ID.
        attributeOffset = formatOffset + 1        // attrib, bytes per cell attribute.
        bufferOffset    = attributeOffset + 1     // buf_addr after the display geometry.
        textAdapter     = 0x01                    // VGMT_OTHER.
        palette16       = 0x04                    // COLORS_16.
        textFormat      = 1                       // Standard interleaved text mode.
        attributeBytes  = 1                       // One foreground/background byte per character.
        bufferLength    = 18                      // buf_length in bytes.
        fullLength      = 22                      // full_length in bytes.
        partialLength   = 26                      // partial_length in bytes.
    )

    addr, size, code := m.videoInfo(&a, vioInfoHeader)

    if code != rcOK {
        return code
    }

    var data [modeSize]byte

    le.PutUint16(data[:], uint16(size))

    data[modeTypeOffset], data[modeColorOffset] = textAdapter, palette16

    le.PutUint16(data[modeColumnsOffset:], textColumns)
    le.PutUint16(data[modeRowsOffset:], textRows)
    le.PutUint16(data[pixelWidth:], textColumns * fontWidth)
    le.PutUint16(data[pixelHeight:], textRows * fontHeight)

    data[formatOffset], data[attributeOffset] = textFormat, attributeBytes

    le.PutUint32(data[bufferOffset:], uint32(m.tilePointer(video)))
    le.PutUint32(data[bufferLength:], textBytes)
    le.PutUint32(data[fullLength:], textBytes)
    le.PutUint32(data[partialLength:], textBytes)
    m.write(addr, data[:min(size, len(data))])

    return rcOK
}

// vioSetMode accepts only the text mode shared by native and web terminals.
func (m *Machine) vioSetMode(a farArgs) int {
    const graphicsMode = 0x02 // VGMT_GRAPHICS is unavailable on the text adapter.

    addr, _, code := m.videoInfo(&a, modePrefix)

    if code != rcOK {
        return code
    }

    mode := farArgs(m.read(addr, modePrefix))

    if mode[modeTypeOffset] & graphicsMode != 0 ||
        mode.word(modeColumnsOffset) != textColumns ||
        mode.word(modeRowsOffset) != textRows {
        return rcVIOMode
    }

    m.resetVideo()

    m.console.cursor = firstCell

    return rcOK
}

// vioGetConfig writes the supported VIOCONFIGINFO fields within the supplied size.
func (m *Machine) vioGetConfig(a farArgs) int {
    const (
        configBytes   = 32        // Maximum VIOCONFIGINFO returned by this device.
        lastDisplay   = 1         // Current or primary display query.
        adapterOffset = 2         // VIOCONFIGINFO.adapter
        displayOffset = 4         // VIOCONFIGINFO.display
        memoryOffset  = 6         // VIOCONFIGINFO.cbMemory
        bufferOffset  = 16        // Logical buffer size in bytes.
        fullOffset    = 20        // Full buffer save size in bytes.
        partialOffset = 24        // Partial buffer save size in bytes.
        adapter       = 3         // Virtual VGA adapter identifier.
        display       = 3         // Virtual color display identifier.
        videoMemory   = 256 << 10 // Advertise 256 KiB of adapter memory.
    )

    addr, size, code := m.videoInfo(&a, vioInfoHeader)

    if code != rcOK {
        return code
    }

    if a.popWord() > lastDisplay {
        return rcVIOInvalidParams
    }

    var data [configBytes]byte

    le.PutUint16(data[:], uint16(size))

    data[adapterOffset], data[displayOffset] = adapter, display

    le.PutUint32(data[memoryOffset:], videoMemory)
    le.PutUint32(data[bufferOffset:], textBytes)
    le.PutUint32(data[fullOffset:], textBytes)
    le.PutUint32(data[partialOffset:], textBytes)
    m.write(addr, data[:min(size, len(data))])

    return rcOK
}

// vioGetFont returns fixed-face glyphs and the byte count required for them.
func (m *Machine) vioGetFont(a farArgs) int {
    const (
        typeOffset    = 2  // VIOFONTINFO.type
        widthOffset   = 4  // cxCell
        heightOffset  = 6  // cyCell
        dataOffset    = 8  // pbData, a packed far pointer.
        sizeOffset    = 12 // cbData
        fontInfoBytes = sizeOffset + wordBytes
        lastFontType  = 1 // Current or default font.
    )

    addr, _, code := m.videoInfo(&a, fontInfoBytes)

    if code != rcOK {
        return code
    }

    info := farArgs(m.read(addr, fontInfoBytes))

    if info.word(typeOffset) > lastFontType {
        return rcVIOFont
    }

    font := terminalFont()
    out := m.farPointer(info, dataOffset)

    m.putShort(addr + widthOffset, fontWidth)
    m.putShort(addr + heightOffset, fontHeight)
    m.putShort(addr + sizeOffset, len(font))

    if out != nullPointer {
        if info.word(sizeOffset) < len(font) {
            return rcVIOInvalidLength
        }

        m.write(out, font)
    }

    return rcOK
}

// terminalFont caches one read-only copy of the screen font across VIO sessions.
var terminalFont = sync.OnceValue(rasterizeTerminalFont)

// rasterizeTerminalFont packs each printable CP850 glyph into sixteen rows
// with the leftmost column in the high bit. Control codes remain blank.
func rasterizeTerminalFont() []byte {
    const (
        characterCount = 1 << byteBits        // A complete single-byte code page.
        firstPrintable = ' '                  // Lower codes are reserved for control characters.
        terminalEm     = 13                   // Logical em size fitting the 16-pixel text row.
        whiteInk       = 0xffffff             // Opaque RGB white for the coverage mask.
        minCoverage    = 96                   // Alpha cutoff that retains thin strokes in a one-bit glyph.
        firstColumn    = 1 << (fontWidth - 1) // Leftmost pixel occupies the high bit.
    )

    var painter pmfont.Painter

    face := pmfont.Face{Mono: true, Em: terminalEm}
    data := make([]byte, characterCount * fontHeight)

    for code := int(firstPrintable); code < characterCount; code++ {
        text := decode([]byte{byte(code)})
        glyph := painter.Draw(face, text, whiteInk, rasterDPI, fontWidth)

        for y := range fontHeight {
            for x := range fontWidth {
                if glyph.RGBAAt(x, y).A >= minCoverage {
                    data[fontHeight * code + y] |= firstColumn >> x
                }
            }
        }
    }

    return data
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
