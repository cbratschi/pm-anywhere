package pm

import (
    "fmt"
    "strings"
    "testing"
)

// checkDeskHit reads the actual MPARAM2 words recorded by PMDESK.PAS.
// Each line is produced by the guest on receiving the three button messages.
func checkDeskHit(t *testing.T, m *Machine, code, flags int) {
    t.Helper()

    pair := fmt.Sprintf("%d/%d", code, flags)
    want := "Hit and flags Down " + pair + " Up " + pair + " Click " + pair

    for _, run := range m.Canvas().Runs {
        row := strings.Join(strings.Fields(run.Text), " ")

        if strings.HasPrefix(row, "Hit and flags") {
            if row != want {
                t.Errorf("got %q, want %q", row, want)
            }

            return
        }
    }

    t.Errorf("PMDESK did not receive button messages for hit %d", code)
}

// TestDesktopHitParameters preserves a private WM_HITTEST value alongside
// keyboard modifiers on press, release and click. Reordering the same two
// desktop children must change the hit result without changing focus.
func TestDesktopHitParameters(t *testing.T) {
    const (
        leftHit  = 701 // Private results from TLayer.WMHitTest in PMDESK.PAS.
        rightHit = 912
        overlapX = 170 // Physical sample inside both desktop rectangles.
        sampleY  = 145
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMDESK")

    clickTrace(t, m, "Show layers")

    y := m.Canvas().Height - 1 - sampleY

    if _, err := m.PressControl(overlapX, y, kcShift); err != nil {
        t.Fatal(err)
    }

    if err := m.ClickWithModifiers(overlapX, y, kcShift); err != nil {
        t.Fatal(err)
    }

    checkDeskHit(t, m, rightHit, kcShift)
    clickTrace(t, m, "Swap order")

    if err := m.ClickWithModifiers(overlapX, y, kcCtrl | kcShift); err != nil {
        t.Fatal(err)
    }

    checkDeskHit(t, m, leftHit, kcCtrl | kcShift)
    clickTrace(t, m, "Cascade")

    popup := m.Canvas().Popup

    if popup == nil {
        t.Fatal("missing desktop layer")
    }

    if err := m.PopupClickAt(popup.Handle, overlapX - popup.X, y - popup.Y); err != nil {
        t.Fatal(err)
    }

    checkDeskHit(t, m, rightHit, noModifiers)
}
