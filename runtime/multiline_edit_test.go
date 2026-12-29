package pm

import "testing"

// multilineFixture creates a stock WC_MLE through PM and supplies its
// initial CP850 text through the ordinary window-text API.
func multilineFixture(t *testing.T, text string) (*Machine, int) {
    t.Helper()

    const editorID = 19 // Arbitrary application control ID.

    m := newAPIMachine(t)
    h := m.winCreateWindow(params{
        m.clientHWND, systemClassPrefix | wcMLE, nullPointer, wsVisible,
        0, 0, apiSurfaceExtent, apiSurfaceExtent, m.clientHWND, hwndTop, editorID,
    })

    m.putText(rasterPage, text, page)

    if h == nullHandle || m.winSetWindowText(params{h, rasterPage}) != pmTrue {
        t.Fatal("failed to initialize a stock editor")
    }

    return m, h
}

// TestMultilineSelection checks reversed selections across a CP850 accent
// and CRLF, including each PM selector and the host's character offsets.
func TestMultilineSelection(t *testing.T) {
    const (
        text      = "Élan\r\nSecond line"
        word      = "Second"
        first     = 6 // Four CP850 bytes followed by CRLF.
        last      = first + len(word)
        hostFirst = 5 // Four host characters followed by LF.
        hostLast  = hostFirst + len(word)
        textSize  = last + len(" line")
        output    = rasterPage
    )

    m, h := multilineFixture(t, text)

    m.send(h, mlmSetSel, last, first)

    if m.send(h, mlmQuerySel, mlfqsAnchorSel, 0) != last ||
        m.send(h, mlmQuerySel, mlfqsCursorSel, 0) != first ||
        m.send(h, mlmQuerySel, mlfqsMinSel, 0) != first ||
        m.send(h, mlmQuerySel, mlfqsMaxSel, 0) != last ||
        m.send(h, mlmQuerySel, mlfqsMinMaxSel, 0) != first | last << wordBits ||
        m.send(h, mlmQuerySelText, output, 0) != len(word) || m.text(output) != word {
        t.Fatal("PM selection direction, bounds or selected text differ")
    }

    field := m.Canvas().Fields[0]

    if field.Text != "Élan\nSecond line" || field.Anchor != hostLast || field.Cursor != hostFirst {
        t.Fatal("the host saw guest byte offsets", field)
    }

    if m.winQueryWindowTextLength(params{h}) != textSize ||
        m.winQueryWindowText(params{h, page, output}) != textSize || m.text(output) != text {
        t.Fatal("WinQueryWindowText lost the MLE contents")
    }

    if err := m.SetMultiline(h, "bad", first, last); err == nil || m.Canvas().Fields[0].Text != field.Text {
        t.Fatal("invalid host selection accepted")
    }

    if err := m.SetMultiline(h, "bad\x00text", 0, 0); err == nil || m.entries[h].end != first {
        t.Fatal("invalid host text changed the selection")
    }
}

