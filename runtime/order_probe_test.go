package pm

import (
    "fmt"
    "slices"
    "strings"
    "testing"
)

// orderProbePage contains only the labels the PMORDER guest showed on screen.
// The latest radio reading remains visible even when Clear removes the page.
type orderProbePage struct {
    latest string
    rows   []string
}

// readOrderProbe presses an action button and collects its visible results.
// Use the sample's control IDs to keep unrelated captions out of the report.
func readOrderProbe(t *testing.T, m *Machine, action string) orderProbePage {
    t.Helper()
    clickTrace(t, m, action)

    const (
        status   = 300 // IdStatus, IdRows and RowCount in PMORDER.PAS.
        firstRow = 310
        rowCount = 16
    )

    v := m.Canvas()

    if v == nil || m.Busy() {
        t.Fatalf("PMORDER failed to return to the client after %s", action)
    }

    var (
        page   orderProbePage
        labels [rowCount]string
    )

    for _, run := range v.Runs {
        left, right := run.Font.Overhang()
        ink := left + run.Font.Metrics().Width(run.Text) + right

        if run.Width() < ink || run.Left() < 0 || run.Left() + ink > v.Width ||
            run.Y < 0 || run.Y + run.Font.Metrics().Height() > v.Height {
            t.Fatalf("PMORDER clipped %q after %s", run.Text, action)
        }

        id := m.windowID(run.Window)
        text := strings.Join(strings.Fields(run.Text), " ")

        if id == status {
            page.latest = text
        } else if id >= firstRow && id < firstRow + rowCount && text != "" {
            labels[id - firstRow] = text
        }
    }

    for _, text := range labels {
        if text != "" {
            page.rows = append(page.rows, text)
        }
    }

    if page.latest == "" {
        t.Fatalf("PMORDER status missing after %s", action)
    }

    return page
}

// value returns the rest of the guest row starting with the given prefix.
func (p orderProbePage) value(t *testing.T, prefix string) string {
    t.Helper()

    for _, row := range p.rows {
        if text, found := strings.CutPrefix(row, prefix); found {
            return text
        }
    }

    t.Fatalf("missing %q in PMORDER readings %v", prefix, p.rows)

    return ""
}

// checkOrderWalk compares both passes on a single HENUM with the original
// sibling chain. A fresh traversal must reflect the intervening reorder.
func checkOrderWalk(t *testing.T, p orderProbePage) {
    t.Helper()

    const (
        children  = 3 // X, Y and Z share one isolated parent.
        snapshots = 2 // SWP is queried before and after the two moves.
    )

    before := p.value(t, "Before QW_TOP / QW_NEXT ")
    after := p.value(t, "After QW_TOP / QW_NEXT ")

    if before == after || !strings.HasSuffix(before, " NULL") || !strings.HasSuffix(after, " NULL") ||
        p.value(t, "Pass one ") != before || p.value(t, "Pass two ") != before ||
        p.value(t, "Fresh pass ") != after {
        t.Fatalf("PMORDER enumeration drifted across the live reorder in %v", p.rows)
    }

    order := strings.Fields(before)
    observed := 0

    for _, row := range p.rows {
        if strings.HasPrefix(row, "After ") {
            order = strings.Fields(after)
        }

        if !strings.HasPrefix(row, "SWP ") {
            continue
        }

        var (
            name, behind  string
            handle, flags int
        )

        _, err := fmt.Sscanf(row, "SWP %s hwnd %d fl %x behind %s", &name, &handle, &flags, &behind)
        index := slices.Index(order, name)
        previous := "TOP"

        if index > 0 {
            previous = order[index - 1]
        }

        if err != nil || index < 0 || handle == nullHandle || behind != previous ||
            flags & (swpSize | swpMove) != swpSize | swpMove {
            t.Fatalf("PMORDER SWP %q does not match %v", row, order)
        }

        observed++
    }

    if observed != children * snapshots {
        t.Fatalf("missing position readings in %v", p.rows)
    }
}

