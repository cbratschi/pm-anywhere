package pm

import (
    "fmt"
    "slices"
    "strings"
    "testing"
)

// sizeProbeRows reads the PMSIZE control grid by guest ID and fails if any
// visible label is clipped. Empty cells stay in their original columns.
func sizeProbeRows(t *testing.T, m *Machine, run int) []string {
    t.Helper()

    const (
        headingID = 110 // IdHeading in PMSIZE.PAS.
        tableID   = 120 // IdTable starts with the first column heading.
        columns   = 7   // Both tables have five readings and one header row.
        rows      = 12
    )

    view := m.Canvas()

    if view == nil || m.FixedDialog() || m.Modal() || m.Busy() || m.Stopped() {
        t.Fatal("missing idle PMSIZE frame")
    }

    var cells [rows][columns]string
    var heading string

    for _, text := range view.Runs {
        metrics := text.Font.Metrics()
        left, right := text.Font.Overhang()
        width := left + metrics.Width(text.Text) + right

        if text.Width() < width || text.Left() < 0 || text.Left() + width > view.Width ||
            text.Y < 0 || text.Y + metrics.Height() > view.Height {
            t.Fatalf("clipped PMSIZE label %q", text.Text)
        }

        id := m.windowID(text.Window)

        if id == headingID {
            heading = strings.Join(strings.Fields(text.Text), " ")
        }

        index := id - tableID

        if index >= 0 && index < rows * columns {
            row, column := index / columns, index % columns

            if cells[row][column] != "" {
                t.Fatalf("duplicate PMSIZE cell %d", id)
            }

            cells[row][column] = strings.Join(strings.Fields(text.Text), " ")
        }
    }

    if !strings.HasPrefix(heading, fmt.Sprintf("Run %d ", run)) {
        t.Fatalf("expected run %d, got %q", run, heading)
    }

    table := make([]string, rows)

    for index, row := range cells {
        table[index] = strings.Join(row[:], " ")
    }

    return table
}

// checkSizeProbe compares the public SWP, RECTL and synchronous WM_SIZE
// reports against independent system metrics, including the unchanged call.
// The host must receive only the restored size after the four requests.
func checkSizeProbe(t *testing.T, m *Machine, run, width, height int) {
    t.Helper()

    const target = 300 // PMSIZE requests this square in logical PM pels.

    trimX := 2 * systemValue(svCxSizeBorder)
    trimY := 2 * systemValue(svCySizeBorder) + systemValue(svCyTitleBar)
    frame := fmt.Sprintf("%dx%d", width + trimX, height + trimY)
    client := fmt.Sprintf("%dx%d", width, height)
    outer := fmt.Sprintf("%dx%d", target, target)
    inner := fmt.Sprintf("%dx%d", target - trimX, target - trimY)
    fitted := fmt.Sprintf("%dx%d", target + trimX, target + trimY)
    want := []string{
        "Step Request Frame SWP Frame rect Client SWP Client rect Set A/P",
        fmt.Sprintf("Before - %s %s %s %s -", frame, frame, client, client),
        fmt.Sprintf("Outer %s %s %s %s %s Yes 1/1", outer, outer, outer, inner, inner),
        fmt.Sprintf("Fit client %s %s %s %s %s Yes 1/1", fitted, fitted, fitted, outer, outer),
        fmt.Sprintf("Same %s %s %s %s %s Yes 0/0", fitted, fitted, fitted, outer, outer),
        fmt.Sprintf("Restore %s %s %s %s %s Yes 1/1", frame, frame, frame, client, client),
        "Step WM_SIZE Old New In call Active Focus",
        "Before 0 - - - Frame Client",
        fmt.Sprintf("Outer 1 %s %s %s Frame Client", client, inner, inner),
        fmt.Sprintf("Fit client 1 %s %s %s Frame Client", inner, outer, outer),
        "Same 0 - - - Frame Client",
        fmt.Sprintf("Restore 1 %s %s %s Frame Client", outer, client, client),
    }

    rows := sizeProbeRows(t, m, run)

    if !slices.Equal(rows, want) {
        t.Fatalf("PMSIZE run %d\ngot %q\nwant %q", run, rows, want)
    }

    if w, h := m.TakeClientSize(); w != width || h != height {
        t.Fatalf("host request %dx%d, want %s", w, h, client)
    }

    if w, h := m.TakeClientSize(); (pair{w, h}) != (pair{}) {
        t.Fatalf("repeated host request %dx%d", w, h)
    }
}

// TestSizeProbe runs the same PMApp executable used on eCS. Set
// PMANYWHERE_TEST_PMSIZE to the original PMSIZE.EXE compiled with VP.
func TestSizeProbe(t *testing.T) {
    const (
        first       = 1  // First report, before any input.
        extraWidth  = 37 // Unequal increments distinguish the two resize axes.
        extraHeight = 23
        normalExit  = 0
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMSIZE")
    view := m.Canvas()

    if view == nil || m.Title() != "PM Frame Size 1.0" || m.focus != m.clientHWND {
        t.Fatal("missing active PM Frame Size client")
    }

    width, height := view.Width, view.Height

    checkSizeProbe(t, m, first, width, height)

    for _, key := range []bool{true, false} {
        if key {
            if err := m.Key(noCharacter, vkF1, noModifiers); err != nil {
                t.Fatal(err)
            }
        } else {
            clickTrace(t, m, "Help")
        }

        if !m.Modal() || m.Canvas() == nil {
            t.Fatalf("missing purpose dialog, F1 = %v", key)
        }

        var lines []string

        for _, text := range m.Canvas().Runs {
            lines = append(lines, text.Text)
        }

        if !strings.Contains(strings.Join(lines, " "), "Compare the frame and client in PM pels.") {
            t.Fatalf("missing PMSIZE purpose in %q", lines)
        }

        if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil || m.Modal() || m.focus != m.clientHWND {
            t.Fatalf("Help did not restore the client, F1 = %v, error %v", key, err)
        }
    }

    width += extraWidth
    height += extraHeight

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    clickTrace(t, m, "Repeat")
    checkSizeProbe(t, m, first + 1, width, height)
    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != normalExit {
        t.Fatalf("unexpected exit state %v, code %d", m.Stopped(), m.ExitCode)
    }
}
