package pm

import (
    "fmt"
    "image"
    "strconv"
    "strings"
    "testing"
)

// visibleTrace reads the numbered rows displayed by PMTRACE.EXE.
// After a wrap, the oldest surviving serial may be below the top row.
// Check the full glyph bounds before extracting any message fields.
func visibleTrace(t *testing.T, m *Machine) string {
    t.Helper()

    view := m.Canvas()

    if view == nil || m.Busy() {
        t.Fatal("PM Input Trace did not reach a visible idle client")
    }

    client := image.Rectangle{Max: image.Pt(view.Width, view.Height)}
    rows := make(map[int]string)
    last := 0

    for _, run := range view.Runs {
        left, right := run.Font.Overhang()
        metrics := run.Font.Metrics()
        ink := image.Pt(left + metrics.Width(run.Text) + right, metrics.Height())
        start := image.Pt(run.Left(), run.Y)
        box := image.Rectangle{Min: start, Max: start.Add(ink)}

        if !box.In(client) || run.Width() < ink.X {
            t.Fatalf("clipped PMTRACE label %q at %v in %v", run.Text, box, client)
        }

        serial, line, _ := strings.Cut(run.Text, " ")
        number, err := strconv.Atoi(serial)

        if err != nil {
            continue
        }

        if _, exists := rows[number]; exists {
            t.Fatalf("duplicate PMTRACE serial %d", number)
        }

        rows[number] = strings.Join(strings.Fields(line), " ")
        last = max(last, number)
    }

    var lines []string

    for number := last - len(rows) + 1; number <= last; number++ {
        if rows[number] == "" {
            t.Fatalf("missing PMTRACE row %d", number)
        }

        lines = append(lines, rows[number])
    }

    return strings.Join(lines, "\n")
}

// traceMarker compares a nonremoving peek to the following retrieval and
// the sample returned by WinQueryMsgTime, WinQueryMsgPos and WinQueryPointerPos.
// A filtered miss must leave the preceding query values intact.
func traceMarker(t *testing.T, trace, tag, action string, desktop image.Point) {
    t.Helper()

    const (
        hexBase   = 16 // PMTRACE.PAS prints QMSG.time in hexadecimal.
        hexDigits = 8  // Hex32 preserves the full ULONG, including leading zeros.
    )

    prefix := "Peek " + tag + " Q="
    _, sample, found := strings.Cut(trace, prefix)
    stamp, _, _ := strings.Cut(sample, "@")

    _, err := strconv.ParseUint(stamp, hexBase, dwordBits)

    if !found || err != nil || len(stamp) != hexDigits {
        t.Fatalf("missing or invalid %s timestamp in\n%s", prefix, trace)
    }

    point := fmt.Sprintf("%d,%d", desktop.X, desktop.Y)
    queued := stamp + "@" + point
    queried := "M=" + queued + " P=" + point + " C=Pad F=102"
    want := prefix + queued + " " + queried + "\n" + action + " " + tag + " Q=" + queued + " " + queried

    if action == "Remove" {
        want += "\nAfter empty " + queried
    }

    if !strings.Contains(trace, want) {
        t.Fatalf("expected filtered reads\n%s\ngot\n%s", want, trace)
    }
}

// clickTrace presses the middle of a visible PMTRACE control caption.
func clickTrace(t *testing.T, m *Machine, label string) {
    t.Helper()

    for _, run := range m.Canvas().Runs {
        if run.Text != label {
            continue
        }

        x := run.Left() + run.Width() / 2
        y := run.Y + run.Font.Metrics().Height() / 2

        if err := m.Click(x, y); err != nil {
            t.Fatal(err)
        }

        return
    }

    t.Fatalf("missing PMTRACE control %q", label)
}

