package pm

import (
    "errors"
    "slices"
    "strings"
    "testing"
)

// limitTrace reads the visible owner log from PMLIMIT without assuming a
// system font. The selected trace fits before the ten-row log wraps.
func limitTrace(t *testing.T, m *Machine, want ...string) {
    t.Helper()

    const (
        firstRow = 161 // IdLog in PMLIMIT.PAS.
        rowCount = 10  // Visible WM_CONTROL rows.
    )

    view := m.Canvas()

    if view == nil || m.Busy() {
        t.Fatal("missing or busy PM Entry Limits client")
    }

    var rows []string

    for _, run := range view.Runs {
        if run.Left() < 0 || run.Width() < run.Font.Metrics().Width(run.Text) ||
            run.Left() + run.Width() > view.Width {
            t.Fatalf("clipped entry probe %q", run.Text)
        }

        id := m.windowID(run.Window)

        if id >= firstRow && id < firstRow + rowCount {
            rows = append(rows, strings.Join(strings.Fields(run.Text), " "))
        }
    }

    if !slices.Equal(rows, want) {
        t.Fatalf("entry callback log %q, want %q", rows, want)
    }
}

// TestEntryLimitProbe exercises the actual PMApp caller, entry subclass
// and notification results independently of the two host input adapters.
// Set PMANYWHERE_TEST_PMLIMIT to the private VP executable.
func TestEntryLimitProbe(t *testing.T) {
    const (
        defaultID      = 101 // Default, ENTRYFDATA and reduced-limit fields.
        initialID      = 102
        reducedID      = 103
        alphabet       = "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"
        filename       = "projects.xls"
        initialLimit   = 12 // Explicit ENTRYFDATA.cchEditLimit in PMLIMIT.
        reducedLimit   = 4
        raisedLimit    = 64
        selectionStart = 1 // Select the three characters after the initial p.
        selectionEnd   = 4
        after          = initialLimit + 1
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMLIMIT")
    fields := []struct {
        id, limit int
        text      string
    }{
        {defaultID, limitInitial, alphabet},
        {initialID, initialLimit, filename},
        {reducedID, reducedLimit, filename},
    }

    for _, field := range fields {
        h := m.winWindowFromID(params{m.clientHWND, field.id})

        if h == nullHandle || m.controls[h] == nil || m.controls[h].entryLimit() != field.limit ||
            m.titles[h] != field.text {
            t.Fatalf("entry %d lost its text or capacity", field.id)
        }
    }

    h := m.winWindowFromID(params{m.clientHWND, initialID})

    clickTrace(t, m, "Select")

    selected := m.send(h, emQuerySel, unusedParam, unusedParam)

    if m.focus != h || selected != selectionStart | selectionEnd << wordBits {
        t.Fatal("Select did not focus and select roj")
    }

    clickTrace(t, m, "Select all")

    selected = m.send(h, emQuerySel, unusedParam, unusedParam)
    end := selected >> wordBits & wordMask

    if m.focus != h || selected & wordMask != entryStart || end != len(filename) && end != wordMask {
        t.Fatal("Select all lost focus or did not include the whole text")
    }

    clickTrace(t, m, "Clear log")
    clickTrace(t, m, "Set 101")
    clickTrace(t, m, "Raise only")
    clickTrace(t, m, "Set 103")

    limitTrace(
        t,
        m,
        "1 101 EN_OVERFLOW HWND 1 Length 32 Sel 0..0 [" + alphabet + "]",
        "2 101 SetText rc 0 Length 32 Sel 0..0 [" + alphabet + "]",
        "3 103 EN_OVERFLOW HWND 1 Length 12 Sel 0..0 [projects.xls]",
        "4 103 SetTextLimit 64 rc 1 Overflow reply 0",
        "5 103 SetText rc 0 Length 12 Sel 0..0 [projects.xls]",
    )

    clickTrace(t, m, "Select")
    clickTrace(t, m, "Clear log")

    before := EditorDraft{Text: filename, Anchor: initialLimit, Cursor: initialLimit}
    proposed := EditorDraft{Text: filename + "!", Anchor: after, Cursor: after}

    if err := m.TryEntryEdit(h, before, proposed); !errors.Is(err, ErrEntryOverflow) {
        t.Fatalf("refusal returned %v", err)
    }

    clickTrace(t, m, "Retry")

    if err := m.TryEntryEdit(h, before, proposed); err != nil {
        t.Fatal(err)
    }

    if m.controls[h].entryLimit() != raisedLimit || m.titles[h] != proposed.Text {
        t.Fatal("EN_OVERFLOW did not retry after a successful limit change")
    }

    limitTrace(
        t,
        m,
        "1 102 EN_OVERFLOW HWND 1 Length 12 Sel 12..12 [projects.xls]",
        "2 102 EN_OVERFLOW HWND 1 Length 12 Sel 12..12 [projects.xls]",
        "3 102 SetTextLimit 64 rc 1 Overflow reply 1",
        "4 102 EN_CHANGE HWND 1 Length 13 Sel 13..13 [projects.xls!]",
    )

    clickTrace(t, m, "Close")
}
