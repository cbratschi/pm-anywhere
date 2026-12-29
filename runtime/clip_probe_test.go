package pm

import (
    "fmt"
    "image"
    "strings"
    "testing"
)

// clipProbeA through clipProbeList match the four stock inputs in PMCLIP.PAS.
const (
    clipProbeA = 101 + iota
    clipProbeB
    clipProbeMLE
    clipProbeList
)

// clipOrderRow is IdRows in PMCLIP.PAS. The owner prints one line per control.
const (
    clipOrderRow = 301 + iota
    clipCommandRow
    clipEntryRow
    clipOtherRow
    clipMLERow
    clipListRow
)

// clipReading collects the current field geometry and visible Pascal labels.
type clipReading struct {
    fields map[int]FieldView
    labels map[int]string
}

// readClipProbe reads the live client without issuing any window messages.
func readClipProbe(t *testing.T, m *Machine) clipReading {
    t.Helper()

    v := m.Canvas()

    if v == nil || m.Busy() {
        t.Fatal("no idle PMCLIP client")
    }

    s := clipReading{
        fields: make(map[int]FieldView),
        labels: make(map[int]string),
    }

    for _, field := range v.Fields {
        s.fields[m.windowID(field.Handle)] = field
    }

    for _, run := range v.Runs {
        s.labels[m.windowID(run.Window)] = strings.Join(strings.Fields(run.Text), " ")
    }

    return s
}

// checkClipField checks the union of the exposed pieces independently of
// their order or subdivision. All fixture covers are disjoint. Scrollbars
// occupy the area outside the multiline editor's inner viewport.
func checkClipField(t *testing.T, field FieldView, covers ...image.Rectangle) {
    t.Helper()

    bounds := field.bounds()

    if page := field.Viewport; page != nil {
        bounds.Max = bounds.Min.Add(image.Pt(page.Width, page.Height))
    }

    if field.Handle == nullHandle || bounds.Empty() {
        t.Fatal("missing PMCLIP editor")
    }

    if len(covers) == 0 && field.Clips == nil {
        return
    }

    remaining := bounds.Dx() * bounds.Dy()

    for _, cover := range covers {
        area := bounds.Intersect(cover)

        if area.Empty() {
            t.Fatalf("PMCLIP cover %v missed field %v", cover, bounds)
        }

        remaining -= area.Dx() * area.Dy()
    }

    for i, part := range field.Clips {
        if part.Empty() || !part.In(bounds) {
            t.Fatalf("PMCLIP fragment %v outside %v", part, bounds)
        }

        for _, cover := range covers {
            if part.Overlaps(cover) {
                t.Fatalf("PMCLIP fragment %v obscures %v", part, cover)
            }
        }

        for _, prior := range field.Clips[:i] {
            if part.Overlaps(prior) {
                t.Fatalf("overlapping PMCLIP fragments %v and %v", prior, part)
            }
        }

        remaining -= part.Dx() * part.Dy()
    }

    if remaining != 0 {
        t.Fatalf("PMCLIP field %v left %d pels unaccounted for in %v", bounds, remaining, field.Clips)
    }
}

// pressClipButtons presses the four overlap points from PMCLIP.TXT and
// checks WM_COMMAND at the owner after each release. All coordinates use
// the top-left client origin of PressControl in the 420-pel client.
func pressClipButtons(t *testing.T, m *Machine, previous int) {
    t.Helper()

    const firstButton = 111 // IdText through IdStrip in the guest.

    targets := [...]struct {
        point   image.Point
        caption string
    }{
        {image.Pt(209, 62), "T Text"},
        {image.Pt(340, 180), "V Vertical"},
        {image.Pt(178, 249), "H Horizontal"},
        {image.Pt(588, 180), "S List"},
    }
    counts := [len(targets)]int{previous, previous, previous, previous}
    s := readClipProbe(t, m)

    //PMCLIP.PAS button rectangles, converted to top-left client pels
    text := image.Rect(163, 50, 255, 76)
    vertical := image.Rect(288, 168, 380, 194)
    horizontal := image.Rect(132, 236, 224, 262)
    strip := image.Rect(512, 168, 604, 194)

    checkClipField(t, s.fields[clipProbeA], text)
    checkClipField(t, s.fields[clipProbeMLE], vertical, horizontal)
    checkClipField(t, s.fields[clipProbeList], strip)

    for i, target := range targets {
        id := firstButton + i
        p := target.point

        if s.labels[id] != target.caption {
            t.Fatalf("PMCLIP missing caption %q, got %q", target.caption, s.labels[id])
        }

        if _, err := m.PressControl(p.X, p.Y, noModifiers); err != nil {
            t.Fatal(err)
        }

        if got := m.windowID(m.pressed); got != id {
            t.Fatalf("PMCLIP press at %v activated %d, expected %d", p, got, id)
        }

        if err := m.Click(p.X, p.Y); err != nil {
            t.Fatal(err)
        }

        counts[i]++

        s = readClipProbe(t, m)
        want := fmt.Sprintf(
            "WM_COMMAND T %d V %d H %d S %d id %d source %d pointer %d",
            counts[0],
            counts[1],
            counts[2],
            counts[3],
            id,
            cmdSrcPushButton,
            pmTrue,
        )

        if got := s.labels[clipCommandRow]; got != want {
            t.Fatalf("PMCLIP release at %v gave %q, expected %q", p, got, want)
        }
    }
}

