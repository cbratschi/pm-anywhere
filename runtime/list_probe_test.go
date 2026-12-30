package pm

import (
    "image"
    "strings"
    "testing"

    "pmanywhere/internal/pmfont"
)

// listBatchStatus reads the visible PMLIST labels after a real guest click.
func listBatchStatus(t *testing.T, m *Machine) string {
    t.Helper()

    view := m.Canvas()

    if m.Busy() || view == nil {
        t.Fatal("PMLIST did not reach an idle client")
    }

    var lines []string

    client := image.Rectangle{Max: image.Pt(view.Width, view.Height)}

    for _, run := range view.Runs {
        left, right := run.Font.Overhang()
        metrics := run.Font.Metrics()
        ink := image.Pt(left + metrics.Width(run.Text) + right, metrics.Height())
        start := image.Pt(run.Left(), run.Y)
        box := image.Rectangle{Min: start, Max: start.Add(ink)}

        if !box.In(client) || run.Width() < ink.X {
            t.Errorf("clipped PMLIST label %q at %v in %v, width %d", run.Text, box, client, run.Width())
        }

        lines = append(lines, strings.Join(strings.Fields(run.Text), " "))
    }

    return strings.Join(lines, "\n")
}

// TestListProbeBatch drives the optional PMLIST example through its own
// WM_COMMAND handlers, including the null text array of the owner-drawn list.
func TestListProbeBatch(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMLIST")

    cases := []struct {
        action, status, selected string
    }{
        {"After 0", "101 index 0 added 3 total 21 row 1 Zulu", "tag 701 Kilo first Kilo last Quebec"},
        {"Append", "101 index -1 added 3 total 21 row 1 Baker", "tag 701 Kilo first Kilo last Sierra"},
        {"Batch A-Z", "101 index -2 added 3 total 21 row 1 Alpha", "tag 701 Kilo first Able last Zulu"},
        {"Batch Z-A", "101 index -3 added 3 total 21 row 1 Sierra", "tag 701 Kilo first Zulu last Able"},
        {"Blank 103", "103 index 0 added 3 total 21", "103 top 0 sel 0 tag 701 Kilo"},
    }

    for _, sample := range cases {
        clickTrace(t, m, "Reset 101")
        clickTrace(t, m, sample.action)
        clickTrace(t, m, "Read")

        status := listBatchStatus(t, m)

        if !strings.Contains(status, "LM_INSERTMULTITEMS " + sample.status) ||
            !strings.Contains(status, sample.selected) {
            t.Fatalf("after %s\n%s", sample.action, status)
        }

        t.Logf("PMLIST %s %s", sample.status, sample.selected)
    }

    clickTrace(t, m, "Reset 103")

    if status := listBatchStatus(t, m); !strings.Contains(status, "Reset 103 items 18") {
        t.Fatalf("reset owner list\n%s", status)
    }
}

// listProbeField resolves a visible list by its guest control ID. The
// CBID_LIST of CBS_SIMPLE uses the parent's ID in the sample's reports.
func listProbeField(t *testing.T, m *Machine, id int) FieldView {
    t.Helper()

    for _, field := range m.Canvas().Fields {
        c := m.fieldControl(field.Handle)

        if field.List && c != nil && c.ID == id {
            return field
        }
    }

    t.Fatalf("missing list %d", id)

    return FieldView{}
}