// TestFocusTrace drives the original Pascal subclasses and owner through
// public host input. Set PMANYWHERE_TEST_PMTRACE to the private OS/2 EXE.
func TestFocusTrace(t *testing.T) {
    const (
        captureID = 101 // IdCapture and IdQueue in PMTRACE.PAS.
        queueID   = 102
        letter    = 'x' // Ordinary WM_CHAR after releasing capture.
        success   = 0   // Normal program exit.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMTRACE")

    if m.Title() != "PM Input Trace 1.0" {
        t.Fatalf("unexpected trace program %q", m.Title())
    }

    clickTrace(t, m, "Alpha")
    clickTrace(t, m, "Buttons")

    buttons := visibleTrace(t, m)

    for _, want := range []string{
        "Target Hilite query=0 set=0 query=1 restore=1 query=0",
        "Target Default set=1 clear=1 enabled=1 radio index=0",
        "Target BM_CLICK",
        "Command id=105 source=1",
    } {
        if !strings.Contains(buttons, want) {
            t.Fatalf("missing %q in\n%s", want, buttons)
        }
    }

    clickTrace(t, m, "Reset")
    clickTrace(t, m, "Capture")
    clickTrace(t, m, "Queue A/B")

    old := m.children[pair{m.clientHWND, captureID}]
    next := m.children[pair{m.clientHWND, queueID}]
    lose := fmt.Sprintf("%08X %08X C=- F=%d", next, pmFalse, captureID)
    gain := fmt.Sprintf("%08X %08X C=- F=%d", old, pmTrue, queueID)
    transfer := strings.Join([]string{
        "S FocusChange 101 " + lose,
        "S FocusChange Pad " + lose,
        "S SetFocus 101 " + lose,
        "S FocusChange 102 " + gain,
        "S FocusChange Pad " + gain,
        "S SetFocus 102 " + gain,
        "Control id=102 code=1",
    }, "\n")

    trace := visibleTrace(t, m)

    if old == nullHandle || next == nullHandle || old == next || !strings.Contains(trace, transfer) {
        t.Fatalf("expected subclass and owner sequence\n%s\ngot\n%s", transfer, trace)
    }

    // Host input uses top-left client pels. PM reports local bottom-left
    // MPARAMs, and the posted messages use a translated desktop origin.
    start := image.Pt(148, 80)
    end := image.Pt(300, 92)
    height := m.Canvas().Height
    down := image.Pt(start.X, height - 1 - start.Y)
    up := image.Pt(end.X, height - 1 - end.Y)
    origin := image.Pt(8, 20) // FrameX and FrameY in PMTRACE.PAS.
    flags := kcShift << wordBits

    if err := m.BeginDrag(start.X, start.Y, kcShift); err != nil {
        t.Fatal(err)
    }

    press := visibleTrace(t, m)
    expected := fmt.Sprintf("Q Down Pad %d,%d %08X Q=", down.X, down.Y, flags)

    if !strings.Contains(press, expected) || !strings.Contains(press, "Capture=1 C=Pad") {
        t.Fatalf("missing Shift press or capture in\n%s", press)
    }

    traceMarker(t, press, "A", "Get", down.Add(origin))

    if err := m.DragTo(end.X, end.Y, false); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(end.X, end.Y, true); err != nil {
        t.Fatal(err)
    }

    release := visibleTrace(t, m)

    traceMarker(t, release, "B", "Remove", up.Add(origin))

    for _, want := range []string{
        fmt.Sprintf("Q Start Pad %d,%d ", down.X, down.Y),
        fmt.Sprintf("Q Move Pad %d,%d %08X Q=", up.X, up.Y, flags),
        fmt.Sprintf("Q Up Pad %d,%d %08X Q=", up.X, up.Y, flags),
        fmt.Sprintf("Release=1 C=- F=102\nQ End Pad %d,%d ", up.X, up.Y),
    } {
        if !strings.Contains(release, want) {
            t.Fatalf("missing %q in\n%s", want, release)
        }
    }

    if err := m.Key(letter, noVirtualKey, noModifiers); err != nil {
        t.Fatal(err)
    }

    if trace := visibleTrace(t, m); !strings.Contains(trace, "Q Char 102 00010001 00000078") {
        t.Fatalf("missing character at the focused control in\n%s", trace)
    }

    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != success {
        t.Fatalf("PMTRACE exited with %d", m.ExitCode)
    }
}
