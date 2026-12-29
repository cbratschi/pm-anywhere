package pm

import (
    "image"
    "math"
    "slices"
    "testing"
    "time"
)

// queueMP1 points to the first MPARAM in the Toolkit QMSG layout.
const queueMP1 = queueID + dwordBytes

// advanceTimer makes the window's next timer due and lets the real
// message loop remove it. No WM_TIMER is posted by a host or a test.
func advanceTimer(t testing.TB, m *Machine, h int) error {
    t.Helper()

    _, serial := m.timerDetails(h)

    for key, timer := range m.windowTimers {
        if key[0] != h || timer.serial != serial {
            continue
        }

        timer.next = time.Now()
        m.windowTimers[key] = timer

        if m.WakeDelay() != nextTurn {
            t.Fatal("due timer did not wake the guest", key)
        }

        _, err := m.WakeWorker()

        return err
    }

    t.Fatal("no live timer on window", h)

    return nil
}

// The Toolkit ordinals keep timer tests on the same ABI as an imported LX
// procedure. A timer ID is the low USHORT of WM_TIMER.mp1.
const (
    startPMTimer = "PMWIN.884"
    stopPMTimer  = "PMWIN.885"
)

// TestWindowTimerQueue checks a timer with no HWND, including PM_NOREMOVE,
// ordinary post priority, WinWaitMsg, and cancellation before removal.
func TestWindowTimerQueue(t *testing.T) {
    const (
        ignoredID = 541   // The queue supplies its own ID even when this argument is nonzero.
        periodMS  = 10000 // Keep deadlines in the future until the test advances them.
        timers    = 2     // Simultaneous requests with the same ignored input ID.
    )

    m := newAPIMachine(t)
    start := func() int {
        return callOrdinal(t, m, startPMTimer, pmAnchor, nullHandle, ignoredID, periodMS)
    }
    peek := func(flags int) int {
        return callOrdinal(t, m, queuePeek, pmAnchor, queueQMSG, nullHandle, queueAny, queueAny, flags)
    }
    first, second := start(), start()

    if first == noTimerID || first == second || len(m.windowTimers) != timers ||
        first >= tidUserMax || second >= tidUserMax || peek(queueKeep) != pmFalse {
        t.Fatal("queue timers did not receive unique IDs and independent deadlines")
    }

    key := pair{nullHandle, first}
    timer := m.windowTimers[key]
    timer.next = time.Now().Add(-timer.interval)
    m.windowTimers[key] = timer

    if callOrdinal(t, m, queueWait, pmAnchor, wmTimer, wmTimer) != pmTrue ||
        peek(queueKeep) != pmTrue || m.word(queueQMSG) != nullHandle ||
        m.word(queueID) != wmTimer || m.word(queueMP1) != first ||
        m.word(queueMP1 + dwordBytes) != unusedParam || len(m.queue) != 0 ||
        m.windowTimers[key].next != timer.next {
        t.Fatal("PM_NOREMOVE consumed, queued or changed the timer message")
    }

    if callOrdinal(t, m, queueWait, pmAnchor, wmTimer, wmTimer) != wait ||
        m.WakeDelay() == nextTurn {
        t.Fatal("an already observed timer woke WinWaitMsg again")
    }

    m.post(event{m.clientHWND, wmChar})

    if peek(pmRemove) != pmTrue || m.word(queueID) != wmChar || peek(queueKeep) != pmTrue ||
        callOrdinal(t, m, stopPMTimer, pmAnchor, nullHandle, first) != pmTrue ||
        callOrdinal(t, m, stopPMTimer, pmAnchor, nullHandle, first) != pmFalse ||
        peek(pmRemove) != pmFalse || callOrdinal(t, m, stopPMTimer, pmAnchor, nullHandle, second) != pmTrue ||
        m.WakeDelay() != noWake {
        t.Fatal("a higher-priority post, canceled timeout or idle wake was mishandled")
    }
}

