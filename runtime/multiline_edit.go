package pm

// The MLFQS_* selectors choose a packed USHORT range or a full insertion
// point. The anchor can follow the cursor after a backwards selection.
const (
    mlfqsMinMaxSel = 0
    mlfqsMinSel    = 1
    mlfqsMaxSel    = 2
    mlfqsAnchorSel = 3
    mlfqsCursorSel = 4
)

// mlnVScroll and related notifications occupy the high word of WM_CONTROL.
// CF_TEXT is the PM clipboard's ASCIIZ text format in the guest code page.
const (
    mlnVScroll = 5 // MLN_VSCROLL
    mlnHScroll = 6 // MLN_HSCROLL
    mlnChange  = 7 // MLN_CHANGE
    cfText     = 1 // CF_TEXT
)

// multilineRevision keeps a single reversible edit. Immutable Go strings
// let the previous buffer survive without another copy of the document.
type multilineRevision struct {
    text                  string
    start, end, top, left int
}

// selection returns the ordered, half-open interval of selected guest bytes.
func (e *multiline) selection() (int, int) {
    return min(e.start, e.end), max(e.start, e.end)
}

// querySelection returns the insertion points requested by MLM_QUERYSEL.
func (e *multiline) querySelection(mode int) int {
    first, last := e.selection()

    switch mode {
        case mlfqsMinMaxSel:
            return first & wordMask | (last & wordMask) << wordBits

        case mlfqsMinSel:
            return first

        case mlfqsMaxSel:
            return last

        case mlfqsAnchorSel:
            return e.start

        case mlfqsCursorSel:
            return e.end
    }

    return pmFalse
}

// multilineChanged notifies the actual control owner, including a frame
// hosting a stock FID_CLIENT. Guest transfers have no host clipboard access.
func (m *Machine) multilineChanged(h int, e *multiline) {
    e.changed = true

    if control := m.controls[h]; control != nil && control.owner != nullHandle {
        m.post(event{control.owner, wmControl, control.ID & wordMask | mlnChange << wordBits, h})
    }
}

// replaceMultiline commits one valid edit and places the cursor immediately
// after the replacement. Caller-supplied offsets are in guest bytes.
func (m *Machine) replaceMultiline(h int, e *multiline, first, last int, text string) {
    if e.text[first:last] != text {
        if m.values[pair{h, qwlStyle}] & mlsDisableUndo == 0 {
            e.undo = &multilineRevision{
                text:  e.text,
                start: e.start,
                end:   e.end,
                top:   e.top,
                left:  e.left,
            }
        } else {
            e.undo = nil
        }

        e.text = e.text[:first] + text + e.text[last:]
        e.top = min(e.top, len(e.text))

        m.multilineChanged(h, e)
    }

    e.start = first + len(text)
    e.end = e.start
    e.reveal = true
}

// undoMultiline restores the most recent edit and selection unless a new
// text limit or the current read-only state forbids the operation.
func (m *Machine) undoMultiline(h int, e *multiline) int {
    previous := e.undo

    if previous == nil || e.readonly || len(previous.text) > e.limit {
        return pmFalse
    }

    e.text, e.start, e.end, e.top = previous.text, previous.start, previous.end, previous.top
    e.left, e.reveal = previous.left, false
    e.undo = nil

    m.multilineChanged(h, e)

    return pmTrue
}

// copyMultiline transfers ownership of the terminated selection to PM's
// private clipboard. A failed copy cannot remove the source text on Cut.
func (m *Machine) copyMultiline(text string) bool {
    if text == "" || m.winOpenClipbrd(params{}) == pmFalse {
        return false
    }

    defer m.winCloseClipbrd(params{})

    const terminator = 1 // CF_TEXT includes the trailing NUL.

    data := m.allocatePMBlock(len(text) + terminator)

    if data == nullPointer {
        return false
    }

    m.write(data, append([]byte(text), stringTerminator))
    m.winEmptyClipbrd(params{})

    if m.winSetClipbrdData(params{pmAnchor, data, cfText, cfiPointer}) == pmFalse {
        m.freePages(data)

        return false
    }

    return true
}

// multilineCommand executes editing messages against the current selection.
// The control returns the number of bytes transferred or removed. An empty
// source or unavailable clipboard leaves the selection untouched.
func (m *Machine) multilineCommand(h int, e *multiline, msg, data int) int {
    if e.readonly && msg != mlmCopy {
        return pmFalse
    }

    first, last := e.selection()
    selected := last - first

    switch msg {
        case mlmCut, mlmCopy:
            if !m.copyMultiline(e.text[first:last]) {
                return pmFalse
            }

            if msg == mlmCut {
                m.replaceMultiline(h, e, first, last, "")
            }

            return selected

        case mlmClear:
            m.replaceMultiline(h, e, first, last, "")

            return selected

        case mlmPaste:
            if m.winOpenClipbrd(params{}) == pmFalse {
                return pmFalse
            }

            defer m.winCloseClipbrd(params{})

            data = m.winQueryClipbrdData(params{pmAnchor, cfText})

            if m.clipboard.formats[cfText].flags & cfiPointer == 0 {
                return pmFalse
            }
    }

    available := e.limit - len(e.text) + selected

    if data == nullPointer || available <= 0 {
        return pmFalse
    }

    text := m.stringBytes(data, available)

    if len(text) == 0 {
        return pmFalse
    }

    m.replaceMultiline(h, e, first, last, string(text))

    return len(text)
}
