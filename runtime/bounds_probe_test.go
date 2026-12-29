package pm

import (
    "fmt"
    "maps"
    "strings"
    "testing"
)

// The PMBOUND 1.0 labels are separate WC_STATIC windows. Each IdValue
// reports the coordinates of the corresponding IdField in lower-left pels.
const (
    boundsFirst        = 101 // First fixed field, without ES_MARGIN.
    boundsBoth         = 107 // Both automatic axes, without ES_MARGIN.
    boundsThin         = 109 // Four lowercase i letters.
    boundsWide         = 110 // Four uppercase W letters.
    boundsLast         = 111 // Initially empty, with both axes automatic.
    boundsResultOffset = 40  // IdValue minus IdField in PMBOUND.PAS.
    boundsStatus       = 171
    boundsFixedX       = 128
    boundsFixedWidth   = 100
    boundsFixedHeight  = 16
    boundsFirstY       = 419
    boundsStep         = 35
    boundsPlaceStep    = 6 // Place increases x and width together.
    boundsReuseStep    = 1 // Reuse increases both queried values by one pel.
)

// entryBounds is the owner-reported geometry and the most recent change
// for one entry field. A proposal need not lead to an actual change.
type entryBounds struct {
    rectangle string
    changes   string
}

// readEntryBounds checks each visible report against its HWND and the field
// surface presented to both hosts. A zero-width entry has no hit surface.
func readEntryBounds(t *testing.T, m *Machine, status string, adjustments int) map[int]entryBounds {
    t.Helper()

    const (
        geometryWords = 2 // "x,y" followed by "widthxheight".
        adjustment    = 2 // The third word is the adjustment counter.
        change        = 3 // The following words contain the last actual change.
    )

    view := m.Canvas()

    if view == nil || m.Busy() || m.stopped {
        t.Fatalf("PMBOUND lost its live client at %s", status)
    }

    labels := make(map[int]string)
    fields := make(map[int]FieldView)

    for _, run := range view.Runs {
        id := m.windowID(run.Window)

        if id != boundsStatus && (id < boundsFirst + boundsResultOffset || id > boundsLast + boundsResultOffset) {
            continue
        }

        if run.Left() < 0 || run.Width() < run.Font.Metrics().Width(run.Text) ||
            run.Left() + run.Width() > view.Width || run.Y < 0 || run.Y + run.Font.Metrics().Height() > view.Height {
            t.Fatalf("clipped report %d at %s", id, status)
        }

        labels[id] = strings.Join(strings.Fields(run.Text), " ")
    }

    if !strings.HasPrefix(labels[boundsStatus], status + " Errors 0 ") {
        t.Fatalf("PMBOUND reported %q, want %s", labels[boundsStatus], status)
    }

    for _, field := range view.Fields {
        fields[m.windowID(field.Handle)] = field
    }

    results := make(map[int]entryBounds)

    for id := boundsFirst; id <= boundsLast; id++ {
        h := m.winWindowFromID(params{m.clientHWND, id})
        report := labels[id + boundsResultOffset]
        parts := strings.Fields(report)
        origin, extent := m.origins[h], m.sizes[h]
        rect := fmt.Sprintf("%d,%d %dx%d", origin[0], origin[1], extent[0], extent[1])

        if h == nullHandle || len(parts) <= change || strings.Join(parts[:geometryWords], " ") != rect ||
            parts[adjustment] != fmt.Sprintf("A%d", adjustments) {
            t.Fatalf("entry %d at %s, actual %s, owner %q", id, status, rect, report)
        }

        box := ControlBox{
            X:    origin[0],
            Y:    view.Height - origin[1] - extent[1],
            W:    extent[0],
            H:    extent[1],
            Text: m.titles[h],
        }

        if !box.bounds().Empty() && (fields[id].Handle != h || fields[id].ControlBox != box) {
            t.Fatalf("entry %d at %s, surface %v, want %v", id, status, fields[id].ControlBox, box)
        }

        results[id] = entryBounds{rect, strings.Join(parts[change:], " ")}
    }

    t.Logf(
        "%s, both %v, margin %v, empty %v",
        status,
        results[boundsBoth],
        results[boundsBoth + 1],
        results[boundsLast],
    )

    return results
}