// TestWindowTimerLifetime starts timers on ordinary clients and siblings
// before any pointer arrives. Identical IDs share a clock only on the same HWND.
func TestWindowTimerLifetime(t *testing.T) {
    const (
        firstID      = 12   // Same guest ID on two windows.
        secondID     = 97   // A separate clock on the first window.
        expected     = 3    // Two on the client and one on its child.
        periodMS     = 8000 // No real deadline may expire in this test.
        resetMS      = 5000
        invalid      = 0xbad // Never allocated by the fixture.
        fastestClock = 0     // PM requests the fastest system clock rate.
    )

    m := newAPIMachine(t)
    client, child := m.clientHWND, m.next()
    m.parents[child] = client
    start := func(h, id, ms int) int {
        return callOrdinal(t, m, startPMTimer, pmAnchor, h, id, ms)
    }

    if start(invalid, firstID, periodMS) != noTimerID ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        callOrdinal(t, m, stopPMTimer, pmAnchor, invalid, firstID) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND {
        t.Fatal("invalid timer window did not report PMERR_INVALID_HWND")
    }

    if start(child, firstID, periodMS) != firstID ||
        start(client, firstID, periodMS) != firstID ||
        start(client, secondID, periodMS) != secondID ||
        len(m.windowTimers) != expected || m.WakeDelay() == noWake {
        t.Fatal("the timer key must include both the window and the identifier")
    }

    key := pair{client, firstID}
    other := m.windowTimers[pair{client, secondID}]
    timer := m.windowTimers[key]
    timer.next = time.Now()
    m.windowTimers[key] = timer

    if start(client, firstID, resetMS) != firstID ||
        m.windowTimers[key].interval != resetMS * time.Millisecond ||
        m.windowTimers[pair{client, secondID}] != other ||
        m.winPeekMsg(params{pmAnchor, queueQMSG, client, wmTimer, wmTimer, pmRemove}) != pmFalse {
        t.Fatal("restarting a timer retained an overdue message or reset another ID")
    }

    key = pair{child, firstID}
    timer = m.windowTimers[key]
    timer.next = time.Now()
    m.windowTimers[key] = timer

    if callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, client, wmTimer, wmTimer) != pmTrue ||
        m.word(queueQMSG) != child || m.word(queueMP1) != firstID ||
        !m.windowTimers[key].next.After(timer.next) {
        t.Fatal("a filtered parent missed a child's recurring timer")
    }

    if start(client, firstID, fastestClock) != firstID ||
        m.windowTimers[pair{client, firstID}].interval != pmClockTick {
        t.Fatal("zero interval did not use the virtual system tick")
    }

    m.destroyWindow(client)

    if len(m.windowTimers) != 0 || m.WakeDelay() != noWake {
        t.Fatal("destroying the parent left a subtree timer running")
    }
}

// TestWindowTimerUnsigned keeps a full ULONG duration on the guest side.
// A host timer accepts a signed 32-bit delay and must recheck later.
func TestWindowTimerUnsigned(t *testing.T) {
    const timerID = 11 // User timer identity below TID_USERMAX.

    m := newAPIMachine(t)
    key := pair{m.clientHWND, timerID}
    interval := uint32(math.MaxUint32)

    if callOrdinal(t, m, startPMTimer, pmAnchor, key[0], key[1], int(interval)) != timerID ||
        m.windowTimers[key].interval != time.Duration(interval) * time.Millisecond ||
        m.WakeDelay() != math.MaxInt32 {
        t.Fatal("a long Warp timeout narrowed to an immediate host wake")
    }

    _, serial := m.timerDetails(key[0])
    m.hotWindow = key[0]
    calls := m.Calls

    if err := m.PointerTimeout(key[0], serial); err != nil || m.Calls != calls {
        t.Fatal("an early callback ran the guest", err)
    }
}

