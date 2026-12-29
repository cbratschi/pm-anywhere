package pm

import (
    "strconv"
    "strings"
    "testing"
)

// entryProbeScreen compares PMENTRY's four visible entries with the results
// printed by the owner. It returns the numbered WM_CONTROL trace, excluding
// the session-specific decimal handles. The test sequence fits without wrap.
func entryProbeScreen(t *testing.T, m *Machine, prefix, result string) string {
    t.Helper()

    const (
        left      = 101 // IdLeft through IdCombo in PMENTRY.PAS.
        combo     = 104
        results   = 140 // One status label per field in the same order.
        firstRow  = 150 // IdLog and LogCount in the modeless client.
        rowCount  = 12
        textLimit = 80 // CP850 bytes before the terminating NUL.
        shortText = "BEGIN:Alpha Bravo"
        fullText  = shortText + " Charlie Delta Echo Foxtrot Golf Hotel"
        fixed     = "Set FALSE First 0 [B]"
    )

    view := m.Canvas()

    if view == nil || m.Busy() || len(view.Fields) != combo - left + 1 {
        t.Fatal("missing PM Entry Probe fields or pending PM messages")
    }

    labels := make(map[int]string)

    for _, run := range view.Runs {
        id := m.windowID(run.Window)
        before, after := run.Font.Overhang()
        metrics := run.Font.Metrics()
        width := before + metrics.Width(run.Text) + after

        if run.Left() < 0 || run.Left() + width > view.Width || run.Width() < width ||
            run.Y < 0 || run.Y + metrics.Height() > view.Height {
            t.Fatalf("clipped PMENTRY text for control %d: %q", id, run.Text)
        }

        labels[id] = strings.Join(strings.Fields(run.Text), " ")
    }

    for _, field := range view.Fields {
        id := m.windowID(field.Handle)
        original, visible, expected := shortText, shortText, fixed

        if id == left || id == combo {
            original, visible, expected = fullText, prefix, result
        }

        actual := labels[results + id - left]
        want := expected + " Length " + strconv.Itoa(len(original))

        if field.Text != original || field.Limit != textLimit ||
            !strings.HasPrefix(labels[id], visible) || actual != want {
            t.Fatalf(
                "entry %d shows %q, %q with limit %d and text %q, want %q, %q",
                id,
                labels[id],
                actual,
                field.Limit,
                field.Text,
                visible,
                want,
            )
        }
    }

    var rows []string

    for id := firstRow; id < firstRow + rowCount; id++ {
        if text := labels[id]; text != "" {
            line, _, _ := strings.Cut(text, " mp2 ")

            rows = append(rows, line)
        }
    }

    return strings.Join(rows, "\n")
}

// TestEntryProbe drives the original Pascal owner through PM input. Set
// PMANYWHERE_TEST_PMENTRY to the private VP build. UI23 compares the current
// callback timing, focus transfer and painted offsets with the same EXE on eCS.
func TestEntryProbe(t *testing.T) {
    const (
        skipped = "Alpha Bravo" // Offset six hides the BEGIN: prefix.
        start   = "BEGIN:Alpha Bravo"
        moved   = "Set TRUE First 6 [A]"
        reset   = "Set TRUE First 0 [B]"
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMENTRY")

    if m.Title() != "PM Entry Probe 1.0" {
        t.Fatalf("unexpected entry probe %q", m.Title())
    }

    clickTrace(t, m, "Focus 101")
    clickTrace(t, m, "Skip 6")
    clickTrace(t, m, "Query")
    entryProbeScreen(t, m, skipped, moved)

    if err := m.Key(noCharacter, vkTab, noModifiers); err != nil {
        t.Fatal(err)
    }

    entryProbeScreen(t, m, skipped, moved)
    clickTrace(t, m, "Query")
    clickTrace(t, m, "Invalid 81")
    entryProbeScreen(t, m, skipped, "Set FALSE First 6 [A]")
    clickTrace(t, m, "Reset 0")

    trace := entryProbeScreen(t, m, start, reset)
    want := []string{
        "1 101 EN_SETFOCUS (1) First 0 Focus 101",
        "2 Request 6 Focus 101",
        "3 101 EN_SCROLL (8) First 6 Focus 101",
        "4 104 CBN_EFSCROLL (2) First 6 Focus 101",
        "5 Query Focus 101",
        "6 101 EN_KILLFOCUS (2) First 6 Focus 101",
        "7 102 EN_SETFOCUS (1) First 0 Focus 102",
        "8 Query Focus 102",
        "9 Request 81 Focus 102",
        "10 Request 0 Focus 102",
        "11 101 EN_SCROLL (8) First 0 Focus 102",
        "12 104 CBN_EFSCROLL (2) First 0 Focus 102",
    }

    if trace != strings.Join(want, "\n") {
        t.Fatalf("unexpected entry owner notifications:\n%s", trace)
    }

    clickTrace(t, m, "Clear log")

    if err := m.Key(noCharacter, vkTab, kcShift); err != nil {
        t.Fatal(err)
    }

    back := entryProbeScreen(t, m, start, reset)

    if back != "1 102 EN_KILLFOCUS (2) First 0 Focus 102\n2 101 EN_SETFOCUS (1) First 0 Focus 101" {
        t.Fatalf("unexpected Shift+Tab notifications:\n%s", back)
    }
}
