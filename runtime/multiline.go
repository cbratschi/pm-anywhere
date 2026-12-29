package pm

import (
    "strings"

    "pmanywhere/internal/pmfont"
)

// defaultMLELimit fits a USHORT until the caller sends MLM_SETTEXTLIMIT.
// The sandbox limits the text and every import buffer to one MiB.
const (
    defaultMLELimit = wordMask
    maxMLEBytes     = 1 << 20
)

// multiline holds the text and transfer buffer of a PM multi-line entry field.
// Selection and insertion positions count bytes in the guest code page.
type multiline struct {
    text             string
    limit            int
    buffer, capacity int // Guest address and usable bytes for MLM_IMPORT and MLM_EXPORT.
    start, end       int
    top              int            // Byte offset of the first visible character.
    left             int            // Horizontal origin in logical pels.
    reveal           bool           // Show the caret after a programmatic edit or selection.
    rows             *multilineRows // Cached CP850 row starts and widths for this text and font.
    readonly         bool
    changed          bool
    format           int                // Guest import and export format selector.
    undo             *multilineRevision // One PM edit, including the selection before it.
}

// lineOffset maps an MLE line number to its byte position or the text end.
func (e *multiline) lineOffset(line int) int {
    if line < 0 {
        line = strings.Count(e.text[:e.end], "\n")
    }

    offset := 0

    for range line {
        delta := strings.IndexByte(e.text[offset:], '\n')

        if delta < 0 {
            return len(e.text)
        }

        offset += delta + 1
    }

    return offset
}

// multilineEntry initializes the state shared by the PM messages, window
// text functions and host editor of a WC_MLE.
func (m *Machine) multilineEntry(h int) *multiline {
    if m.entries == nil {
        m.entries = make(map[int]*multiline)
    }

    e := m.entries[h]

    if e == nil {
        e = &multiline{limit: defaultMLELimit, readonly: m.values[pair{h, qwlStyle}] & mlsReadOnly != 0}

        if text := m.titles[h]; text != "" {
            e.text, _ = singleBytePages[m.queueEncoding()].NewEncoder().String(text)
        }

        m.entries[h] = e
    }

    return e
}