// TestClipProbe runs the unmodified PMCLIP.EXE from PMANYWHERE_TEST_PMCLIP.
// UI44 compares these presses and the same guest's control readouts on eCS.
func TestClipProbe(t *testing.T) {
    const (
        initial      = 0 // No cover commands on startup.
        pressed      = 1 // Each button has been pressed once before reordering.
        thirdItem    = 2 // Zero-based list index, below the initial selection.
        entryPrefix  = "EDIT-"
        editorPrefix = "MLE-"
        second       = "PART-B second field"
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMCLIP")

    if m.Title() != "PM Clip Probe 1.0" {
        t.Fatalf("unexpected PMCLIP title %q", m.Title())
    }

    pressClipButtons(t, m, initial)

    s := readClipProbe(t, m)
    a, b := s.fields[clipProbeA], s.fields[clipProbeB]
    editor := s.fields[clipProbeMLE]
    list := s.fields[clipProbeList]

    if !editor.Multiline || editor.Viewport == nil || !list.List {
        t.Fatal("PMCLIP lacks the scrollable multiline editor or list")
    }

    if err := m.SetField(a.Handle, entryPrefix + a.Text, litNone); err != nil {
        t.Fatal(err)
    }

    caret := len(editorPrefix)

    if err := m.SetMultiline(editor.Handle, editorPrefix + editor.Text, caret, caret); err != nil {
        t.Fatal(err)
    }

    if err := m.SetField(list.Handle, "", thirdItem); err != nil {
        t.Fatal(err)
    }

    clickTrace(t, m, "Read")

    rows := readClipProbe(t, m).labels

    if !strings.Contains(rows[clipEntryRow], "EDIT-A left") ||
        !strings.Contains(rows[clipMLERow], "sel 4,4 MLE-Line 1") ||
        !strings.Contains(rows[clipListRow], "selection 2 Item 3") {
        t.Fatalf("PMCLIP edits missing from owner readbacks %v", rows)
    }

    clickTrace(t, m, "Behind")

    exposed := readClipProbe(t, m).fields

    for id := clipProbeA; id <= clipProbeList; id++ {
        checkClipField(t, exposed[id])
    }

    clickTrace(t, m, "Move B")

    s = readClipProbe(t, m)

    if !strings.Contains(s.labels[clipOrderRow], " B x 322 ") {
        t.Fatalf("B did not move over A in %q", s.labels[clipOrderRow])
    }

    checkClipField(t, s.fields[clipProbeA], s.fields[clipProbeB].bounds())

    if err := m.SetField(b.Handle, second, litNone); err != nil {
        t.Fatal(err)
    }

    clickTrace(t, m, "A top")

    s = readClipProbe(t, m)

    checkClipField(t, s.fields[clipProbeA])
    checkClipField(t, s.fields[clipProbeB], a.bounds())
    clickTrace(t, m, "B top")
    clickTrace(t, m, "Move B")

    s = readClipProbe(t, m)

    if !s.fields[clipProbeB].bounds().In(a.bounds()) {
        t.Fatalf("B did not move inside A in %q", s.labels[clipOrderRow])
    }

    checkClipField(t, s.fields[clipProbeA], s.fields[clipProbeB].bounds())
    clickTrace(t, m, "A top")

    if _, visible := readClipProbe(t, m).fields[clipProbeB]; visible {
        t.Fatal("PMCLIP retained an input target for fully hidden B")
    }

    clickTrace(t, m, "B top")
    clickTrace(t, m, "Move B")
    clickTrace(t, m, "Covers")
    pressClipButtons(t, m, pressed)

    s = readClipProbe(t, m)
    restored := s.fields[clipProbeB]

    if restored.Handle != b.Handle || restored.bounds() != b.bounds() ||
        restored.Text != second || !strings.HasSuffix(s.labels[clipOtherRow], second) {
        t.Fatalf("PMCLIP lost B after uncovering it in %q", s.labels[clipOtherRow])
    }

    clickTrace(t, m, "Close")
}