// TestMultilineEdits verifies private clipboard ownership, read-only mode,
// single-level undo, direct insertion, the wrap style and transfer buffer.
func TestMultilineEdits(t *testing.T) {
    const (
        original  = "red green blue"
        word      = "green"
        first     = len("red ")
        last      = first + len(word)
        address   = rasterPage
        capacity  = address + dwordBytes
        buffer    = capacity + dwordBytes
        available = page - (buffer - rasterPage)
    )

    m, h := multilineFixture(t, original)

    m.send(h, mlmSetSel, last, first)
    m.send(h, mlmSetReadOnly, pmTrue, 0)

    if m.send(h, mlmCopy, 0, 0) != len(word) || m.send(h, mlmCut, 0, 0) != pmFalse ||
        m.send(h, mlmClear, 0, 0) != pmFalse || m.send(h, mlmPaste, 0, 0) != pmFalse ||
        m.entries[h].text != original || m.clipboard.opened || m.text(m.clipboard.formats[cfText].data) != word {
        t.Fatal("read-only control or CF_TEXT ownership violated")
    }

    m.send(h, mlmSetReadOnly, pmFalse, 0)
    m.winOpenClipbrd(params{})

    if m.send(h, mlmCut, 0, 0) != pmFalse || m.entries[h].text != original {
        t.Fatal("a failed cut removed text")
    }

    m.winCloseClipbrd(params{})

    if m.send(h, mlmCut, 0, 0) != len(word) || m.entries[h].text != "red  blue" ||
        m.send(h, mlmQueryChanged, 0, 0) != pmTrue || m.send(h, mlmQueryUndo, 0, 0) == pmFalse ||
        m.send(h, mlmUndo, 0, 0) != pmTrue || m.entries[h].text != original ||
        m.entries[h].start != last || m.entries[h].end != first || m.send(h, mlmUndo, 0, 0) != pmFalse {
        t.Fatal("undo did not restore the previous document and selection once")
    }

    if m.send(h, mlmClear, 0, 0) != len(word) || m.send(h, mlmPaste, 0, 0) != len(word) ||
        m.entries[h].text != original || m.send(h, mlmResetUndo, 0, 0) != pmTrue ||
        m.send(h, mlmQueryUndo, 0, 0) != pmFalse {
        t.Fatal("clear, paste or reset undo failed")
    }

    m.putText(buffer, "!", available)
    m.send(h, mlmSetWrap, pmTrue, 0)
    m.send(h, mlmSetImportExport, buffer, available)

    if m.send(h, mlmInsert, buffer, 0) != len("!") || m.entries[h].text != "red green! blue" ||
        m.send(h, mlmQueryWrap, 0, 0) != pmTrue || !m.Canvas().Fields[0].Wrap ||
        m.send(h, mlmQueryImportExport, address, capacity) != available ||
        m.word(address) != buffer || m.word(capacity) != available {
        t.Fatal("insert, wrapping or transfer-buffer query failed")
    }
}

// TestMultilineSearch exercises a packed MLE_SEARCHDATA request without
// relying on the optional LX guest. Replacing all matches is atomic.
func TestMultilineSearch(t *testing.T) {
    const (
        original    = "Été été"
        pattern     = "été"
        replacement = "summer"
        patternSize = 3 // Encoded CP850 bytes.
        second      = patternSize + len(" ")
        searchSize  = 26 // Independent packed layout from OS2PMAPI.PAS.
        request     = rasterPage
        guard       = request + searchSize
        sentinel    = 0x1234 // Bytes after the USHORT cchFound must be untouched.
        find        = guard + wordBytes
        replace     = find + patternSize + 1
        endOfText   = -1 // Negative iptStop means search through the end.
        strict      = mlfSearchSelectMatch | mlfSearchCaseSensitive
        all         = mlfSearchSelectMatch | mlfSearchChangeAll
    )

    m, h := multilineFixture(t, original)

    m.words(request, searchSize, find, replace, patternSize, 0, endOfText, sentinel << wordBits)
    m.putText(find, pattern, replace - find)
    m.putText(replace, replacement, len(replacement) + 1)

    if m.send(h, mlmSearch, strict, request) != pmTrue || m.word(request + mleStartAt) != second ||
        m.word(request + mleFoundAt) != sentinel << wordBits | patternSize ||
        m.entries[h].start != second || m.entries[h].end != second + patternSize {
        t.Fatal("exact search lost its match, count or offset")
    }

    m.words(request + mleLengthsAt, patternSize | len(replacement) << wordBits, 0)
    m.send(h, mlmSetTextLimit, second + patternSize, 0)

    if m.send(h, mlmSearch, all, request) != pmFalse || m.send(h, mlmQueryChanged, 0, 0) != pmFalse {
        t.Fatal("partial replacement committed past the text limit")
    }

    m.send(h, mlmSetTextLimit, defaultMLELimit, 0)

    if m.send(h, mlmSearch, all, request) != pmTrue || m.entries[h].text != "summer summer" ||
        m.send(h, mlmUndo, 0, 0) != pmTrue || m.Canvas().Fields[0].Text != original {
        t.Fatal("case folding or grouped replacement undo failed")
    }
}