// multilineMessage implements text transfers and navigation on a WC_MLE.
// Only the explicit guest buffer is read. Text is retained across refreshes.
func (m *Machine) multilineMessage(h, msg, a, b int) int {
    e := m.multilineEntry(h)
    size := len(e.text)
    pos := int(int32(a))

    if pos < 0 {
        pos = e.end
    }

    pos = min(pos, size)

    switch msg {
        case mlmSetTextLimit:
            e.limit = min(maxMLEBytes, max(size, a))

        case mlmQueryTextLimit:
            return e.limit

        case mlmQueryFont: // MLM_QUERYFONT
            return m.queryEntryFont(h, a)

        case mlmSetFont: // MLM_SETFONT
            if a == 0 || m.word(a) & wordMask < 56 {
                return 0
            }

            m.fonts[pair{h, 0}] = m.fontAttributes(a, m.face(h).Size())

            return 1

        case mlmSetFormatRect, mlmEnableRefresh, mlmDisableRefresh:
            //the host paints at the next idle boundary
            return 1

        case mlmSetWrap:
            var wrap int

            if a != pmFalse {
                wrap = mlsWordWrap
            }

            m.setWindowStyle(h, wrap, mlsWordWrap)

            e.reveal = true

        case mlmQueryWrap:
            return guestBool(m.values[pair{h, qwlStyle}] & mlsWordWrap != 0)

        case mlmSetReadOnly:
            e.readonly = a != 0

        case mlmQueryReadOnly:
            if !e.readonly {
                return 0
            }

        case mlmQueryChanged:
            if !e.changed {
                return 0
            }

        case mlmSetChanged:
            e.changed = a != 0

        case mlmQueryLineCount:
            return 1 + strings.Count(e.text, "\n")

        case mlmCharFromLine:
            return e.lineOffset(int(int32(a)))

        case mlmLineFromChar:
            return strings.Count(e.text[:pos], "\n")

        case mlmQueryLineLength, mlmQueryFormatLineLength:
            start := strings.LastIndexByte(e.text[:pos], '\n') + 1
            end, _, _ := strings.Cut(e.text[start:], "\n")

            return len(end)

        case mlmQueryTextLength, mlmQueryFormatTextLength:
            return size

        case mlmFormat:
            e.format = a

        case mlmSetImportExport:
            e.buffer = a
            e.capacity = min(max(0, b), maxMLEBytes)

        case mlmQueryImportExport:
            if a != nullPointer {
                m.words(a, e.buffer)
            }

            if b != nullPointer {
                m.words(b, e.capacity)
            }

            return e.capacity

        case mlmImport:
            if a == 0 || e.buffer == 0 || b <= 0 {
                return 0
            }

            start := int(int32(m.word(a)))

            if start < 0 {
                start = e.end
            }

            n := min(b, e.capacity, e.limit - size)

            if n <= 0 || start > size {
                return 0
            }

            text := string(m.read(e.buffer, n))
            e.text = e.text[:start] + text + e.text[start:]
            e.start = start + n
            e.end = e.start
            e.changed = true
            e.undo = nil
            e.reveal = true

            m.words(a, e.end)

            return n

        case mlmExport:
            if a == 0 || b == 0 || e.buffer == 0 {
                return 0
            }

            start := int(int32(m.word(a)))

            if start < 0 {
                start = e.end
            }

            if start > size {
                return 0
            }

            n := min(e.capacity, max(0, m.word(b)), size - start)

            if n != 0 {
                m.write(e.buffer, []byte(e.text[start:start + n]))
            }

            m.words(a, start + n)
            m.words(b, n)

            return n

        case mlmDelete:
            n := min(max(0, b), size - pos)

            if n > 0 {
                m.replaceMultiline(h, e, pos, pos + n, "")
            }

            return n

        case mlmSetSel:
            e.start = pos
            e.end = int(int32(b))
            e.reveal = true

            if e.end < 0 || e.end > size {
                e.end = size
            }

        case mlmQuerySel:
            return e.querySelection(a)

        case mlmQuerySelText:
            first, last := e.selection()

            if a != nullPointer {
                m.write(a, append([]byte(e.text[first:last]), stringTerminator))
            }

            return last - first

        case mlmQueryUndo:
            return guestBool(e.undo != nil)

        case mlmResetUndo:
            available := e.undo != nil
            e.undo = nil

            return guestBool(available)

        case mlmUndo:
            return m.undoMultiline(h, e)

        case mlmInsert, mlmClear, mlmCut, mlmCopy, mlmPaste:
            return m.multilineCommand(h, e, msg, a)

        case mlmSearch:
            return m.searchMultiline(h, e, a, b)

        case mlmQueryFirstChar:
            return e.top

        case mlmSetFirstChar:
            e.top = pos
            e.reveal = false

        default:
            return 0
    }

    return 1
}

// queryEntryFont returns the current MLE font as a 32-bit OS/2 FATTRS.
// A guest can change the selection flags and pass the record to MLM_SETFONT.
func (m *Machine) queryEntryFont(h, addr int) int {
    if addr == 0 {
        return 0
    }

    f := m.face(h)
    metrics := f.Metrics()
    flags := 0

    if f.Italic {
        flags |= 1
    }

    if f.Underscore {
        flags |= 2
    }

    if f.Bold {
        flags |= 32
    }

    m.words(addr, 56 | flags << 16, m.matchedFonts.match(f))
    m.write(addr + 8, make([]byte, 32))
    m.putText(addr + 8, f.Name, 32)
    m.words(addr + 40, 850 << 16, metrics.Height(), metrics.Average, 0)

    return 1
}

// drawEntry preserves the guest's initial top position while sharing
// wrapping, brush colors and cell origins with the active editor.
func (v *ClientView) drawEntry(e *multiline, c dialogItem, f pmfont.Face, x, y int, colors editorColors) {
    const dark = 0x555555 // Standard PM recessed field shadow.

    v.fillControl(x, y, c.W, c.H, colors.paper)
    v.controlEdge(x, y, c.W, c.H, dark, pmColor(clrWhite))

    if e == nil {
        return
    }

    wrap := 0

    if c.Style & mlsWordWrap != 0 {
        wrap = max(1, c.W - 2 * mleInsetX)
    }

    rows := e.indexRows(f.Metrics(), wrap)
    rows.page = TextViewport{
        Width:     c.W,
        Height:    c.H,
        RowHeight: f.Metrics().Height(),
        TopRow:    rows.row(e.top),
        First:     e.hostOffset(e.top),
        TextWidth: rows.widest,
    }

    rows.drawRows(v, c, f, x, y, colors.ink)
}