// checkOrderHits compares WM_HITTEST dispatch with the WC_STATIC procedure
// saved by PMApp and the independent default procedure at both test points.
func checkOrderHits(t *testing.T, p orderProbePage) {
    t.Helper()

    const locations = 2 // Bottom-left corner and center of each static.

    for _, name := range []string{"X", "Y", "Z"} {
        seen := 0

        for _, row := range p.rows {
            fields, ok := strings.CutPrefix(row, name + " at ")

            if !ok {
                continue
            }

            var x, y, sent, saved, fallback int

            _, err := fmt.Sscanf(fields, "%d,%d sent %d saved %d default %d", &x, &y, &sent, &saved, &fallback)

            if err != nil || sent != saved || fallback != htNormal ||
                name == "Y" && saved != htTransparent {
                t.Fatalf("unexpected PMORDER class dispatch in %q", row)
            }

            seen++
        }

        if seen != locations {
            t.Fatalf("missing PMORDER hit readings for %s in %v", name, p.rows)
        }
    }
}

// TestOrderProbe uses PMANYWHERE_TEST_PMORDER to run the original PMApp
// sample. The test checks real input against the guest's own readings.
// Exact flag combinations and native handle values are left for eCS.
func TestOrderProbe(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMORDER")

    if m.Title() != "PM Order Probe 1.0" {
        t.Fatalf("unexpected PMORDER title %q", m.Title())
    }

    checkOrderWalk(t, readOrderProbe(t, m, "Enum"))
    checkOrderWalk(t, readOrderProbe(t, m, "Enum"))
    checkOrderHits(t, readOrderProbe(t, m, "Hit"))

    const chain = "Current QW_TOP / QW_NEXT "

    bottom := readOrderProbe(t, m, "Bottom")

    if bottom.value(t, chain) != "A B C NULL" || !strings.HasPrefix(bottom.value(t, "B group "), "A A B ") {
        t.Fatalf("unexpected initial WS_GROUP order %v", bottom.rows)
    }

    clickTrace(t, m, "Radio A")

    //a focus change alone need not trigger WM_CONTROL, so sample after each key
    steps := []struct {
        key, modifiers int
        reading        string
    }{{
        key:       vkRight,
        modifiers: noModifiers,
        reading:   "Latest Focus B checks A/B/C 0 1 0 ",
    }, {
        key:       vkTab,
        modifiers: noModifiers,
        reading:   "Latest Focus C checks A/B/C 0 1 1 ",
    }, {
        key:       vkTab,
        modifiers: kcShift,
        reading:   "Latest Focus B checks A/B/C 0 1 1 ",
    }, {
        key:       vkLeft,
        modifiers: noModifiers,
        reading:   "Latest Focus A checks A/B/C 1 0 1 ",
    }}

    for _, step := range steps {
        if err := m.Key(noCharacter, step.key, step.modifiers); err != nil {
            t.Fatal(err)
        }

        current := readOrderProbe(t, m, "Read")

        if !strings.HasPrefix(current.latest, step.reading) {
            t.Fatalf("after key %#x expected %q, got %q", step.key, step.reading, current.latest)
        }
    }

    moved := readOrderProbe(t, m, "Move B")

    if moved.value(t, chain) != "A C B NULL" || !strings.HasPrefix(moved.value(t, "B group "), "C C B ") {
        t.Fatalf("moving B behind C did not change its group in %v", moved.rows)
    }

    clickTrace(t, m, "Radio A")
    clickTrace(t, m, "Radio B")

    selected := readOrderProbe(t, m, "Read")

    if selected.latest != "Latest Focus B checks A/B/C 1 1 0 group indices A/B/C 0 1 1" {
        t.Fatalf("new radio group failed to preserve A in %q", selected.latest)
    }

    top := readOrderProbe(t, m, "Top")

    if top.value(t, chain) != "C B A NULL" {
        t.Fatalf("HWND_TOP order mismatch in %v", top.rows)
    }

    if cleared := readOrderProbe(t, m, "Clear"); len(cleared.rows) != 0 {
        t.Fatalf("stale PMORDER readings %v", cleared.rows)
    }

    clickTrace(t, m, "Close")
}
