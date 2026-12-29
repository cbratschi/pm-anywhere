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

// TestClientClickSequence requires consecutive primary presses in the
// virtual desktop's double-click rectangle, even across native host windows.
func TestClientClickSequence(t *testing.T) {
    const (
        ownerID  = 0x420 // Independent PM clients in a single process.
        dialogID = 0x421
        otherID  = 0x424 // A different button in the owner.
        buttonID = 0x423
        startX   = 17    // Interior point in the owner, in desktop pels.
        startY   = 29
    )

    m := &Machine{Presentation: newPresentation()}
    down := func(client, button, x, y int, paired bool) {
        t.Helper()

        m.clientHWND = client
        m.buttonOrigin = button
        m.pointer = pair{x, y}

        m.recordClientPress()

        if m.clientPress.paired != paired {
            t.Fatalf("press on %d in %d at %v, want paired %v", button, client, m.pointer, paired)
        }
    }

    down(ownerID, buttonID, startX, startY, false)
    down(ownerID, buttonID, startX, startY, true)
    down(dialogID, buttonID, startX, startY, false)
    down(ownerID, buttonID, startX, startY, false)
    down(ownerID, otherID, startX, startY, false)
    down(ownerID, otherID, startX + systemValue(svCxDblClk), startY, false)
    down(ownerID, otherID, startX + systemValue(svCxDblClk), startY + systemValue(svCyDblClk), false)
}

// TestDeferredDialogRelease retains the first release and its original
// modifiers. A nested dialog can reuse both PM handles during a callback.
func TestDeferredDialogRelease(t *testing.T) {
    const (
        x = 18 // Client-relative position in the synthetic dialog.
        y = 12
    )

    m := &Machine{Presentation: newPresentation(), computing: true}
    m.modal = &modalDialog{}

    if err := m.Click(x, y); err != nil {
        t.Fatal(err)
    }

    if m.pendingRelease != nil {
        t.Fatal("queued an unpaired release while the guest was busy")
    }

    m.PressButton(x, y)

    if err := m.DoubleClick(x, y, kcShift); err != nil {
        t.Fatal(err)
    }

    if err := m.Click(x, y); err != nil {
        t.Fatal(err)
    }

    release := m.pendingRelease

    if release == nil || release.kind != releaseDoubleClick || release.modifiers != kcShift ||
        release.x != x || release.y != y || !m.trackingButton {
        t.Fatalf("lost the first pending release: %+v", release)
    }

    m.computing = false
    m.modal = &modalDialog{}

    if err := m.finishRelease(release); err != nil {
        t.Fatal(err)
    }

    if !m.trackingButton {
        t.Fatal("a stale release ended a press in a replacement dialog")
    }
}

// TestDeferredDialogCancel checks that losing capture cancels a suspended
// press without activating the control or leaving it depressed on resume.
func TestDeferredDialogCancel(t *testing.T) {
    const outside = -1 // Negative coordinates cancel the host's active press.

    m := &Machine{Presentation: newPresentation(), computing: true}

    m.PressButton(0, 0)

    if _, err := m.PressControl(outside, outside, noModifiers); err != nil {
        t.Fatal(err)
    }

    if !m.trackingButton || m.pendingRelease == nil {
        t.Fatal("capture loss interrupted a suspended press")
    }

    m.computing = false

    if err := m.finishRelease(m.pendingRelease); err != nil {
        t.Fatal(err)
    }

    if m.trackingButton || len(m.queue) != 0 {
        t.Fatal("canceling the press left a gesture or posted a command")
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

    if got := m.eventAt(0); got != (event{parent, wmButton1Up, at, flags}) {
        t.Fatalf("uncaptured release %v", got)
    }

    m.capture = child

    if got := m.eventAt(0); got != (event{child, wmButton1Up, childPoint, flags}) ||
        m.queue[0].event != queued {
        t.Fatalf("captured release %v, queue %v", got, m.queue)
    }

    m.queue[0].event[1] = wmButton1Up

    if got := m.eventAt(0); got != m.queue[0].event {
        t.Fatalf("guest post redirected to %v", got)
    }
}