// TestListProbeDraw exercises WM_MEASUREITEM and WM_DRAWITEM using the
// actual Pascal owner. The guest paints its own marker and clears both
// state fields to suppress PM inversion. Each DPI replays the same GPI
// output without asking the owner to paint again.
func TestListProbeDraw(t *testing.T) {
    const (
        id     = 103 // IdDraw in PMLIST.PAS.
        first  = 0
        second = first + 1
        height = 22       // ItemH in logical pels.
        marker = 8        // Center of the eight-pel square following MarkGap.
        cyan   = 0x008080 // CLR_DARKCYAN in the default PM palette.
        scaled = 144      // 150 percent.
        retina = 288      // 150 percent at double density.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMLIST")
    field := listProbeField(t, m, id)

    if field.RowHeight != height {
        t.Fatalf("measured row height %d, want %d", field.RowHeight, height)
    }

    view := ChoiceRows{
        Handle: field.Handle,
        Width:  field.ListAreas.Rows.W,
        Height: field.ListAreas.Rows.H,
    }

    for _, selected := range []int{first, second} {
        if selected == second {
            if err := m.SetField(field.Handle, field.Choices[selected], selected); err != nil {
                t.Fatal(err)
            }
        }

        var painter pmfont.Painter

        for _, dpi := range []int{logicalDPI, scaled, retina} {
            if err := m.PrepareChoice(field.Handle); err != nil {
                t.Fatal(err)
            }

            art := m.ChoiceImage(view, dpi, &painter)
            x := textPixel(marker, dpi)

            if art == nil {
                t.Fatalf("missing list artwork at %d dpi", dpi)
            }

            for _, row := range []int{first, second} {
                y := textPixel(row * height + height / 2, dpi)
                paper := clrWhite

                if row == selected {
                    paper = clrDarkBlue
                }

                if art.RGBAAt(x, y) != rasterColor(cyan) ||
                    art.RGBAAt(art.Rect.Max.X - 1, y) != rasterColor(pmColor(paper)) {
                    t.Fatalf("incorrect owner mark or selection at row %d, %d dpi", row, dpi)
                }
            }
        }
    }

    clickTrace(t, m, "Read")

    status := listBatchStatus(t, m)

    if !strings.Contains(status, "103 top 0 sel 1 tag 702 Baker") ||
        !strings.Contains(status, "WM_DRAWITEM 8 changes 2") ||
        !strings.Contains(status, "row 1 tag 702") ||
        !strings.Contains(status, "state 0 to 1") {
        t.Fatal(status)
    }
}

// TestListProbeScroll checks that guest messages and arrow
// input preserves the other lists' origins, selection and owner callbacks.
func TestListProbeScroll(t *testing.T) {
    const (
        text      = 101 // IdList, IdCombo and IdDraw in PMLIST.PAS.
        combo     = 102
        drawn     = 103
        requested = 5  // ScrollIndex.
        taller    = 32 // Height requested by the first Height command.
        downInset = 6  // Logical pels within the bottom arrow.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMLIST")

    clickTrace(t, m, "Top 5")

    for _, id := range []int{text, combo, drawn} {
        f := listProbeField(t, m, id)

        if f.ListTop != requested {
            t.Fatalf("top index for %d is %d", id, f.ListTop)
        }
    }

    field := listProbeField(t, m, drawn)
    view := ChoiceViewport{
        Visible:    field.ListAreas.Rows.H / field.RowHeight,
        Total:      len(field.Choices),
        Height:     field.ListAreas.Bar.H,
        ListHandle: field.Handle,
    }
    x, y := ChoiceBarWidth / 2, view.Height - downInset
    _, first, _ := m.ChoiceBar(view, logicalDPI, "press", x, y)

    m.ChoiceBar(view, logicalDPI, "release", x, y)

    if err := m.PrepareChoice(field.Handle); err != nil {
        t.Fatal(err)
    }

    if first != requested + 1 || listProbeField(t, m, drawn).ListTop != first {
        t.Fatal("down arrow failed to advance the guest index")
    }

    clickTrace(t, m, "Height")
    clickTrace(t, m, "Width")
    clickTrace(t, m, "Read")

    status := listBatchStatus(t, m)

    if !strings.Contains(status, "101 top 5 sel 0") ||
        !strings.Contains(status, "102 top 5 sel 0") ||
        !strings.Contains(status, "103 top 6 sel 0") ||
        !strings.Contains(status, "LM_SETITEMWIDTH 480 rc 101/103 1 1") ||
        !strings.Contains(status, "WM_MEASUREITEM 19 index 17") ||
        listProbeField(t, m, text).RowHeight != taller || listProbeField(t, m, drawn).RowHeight != taller {
        t.Fatal(status)
    }
}