// TestWindowTimerOverlay verifies a custom desktop window over an ordinary
// client. Neither a left panel nor a timer is needed for display. The
// transparent window handles hit testing without taking input or focus.
func TestWindowTimerOverlay(t *testing.T) {
    const (
        guestClass = "Transient"
        callback   = 0 // Slot of the test's physical hit handler.
        frameX     = 110
        frameY     = 38
        clientX    = 7
        clientY    = 14
        layerX     = 129
        layerY     = 73
        layerW     = 47
        layerH     = 16
        sampleX    = 16 // Client position (16, 30) overlaps the desktop child.
        sampleY    = 30
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.sizes[m.frameHWND] = pair{apiSurfaceExtent + clientX, apiSurfaceExtent + clientY}
    m.sizes[m.clientHWND] = pair{apiSurfaceExtent, apiSurfaceExtent}
    m.origins[m.frameHWND] = pair{frameX, frameY}
    m.origins[m.clientHWND] = pair{clientX, clientY}
    m.procs[m.clientHWND] = trapAddress(callback)
    m.focus = m.clientHWND
    m.Labels = []TextRun{{Window: m.clientHWND, Text: "Client"}}
    cover := routingChild(m, hwndDesktop, pair{layerX, layerY}, pair{layerW, layerH})
    m.fields[cover] = windowFields{class: guestClass}
    m.classes[guestClass] = windowClass{style: csHitTest, proc: trapAddress(callback)}
    m.marks[cover] = []Mark{{W: layerW, H: layerH}}

    var request event

    record := func(_ *Machine, p params) int {
        request = event{p[0], p[1], p[2], p[3]}
        result := htTransparent

        return int(uint32(result))
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: guestClass, call: record}}}
    ordinary := m.Canvas()
    compound := m.tipView(true)

    if ordinary == nil || ordinary.Tip == nil || ordinary.Tip.Handle != cover ||
        ordinary.Tip.X != layerX - frameX - clientX ||
        ordinary.Tip.Y != frameY + clientY + apiSurfaceExtent - layerY - layerH ||
        compound == nil || compound.X != layerX - frameX ||
        compound.Y != ordinary.Tip.Y || m.InBrowser() || !m.TracksClientPointer() {
        t.Fatal("a nonactivating layer depended on a particular client layout")
    }

    m.pointer = pair{frameX + clientX + sampleX, frameY + clientY + sampleY}
    target, hit, err := m.surfaceHit(m.clientHWND, image.Pt(sampleX, sampleY))

    if err != nil {
        t.Fatal(err)
    }

    if request != (event{cover, wmHitTest, m.localPointer(cover), unusedParam}) ||
        target != m.clientHWND || hit != htNormal || m.focus != m.clientHWND {
        t.Fatal("the transparent desktop child intercepted its client", request, target, hit)
    }

    m.values[pair{cover, qwlStyle}] &^= wsVisible

    if m.Canvas().Tip != nil || m.WakeDelay() != noWake {
        t.Fatal("hiding an overlay did not restore the idle presentation")
    }
}

// TestWindowTimerMotion checks Warp mouse transitions at the actual desktop
// position. Departing the client never generates a move to a made-up point.
func TestWindowTimerMotion(t *testing.T) {
    const (
        callback = 0 // The only registered client in this fixture.
        startX   = 11
        startY   = 19
        exitX    = -3 // Three pels beyond the client's left edge.
        exitY    = 24
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.sizes[m.clientHWND] = pair{apiSurfaceExtent, apiSurfaceExtent}
    m.procs[m.clientHWND] = trapAddress(callback)

    if _, err := m.MovePointer(startX, startY); err != nil {
        t.Fatal(err)
    }

    point := m.localPointer(m.clientHWND)

    if _, err := m.LeavePointer(exitX, exitY); err != nil {
        t.Fatal(err)
    }

    want := []event{
        {m.clientHWND, wmMouseEnter, point},
        {m.clientHWND, wmMouseMove, point, htNormal},
        {m.clientHWND, wmMouseLeave, exitX & wordMask | (apiSurfaceExtent - 1 - exitY) << wordBits},
    }

    if !slices.Equal(queuedEvents(m.queue), want) || m.hotWindow != nullHandle {
        t.Fatal("unexpected departure sequence", queuedEvents(m.queue))
    }
}
