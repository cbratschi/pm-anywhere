package pm

import (
    "strings"

    "pmanywhere/internal/pmfont"
)

// defaultMLELimit caps a new multiline entry at 65,535 guest bytes so
// its length fits in a USHORT until the caller sends MLM_SETTEXTLIMIT.
const defaultMLELimit = wordMask

// multiline holds the text and transfer buffer of a PM multi-line entry field.
// Selection and insertion positions count bytes in the guest code page.
type multiline struct {
    text             string
    limit            int
    buffer, capacity int // Guest address and usable bytes for MLM_IMPORT and MLM_EXPORT.
    start, end       int
    top              int // Byte offset of the first visible character.
    readonly         bool
    changed          bool
    format           int // Guest import and export format selector.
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

// multilineMessage implements text transfers and navigation on a WC_MLE.
// Only the explicit guest buffer is read. Text is retained across refreshes.
func (m *Machine) multilineMessage(h, msg, a, b int) int {
    if m.entries == nil {
        m.entries = make(map[int]*multiline)
    }

    e := m.entries[h]

    if e == nil {
        e = &multiline{limit: defaultMLELimit, readonly: m.values[pair{h, qwlStyle}] & mlsReadOnly != 0}
        m.entries[h] = e
    }

    size := len(e.text)
    pos := int(int32(a))

    if pos < 0 {
        pos = e.end
    }

    pos = min(pos, size)

    switch msg {
        case mlmSetTextLimit:
            e.limit = min(1 << 20, max(size, a))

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
            e.capacity = min(max(0, b), 1 << 20)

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

            e.text = e.text[:pos] + e.text[pos + n:]
            e.top = min(e.top, len(e.text))
            e.start = min(e.start, len(e.text))
            e.end = min(e.end, len(e.text))

            return n

        case mlmSetSel:
            e.start = pos
            e.end = int(int32(b))

            if e.end < 0 || e.end > size {
                e.end = size
            }

        case mlmQuerySel:
            if a == 1 {
                return min(e.start, e.end)
            }

            return max(e.start, e.end)

        case mlmQueryFirstChar:
            return e.top

        case mlmSetFirstChar:
            e.top = pos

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

// drawEntry clips the visible lines to the guest's text rectangle.
func (v *ClientView) drawEntry(e *multiline, c dialogItem, f pmfont.Face, x, y int) {
    v.fillControl(x, y, c.W, c.H, 0xffffff)
    v.controlEdge(x, y, c.W, c.H, 0x555555, 0xffffff)

    if e == nil {
        return
    }

    height := max(1, f.Metrics().Height())
    end := y + c.H - 2
    y += 2
    text := e.text[e.top:]

    if c.Style & mlsWordWrap != 0 {
        //MLS_WORDWRAP reflows text within the visible entry rectangle
        c.W = max(1, c.W - 6)
        c.H = max(1, end - y)

        v.wrapStatic(c, decode([]byte(text)), f, x + 3, y)

        return
    }

    for text != "" && y + height <= end {
        line, rest, _ := strings.Cut(text, "\n")
        value := strings.ReplaceAll(decode([]byte(strings.TrimRight(line, "\r"))), "\t", "    ")

        v.Runs = append(v.Runs, TextRun{
            Window:    c.Handle,
            X:         x + 3,
            Y:         y,
            Text:      value,
            Color:     -1,
            Font:      f,
            clipWidth: max(1, c.W - 6),
        })

        text = rest
        y += height
    }
}
