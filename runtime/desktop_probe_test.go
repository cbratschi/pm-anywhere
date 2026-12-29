package pm

import (
    "slices"
    "strings"
    "testing"
)

// checkDeskLayers compares the physical back-to-front order and keyboard
// focus with PMDESK.PAS. Every visible layer must carry its guest paint.
func checkDeskLayers(t *testing.T, m *Machine, focus, raised string, backToFront ...string) {
    t.Helper()

    view := m.Canvas()

    if view == nil || m.Busy() {
        t.Fatal("PM Desktop Layers has no idle client")
    }

    var labels []string

    for _, group := range []*PopupView{view.Tip, view.Popup} {
        for _, layer := range group.Layers() {
            if len(layer.Marks) == 0 || len(layer.Runs) == 0 || layer.Runs[0].Text != layer.Text {
                t.Fatalf("missing guest drawing on %q", layer.Text)
            }

            labels = append(labels, layer.Text)
        }
    }

    if !slices.Equal(labels, backToFront) {
        t.Fatalf("desktop order %q, want %q", labels, backToFront)
    }

    if focus == "" {
        if view.Popup != nil {
            t.Fatalf("unexpected keyboard layer %q", view.Popup.Text)
        }
    } else if view.Popup == nil || view.Popup.Text != focus || m.focus != view.Popup.Handle {
        t.Fatalf("keyboard focus %#x, want %q", m.focus, focus)
    }

    if raised != "" && !slices.ContainsFunc(view.Runs, func(run TextRun) bool {
        return strings.Join(strings.Fields(run.Text), " ") == raised
    }) {
        t.Fatalf("PMDESK did not report %q", raised)
    }
}

// TestDesktopProbe runs the PMApp desktop child sample. Set PMANYWHERE_TEST_PMDESK
// to a privately built PMDESK.EXE. It creates Right before Left, changes their
// owner relationship in place and reuses one procedure for the transparent badge.
func TestDesktopProbe(t *testing.T) {
    const (
        vkF6      = 0x25 // VK_F6 toggles Z order while Right retains focus.
        overlapX  = 170  // Within both colored rectangles in PM client pels.
        throughX  = 372  // Within the independent HT_TRANSPARENT badge.
        sampleY   = 145  // A horizontal scan through all three desktop children.
        badge     = "Pass through"
        left      = "Left"
        right     = "Right"
        noLayer   = ""
        noReport  = ""
        closed    = "No layers visible"
        rightOnly = "Right frame owner = frame Focus = client side"
        cascade   = "Right frame owner = Left Focus = Right"
        back      = "Right frame owner = Left Focus = Left"
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMDESK")

    checkDeskLayers(t, m, noLayer, closed)
    clickTrace(t, m, "Show layers")
    checkDeskLayers(t, m, noLayer, rightOnly, badge, left, right)

    y := m.Canvas().Height - 1 - sampleY

    if changed, err := m.PressControl(overlapX, y, noModifiers); err != nil || !changed {
        t.Fatal("press on the upper layer", err)
    }

    checkDeskLayers(t, m, noLayer, "Press on Right", badge, left, right)

    if err := m.Click(overlapX, y); err != nil || m.gesture.target != nullHandle {
        t.Fatal("release on the upper layer", err)
    }

    clickTrace(t, m, "Swap order")

    if err := m.Click(overlapX, y); err != nil {
        t.Fatal(err)
    }

    checkDeskLayers(t, m, noLayer, "Press on Left", badge, right, left)

    if err := m.Click(throughX, y); err != nil {
        t.Fatal(err)
    }

    checkDeskLayers(t, m, noLayer, "Press on client", badge, right, left)
    clickTrace(t, m, "Hide layers")
    checkDeskLayers(t, m, noLayer, closed)
    clickTrace(t, m, "Cascade")
    checkDeskLayers(t, m, right, cascade, badge, left, right)

    if err := m.Key(noCharacter, vkF6, noModifiers); err != nil {
        t.Fatal(err)
    }

    checkDeskLayers(t, m, right, cascade, badge, right, left)

    if err := m.Key(noCharacter, vkEsc, noModifiers); err != nil {
        t.Fatal(err)
    }

    checkDeskLayers(t, m, left, back, badge, left)

    if err := m.Key(noCharacter, vkEsc, noModifiers); err != nil || m.focus != m.clientHWND {
        t.Fatal("escape did not restore PM client focus", err)
    }

    checkDeskLayers(t, m, noLayer, closed)
    clickTrace(t, m, "Cascade")

    previous := m.popupFocus

    if err := m.DismissPopup(); err != nil || previous == nullHandle || m.focus != previous {
        t.Fatal("outside dismissal did not restore the opening control", err)
    }

    checkDeskLayers(t, m, noLayer, noReport)
    clickTrace(t, m, "Close")
}
