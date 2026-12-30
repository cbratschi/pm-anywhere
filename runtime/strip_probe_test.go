package pm

import (
    "image"
    "strings"
    "testing"
)

// The four entry IDs in PMSTRIP.PAS deliberately differ from their visual order.
const (
    stripFieldA = 143
    stripFieldB = 917
    stripFieldC = 251
    stripFieldD = 742
)

// stripScene is the pair of surfaces exposed by the host for PMSTRIP.
// A hidden upper strip has no surface. The body includes the left sibling.
type stripScene struct {
    body, upper *ClientView
}

// readStripScene follows the same frame and standalone paths as the hosts.
func readStripScene(t *testing.T, m *Machine) stripScene {
    t.Helper()

    if m.Busy() {
        t.Fatal("PMSTRIP did not return to its message queue")
    }

    if frame := m.Browser(); frame != nil {
        return stripScene{&frame.ClientView, frame.Strip}
    }

    body := m.Canvas()

    if body == nil {
        t.Fatal("PMSTRIP has no client surface")
    }

    return stripScene{body, m.ToolbarContent()}
}

// stripEntries indexes visible fields by guest ID and checks their geometry.
// The sample uses disjoint controls, so every field should fit completely.
func stripEntries(t *testing.T, m *Machine, view *ClientView, count int) map[int]FieldView {
    t.Helper()

    if view == nil || len(view.Fields) != count {
        t.Fatalf("expected a visible PMSTRIP surface with %d fields", count)
    }

    bounds := image.Rect(0, 0, view.Width, view.Height)
    entries := make(map[int]FieldView)

    for _, f := range view.Fields {
        id := m.windowID(f.Handle)

        if _, duplicate := entries[id]; duplicate || f.bounds().Empty() || !f.bounds().In(bounds) {
            t.Fatalf("PMSTRIP invalid or duplicate entry %d at %v in %v", id, f.bounds(), bounds)
        }

        entries[id] = f
    }

    return entries
}

// stripCaption locates a visible label, painted line or button caption.
// It ignores the additional spaces PMSTRIP uses between readout columns.
func stripCaption(v *ClientView, text string) (TextRun, bool) {
    for _, run := range v.Runs {
        if strings.Join(strings.Fields(run.Text), " ") == text {
            return run, true
        }
    }

    return TextRun{}, false
}

// pressStripAction clicks the visible center of a body button in frame pels.
func pressStripAction(t *testing.T, m *Machine, label string) stripScene {
    t.Helper()

    run, found := stripCaption(readStripScene(t, m).body, label)

    if !found || m.systemClasses[run.Window] != wcButton {
        t.Fatalf("PMSTRIP has no visible button %q", label)
    }

    x := run.Left() + run.Width() / 2
    y := run.Y + run.Font.Metrics().Height() / 2

    if _, err := m.PressControl(x, y, noModifiers); err != nil {
        t.Fatal(err)
    }

    if m.pressed != run.Window {
        t.Fatalf("PMSTRIP press on %q reached HWND %d instead of %d", label, m.pressed, run.Window)
    }

    if err := m.Click(x, y); err != nil {
        t.Fatal(err)
    }

    if m.Stopped() {
        return stripScene{}
    }

    return readStripScene(t, m)
}

// editStripField focuses a visible editor and commits a distinct host draft.
func editStripField(t *testing.T, m *Machine, f FieldView, value string) {
    t.Helper()

    if _, err := m.FocusField(f.Handle); err != nil {
        t.Fatal(err)
    }

    if f.Handle == nullHandle || m.fieldFocus() != f.Handle {
        t.Fatalf("PMSTRIP failed to focus entry %d", f.Handle)
    }

    if err := m.SetField(f.Handle, value, litNone); err != nil {
        t.Fatal(err)
    }
}