// TestEntryBoundsProbe drives the original PMApp owner and its subclasses
// through public input. The test does not prescribe a margin or empty width.
func TestEntryBoundsProbe(t *testing.T) {
    const (
        none      = 0 // PMApp attaches the subclass after WinCreateWindow.
        place     = 1 // First normal WinSetWindowPos for each entry.
        reuse     = 2 // Requests a larger width at the next pel.
        cleanExit = 0
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMBOUND")

    if m.Title() != "PM Entry Bounds 1.0" {
        t.Fatalf("unexpected PMBOUND title %q", m.Title())
    }

    initial := readEntryBounds(t, m, "Initial 1", none)
    thin := m.winWindowFromID(params{m.clientHWND, boundsThin})
    wide := m.winWindowFromID(params{m.clientHWND, boundsWide})

    if m.sizes[thin][0] <= 0 || m.sizes[thin][0] >= m.sizes[wide][0] {
        t.Fatalf("narrow entry %v, wide entry %v", m.sizes[thin], m.sizes[wide])
    }

    clickTrace(t, m, "Read")

    read := readEntryBounds(t, m, "Read 2", none)

    clickTrace(t, m, "Text")

    edited := readEntryBounds(t, m, "Text 3", none)

    for id := boundsFirst; id <= boundsLast; id++ {
        h := m.winWindowFromID(params{m.clientHWND, id})

        if read[id] != initial[id] || edited[id] != initial[id] || m.titles[h] != "WWWW" {
            t.Fatalf("editing changed entry %d geometry or failed to set its text", id)
        }
    }

    clickTrace(t, m, "No adjust")

    fixed := readEntryBounds(t, m, "No adjust 4", none)
    wantOld := fmt.Sprintf("C1 F%d R0 old %s", swpSize, initial[boundsBoth].rectangle)

    if fixed[boundsBoth].changes != wantOld {
        t.Fatalf("owner saw %q, want %q", fixed[boundsBoth].changes, wantOld)
    }

    clickTrace(t, m, "Place")

    placed := readEntryBounds(t, m, "Place 5", place)

    clickTrace(t, m, "Same")

    same := readEntryBounds(t, m, "Same 6", place)

    if !maps.Equal(placed, same) {
        t.Fatal("repeating identical rectangles delivered a position change")
    }

    clickTrace(t, m, "Reuse +1")

    resized := readEntryBounds(t, m, "Reuse 7", reuse)
    x, width := boundsFixedX + boundsPlaceStep, boundsFixedWidth + boundsPlaceStep
    wantPlace := fmt.Sprintf("%d,%d %dx%d", x, boundsFirstY, width, boundsFixedHeight)
    wantResize := fmt.Sprintf("%d,%d %dx%d", x + boundsReuseStep, boundsFirstY, width + boundsReuseStep, boundsFixedHeight)

    if placed[boundsFirst].rectangle != wantPlace || resized[boundsFirst].rectangle != wantResize {
        t.Fatalf("plain entry went from %v to %v", placed[boundsFirst], resized[boundsFirst])
    }

    clickTrace(t, m, "No adjust")

    final := readEntryBounds(t, m, "No adjust 8", reuse)

    for id := boundsFirst; id <= boundsLast; id++ {
        y := boundsFirstY - (id - boundsFirst) * boundsStep
        want := fmt.Sprintf("%d,%d %dx%d", boundsFixedX, y, boundsFixedWidth, boundsFixedHeight)

        if fixed[id].rectangle != want || final[id].rectangle != want {
            t.Errorf(
                "SWP_NOADJUST entry %d got %s then %s, want %s",
                id,
                fixed[id].rectangle,
                final[id].rectangle,
                want,
            )
        }
    }

    clickTrace(t, m, "Close")

    if !m.stopped || m.ExitCode != cleanExit {
        t.Fatalf("PMBOUND stopped %t exit %d", m.stopped, m.ExitCode)
    }
}
