package pm

import "testing"

// TestDialogButtonCapture checks that a drag cannot activate a neighboring
// button and that returning to the original control restores its bevel.
func TestDialogButtonCapture(t *testing.T) {
    m := &Machine{Presentation: newPresentation()}

    m.sizes[m.clientHWND] = pair{120, 40}
    m.dialogItems = []dialogItem{{
        Handle: 1,
        Class:  3,
        Style:  0x80000000,
        X:      10,
        Y:      10,
        W:      40,
        H:      20,
    }, {
        Handle: 2,
        Class:  3,
        Style:  0x80000000,
        X:      70,
        Y:      10,
        W:      40,
        H:      20,
    }}

    if !m.PressButton(20, 20) || m.pressed != 1 {
        t.Fatal("the first button did not depress")
    }

    if !m.TrackButton(80, 20) || m.pressed != 0 {
        t.Fatal("the neighboring button took over the press")
    }

    if !m.TrackButton(30, 20) || m.pressed != 1 {
        t.Fatal("the original button did not depress on reentry")
    }

    if m.releaseButton(80, 20) || m.pressed != 0 || m.trackingButton {
        t.Fatal("a release over a different button was accepted")
    }

    m.PressButton(60, 20)

    if m.TrackButton(80, 20) || m.releaseButton(80, 20) {
        t.Fatal("a press in the gap activated a button")
    }

    m.PressButton(80, 20)
    m.TrackButton(-2, 20)

    if !m.releaseButton(90, 20) || m.pressed != 0 || m.trackingButton {
        t.Fatal("release over the original button did not finish tracking")
    }

    m.PressButton(20, 20)
    m.PressButton(-1, -1)

    if m.TrackButton(20, 20) || !m.releaseButton(80, 20) {
        t.Fatal("a canceled press blocked a subsequent direct click")
    }
}

// TestQueuedButtonRelease verifies that capture applies at delivery time.
// An explicit application post and a nonremoving peek retain their targets.
func TestQueuedButtonRelease(t *testing.T) {
    const (
        parent     = 10 // Synthetic PM client handle.
        child      = 11 // Bitmap window to the right and below the client origin.
        flags      = kcShift << wordBits
        at         = 8 | 6 << wordBits
        childPoint = 0xfffc | 11 << wordBits // Signed coordinates (-4, 11).
    )

    m := &Machine{Presentation: newPresentation()}
    queued := event{parent, queuedButtonUp, at, flags}

    m.parents[child] = parent
    m.origins[child] = pair{12, -5}

    m.post(queued)

    if got := m.frontEvent(); got != (event{parent, wmButton1Up, at, flags}) {
        t.Fatalf("uncaptured release %v", got)
    }

    m.capture = child

    if got := m.frontEvent(); got != (event{child, wmButton1Up, childPoint, flags}) ||
        m.queue[0] != queued {
        t.Fatalf("captured release %v, queue %v", got, m.queue)
    }

    m.queue[0][1] = wmButton1Up

    if got := m.frontEvent(); got != m.queue[0] {
        t.Fatalf("guest post redirected to %v", got)
    }
}