// TestStripProbe drives the real WM_FORMATFRAME subclass, verifies the two
// independently editable strip fields and follows one across WinSetParent.
// Set PMANYWHERE_TEST_PMSTRIP to the same private EXE used on OS/2.
func TestStripProbe(t *testing.T) {
    const (
        bodyHeight  = 312 // Initial height of FID_CLIENT in PM pels.
        topHeight   = 58  // Height reserved by WM_FORMATFRAME inside the frame.
        perBand     = 2   // PMSTRIP places A and B above C and D.
        rail        = 112 // RailWidth reserved at the left of FID_CLIENT.
        travel      = 52  // GroupAltX minus GroupX in local PM pels.
        groupHeight = 42  // GroupH in PMSTRIP.PAS. B is centered vertically inside it.
        groupBottom = 190 // GroupBodyY places the group in FID_CLIENT.
        success     = 0   // Normal application exit.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMSTRIP")
    start := readStripScene(t, m)
    upper := stripEntries(t, m, start.upper, perBand)
    body := stripEntries(t, m, start.body, perBand)
    a, b := upper[stripFieldA], upper[stripFieldB]
    c, d := body[stripFieldC], body[stripFieldD]

    if a.Text != "top alpha" || b.Text != "nested beta" ||
        c.Text != "body gamma" || d.Text != "body delta" ||
        start.body.Height != bodyHeight || start.upper.Height != topHeight ||
        a.Y != b.Y || c.X - a.X != rail || start.body.Width != start.upper.Width {
        t.Fatal("PMSTRIP misplaced the left panel, top fields or client entries")
    }

    for _, label := range []string{"Top A", "B"} {
        if _, found := stripCaption(start.upper, label); !found {
            t.Fatalf("PMSTRIP missing upper label %q", label)
        }
    }

    if _, found := stripCaption(start.body, "Left sibling"); !found {
        t.Fatal("PMSTRIP missing painted left sibling")
    }

    editStripField(t, m, a, "first")
    editStripField(t, m, b, "second")
    editStripField(t, m, c, "third")
    editStripField(t, m, d, "fourth")

    hidden := pressStripAction(t, m, "Top")

    if hidden.upper != nil || hidden.body.Height != bodyHeight + topHeight {
        t.Fatal("PMSTRIP failed to reclaim the hidden upper strip")
    }

    //a late host event cannot replace an editor behind the hidden parent
    for _, f := range []FieldView{a, b} {
        if err := m.SetField(f.Handle, "late", litNone); err != nil {
            t.Fatal(err)
        }
    }

    pressStripAction(t, m, "Top")

    moved := pressStripAction(t, m, "Move B")
    top := stripEntries(t, m, moved.upper, perBand)

    if top[stripFieldA].bounds() != a.bounds() || top[stripFieldB].X != b.X + travel ||
        top[stripFieldA].Text != "first" || top[stripFieldB].Text != "second" {
        t.Fatal("PMSTRIP changed the wrong editor while hiding or moving the group")
    }

    docked := pressStripAction(t, m, "Parent B")
    top = stripEntries(t, m, docked.upper, perBand - 1)
    client := stripEntries(t, m, docked.body, perBand + 1)
    nested := client[stripFieldB]

    //the group centers B including its equal top and bottom margins
    bottom := groupBottom + (groupHeight - b.H) / 2

    if top[stripFieldA].Handle != a.Handle || nested.Handle != b.Handle ||
        nested.W != b.W || nested.H != b.H ||
        nested.X != b.X + travel + rail || nested.Y != docked.body.Height - bottom - b.H ||
        nested.Text != "second" {
        t.Fatal("PMSTRIP failed to move the same nested field into FID_CLIENT")
    }

    editStripField(t, m, nested, "in body")
    pressStripAction(t, m, "Top")

    plain := pressStripAction(t, m, "Left")
    client = stripEntries(t, m, plain.body, perBand + 1)
    plainB := client[stripFieldB]
    _, left := stripCaption(plain.body, "Left sibling")

    if plain.upper != nil || left || plainB.X != nested.X - rail ||
        client[stripFieldC].X != c.X - rail || plainB.Text != "in body" {
        t.Fatal("PMSTRIP retained a hidden sibling or lost a client editor")
    }

    editStripField(t, m, plainB, "restored")
    pressStripAction(t, m, "Move B")
    pressStripAction(t, m, "Left")
    pressStripAction(t, m, "Top")
    pressStripAction(t, m, "Parent B")

    restored := pressStripAction(t, m, "Read")
    top = stripEntries(t, m, restored.upper, perBand)
    client = stripEntries(t, m, restored.body, perBand)

    if top[stripFieldB].Handle != b.Handle || top[stripFieldB].bounds() != b.bounds() ||
        client[stripFieldD].bounds() != d.bounds() {
        t.Fatal("PMSTRIP changed the field handle or bounds after restoring its parent")
    }

    for _, label := range []string{"A first", "B restored", "C third", "D fourth"} {
        if _, found := stripCaption(restored.body, label); !found {
            t.Fatalf("PMSTRIP GetText did not return %q", label)
        }
    }

    pressStripAction(t, m, "Close")

    if !m.Stopped() || m.ExitCode != success {
        t.Fatalf("PMSTRIP exited with %d", m.ExitCode)
    }
}
