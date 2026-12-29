package pm

import (
    "math"
    "slices"
    "testing"
    "time"
)

// queueGet and its peers use the OS/2 Toolkit ordinals. Two application
// messages above WM_USER exercise filtering behind a physical drag event.
const (
    queueGet  = "PMWIN.915"
    queuePeek = "PMWIN.918"
    queueWait = "PMWIN.897"
    queueKeep = 0      // PM_NOREMOVE
    queueAny  = 0      // ulFirst and ulLast both zero.
    queueUser = 0x1000 // WM_USER
    queueTagA = queueUser + 1
    queueTagB = queueUser + 2
    queueQMSG = rasterPage + page / 2 // Leave the lower half available for callback code.
    queueID   = queueQMSG + dwordBytes
)

// TestMessageFilterOrder checks the visible result and all retained messages
// when a client peeks for a private post during WM_BUTTON1UP.
func TestMessageFilterOrder(t *testing.T) {
    const (
        qmsgTime = queueQMSG + 16 // Time, X and Y in the toolkit's packed 32-bit QMSG.
        qmsgX    = qmsgTime + dwordBytes
        qmsgY    = qmsgX + dwordBytes
        sentMS   = 123 // Milliseconds after virtual boot for the matching descendant.
    )

    m := newAPIMachine(t)
    panel, child := m.next(), m.next()
    m.parents[panel], m.parents[child] = m.clientHWND, panel
    m.timerOrigin = time.Now().Add(-time.Second)
    m.pointer = pair{140, 280}
    pending := []event{
        {m.clientHWND, wmButton1MotionEnd},
        {m.frameHWND, queueTagB},
        {nullHandle, queueTagB},
        {child, queueTagA},
    }

    for _, msg := range pending {
        m.post(msg)
    }

    point := pair{369, -27}
    m.pointer = point

    m.post(event{child, queueTagB})

    m.queue[len(pending)].posted = m.timerOrigin.Add(sentMS * time.Millisecond)
    m.pointer = pair{82, 103}
    tail := event{m.clientHWND, wmMouseMove}

    m.post(tail)

    all := slices.Clone(m.queue)
    poll := func(flags int) int {
        return callOrdinal(t, m, queuePeek, pmAnchor, queueQMSG, m.clientHWND, queueTagB, queueTagB, flags)
    }
    sample := messageSample{time: sentMS, at: point}

    if poll(queueKeep) != pmTrue || !slices.Equal(m.queue, all) || m.word(queueQMSG) != child ||
        m.word(queueID) != queueTagB || m.word(qmsgTime) != sentMS || m.word(qmsgX) != point[0] ||
        int(int32(m.word(qmsgY))) != point[1] || m.lastMessage != sample {
        t.Fatal("the peek changed the queue or sampled another post", queuedEvents(m.queue), m.lastMessage)
    }

    pending = append(pending, tail)

    if poll(pmRemove) != pmTrue || poll(queueKeep) != pmFalse || m.lastMessage != sample ||
        m.word(queueQMSG) != child || !slices.Equal(queuedEvents(m.queue), pending) {
        t.Fatal("removing a later match or polling again changed earlier input", queuedEvents(m.queue))
    }

    //the synthetic frame and client have no explicit parent entries
    if callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, m.frameHWND, queueTagA, queueTagA) != pmTrue ||
        m.word(queueQMSG) != child || m.word(queueID) != queueTagA {
        t.Fatal("the frame filter missed a nested descendant")
    }

    if callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, hwndDesktop, queueAny, queueAny) != pmTrue ||
        m.word(queueID) != wmButton1MotionEnd {
        t.Fatal("the skipped motion end was lost or reordered")
    }
}

// TestMessageFilterBounds exercises full ULONG identity comparisons, normal
// and reversed intervals, queue-only posts, WM_QUIT and PM error reporting.
func TestMessageFilterBounds(t *testing.T) {
    const (
        reservedBit = pmRemove << 1 // Only PM_REMOVE is defined in PMWIN.H.
        highMessage = math.MaxUint32
        invalid     = math.MaxUint32 // No virtual window can have this HWND.
    )

    m := newAPIMachine(t)
    messages := []event{
        {nullHandle, quit},
        {m.clientHWND, wmButton1Up},
        {m.clientHWND, wmButton1Down},
        {m.clientHWND, highMessage},
    }

    for _, msg := range messages {
        m.post(msg)
    }

    if callOrdinal(t, m, queuePeek, pmAnchor, queueQMSG, invalid) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, invalid) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        callOrdinal(t, m, queuePeek, pmAnchor, queueQMSG, nullHandle, queueAny, queueAny, reservedBit) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidFlag || !slices.Equal(queuedEvents(m.queue), messages) {
        t.Fatal("invalid HWND or options consumed a message or returned the wrong error")
    }

    get := func(first, last int) int {
        t.Helper()

        if callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, m.clientHWND, first, last) != pmTrue {
            t.Fatalf("missing message in filter %#x..%#x", first, last)
        }

        return m.word(queueID)
    }

    if get(wmButton1DblClk, wmMouseMove) != highMessage ||
        get(wmButton1Down, wmButton1Up) != wmButton1Up ||
        get(wmButton1Down, wmButton1Up) != wmButton1Down {
        t.Fatal("wrong unsigned range, reversed interval or endpoint")
    }

    if callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, nullHandle, wmChar, wmChar) != wait ||
        callOrdinal(t, m, queueGet, pmAnchor, queueQMSG) != pmFalse ||
        m.word(queueID) != quit || len(m.queue) != 0 {
        t.Fatal("unrelated input consumed WM_QUIT or the unfiltered call missed it")
    }
}

// TestMessageFilterCapture resolves the release HWND before filtering, but
// retains the physical event so changing capture still affects its delivery.
func TestMessageFilterCapture(t *testing.T) {
    m := newAPIMachine(t)
    child := m.next()
    m.parents[child] = m.clientHWND
    m.capture = child

    m.post(event{m.clientHWND, wmButton1Up})
    m.post(event{m.clientHWND, queuedButtonUp})

    poll := func() int {
        return callOrdinal(t, m, queuePeek, pmAnchor, queueQMSG, child, wmButton1Up, wmButton1Up, queueKeep)
    }

    if poll() != pmTrue || m.word(queueQMSG) != child || m.word(queueID) != wmButton1Up ||
        m.queue[1].event[1] != queuedButtonUp {
        t.Fatal("capture was applied to the wrong queued release")
    }

    m.capture = nullHandle

    if poll() != pmFalse {
        t.Fatal("the nonremoving peek fixed the release target too early")
    }
}

// TestMessageFilterInvalidation rechecks a blocked owner's filter after
// destruction, preserving unrelated input while reporting PMERR_INVALID_HWND.
func TestMessageFilterInvalidation(t *testing.T) {
    m := newAPIMachine(t)
    target := m.next()
    m.parents[target] = m.clientHWND
    pending := event{m.frameHWND, queueTagB}

    m.post(pending)

    get := func() int {
        return callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, target, queueTagB, queueTagB)
    }

    if get() != wait || m.queueReady() {
        t.Fatal("an unrelated event woke the waiting window")
    }

    m.destroying[target] = true

    if !m.queueReady() || get() != pmFalse || m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        m.queueWait != (messageFilter{}) || !slices.Equal(queuedEvents(m.queue), []event{pending}) {
        t.Fatal("destroying the receiver left a stale wait or consumed another window's post")
    }
}

// TestMessageWaitInspection distinguishes a new post from an old message
// with the same timestamp. Waiting must not retrieve or restamp either one.
func TestMessageWaitInspection(t *testing.T) {
    m := newAPIMachine(t)

    m.post(event{m.clientHWND, queueTagB})

    await := func() int {
        return callOrdinal(t, m, queueWait, pmAnchor, queueTagB, queueTagB)
    }

    if await() != pmTrue ||
        callOrdinal(t, m, queuePeek, pmAnchor, queueQMSG, nullHandle, queueAny, queueAny, queueKeep) != pmTrue ||
        await() != wait {
        t.Fatal("WinWaitMsg ignored the last queue inspection")
    }

    sample := m.lastMessage
    m.pointer = pair{81, 99}

    m.post(event{m.clientHWND, queueTagA})

    if await() != wait {
        t.Fatal("a new message of the wrong type completed the wait")
    }

    m.post(event{m.clientHWND, queueTagB})

    m.queue[2].posted = m.queue[0].posted
    before := slices.Clone(m.queue)

    if await() != pmTrue || m.lastMessage != sample || !slices.Equal(m.queue, before) ||
        callOrdinal(t, m, queueGet, pmAnchor, queueQMSG) != pmTrue || await() != wait {
        t.Fatal("a same-tick post was lost, consumed or reused after WinGetMsg")
    }
}

// TestMessageWaitTimer keeps ineligible object timers dormant while a
// filtered WinGetMsg sleeps, and delivers an eligible timer behind input.
func TestMessageWaitTimer(t *testing.T) {
    const timerID = 27 // Shared identifier on separate object windows.

    m := newAPIMachine(t)
    a, b := m.next(), m.next()
    now := time.Now()
    m.parents[a], m.parents[b] = hwndObject, hwndObject
    m.windowTimers = map[pair]windowTimer{
        {a, timerID}: {next: now.Add(-time.Second), interval: time.Second},
        {b, timerID}: {next: now, interval: time.Second},
    }
    pending := event{m.clientHWND, wmChar}

    m.post(pending)

    get := func(window, id int) int {
        return callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, window, id, id)
    }

    if get(m.clientHWND, wmButton1Up) != wait || m.WakeDelay() != noWake {
        t.Fatal("a filtered-out timer repeatedly woke a sleeping caller")
    }

    if get(b, wmTimer) != pmTrue || m.word(queueQMSG) != b || m.word(queueID) != wmTimer ||
        !slices.Equal(queuedEvents(m.queue), []event{pending}) || m.WakeDelay() != nextTurn {
        t.Fatal("a pending input or unrelated timer was lost", queuedEvents(m.queue))
    }
}

// filteredQueueMachine builds a tiny x86 client or worker that waits for
// tag B. Each call pushes the PMWIN.H arguments in reverse declaration order,
// calls the assigned import trap, and removes its arguments before returning.
func filteredQueueMachine(t *testing.T, api string) *Machine {
    t.Helper()

    const (
        waitSlot = 0 // The requested queue API precedes WinSendMsg in this fixture.
        sendSlot = 1
        send     = "PMWIN.920"
    )

    args := []int{pmAnchor, queueQMSG, client, queueTagB, queueTagB}

    if api == queueWait {
        args = []int{pmAnchor, queueTagB, queueTagB}
    }

    var code []byte

    for i := len(args) - 1; i >= 0; i-- {
        code = append(code, 0x68)
        code = le.AppendUint32(code, uint32(args[i]))
    }

    code = append(code, 0xb8)
    code = le.AppendUint32(code, uint32(trapAddress(waitSlot)))
    code = append(code, 0xff, 0xd0, 0x83, 0xc4, byte(len(args) * dwordBytes), nearReturn)

    m := newCallbackMachine(t, code)
    m.canOpenModal = m.bindImports([]string{api, send}) & mayOpenModal != 0
    m.procs[m.clientHWND] = rasterPage

    //the entry point synchronously sends a window message to the callback
    m.set(ip, trapAddress(sendSlot))
    m.words(m.reg(sp), traps, m.clientHWND, queueUser, unusedParam, unusedParam)

    return m
}

// TestMessageNestedWait verifies the x86 window procedure can yield to
// its host, resume on matching input, or unwind cleanly during shutdown.
func TestMessageNestedWait(t *testing.T) {
    for _, api := range []string{queueGet, queueWait} {
        m := filteredQueueMachine(t, api)
        pending := event{m.clientHWND, queueTagA}

        m.post(pending)

        if err := m.Run(); err != nil || m.stopped || m.Busy() || m.depth == rootDepth {
            t.Fatalf("%s did not preserve the callback: %v", api, err)
        }

        m.post(event{m.clientHWND, queueTagB})

        if err := m.Run(); err != nil || !m.stopped || m.depth != rootDepth || m.ExitCode != rcOK {
            t.Fatalf("%s did not return after posting tag B: %v", api, err)
        }

        want := []event{pending}

        if api == queueWait {
            want = append(want, event{m.clientHWND, queueTagB})
        } else if m.word(queueID) != queueTagB {
            t.Fatal("the interrupted WinGetMsg lost its QMSG destination")
        }

        if !slices.Equal(queuedEvents(m.queue), want) {
            t.Fatalf("%s left the wrong messages: %v", api, queuedEvents(m.queue))
        }
    }

    m := filteredQueueMachine(t, queueGet)

    if err := m.Run(); err != nil || m.depth == rootDepth {
        t.Fatal("the cancellation fixture did not suspend", err)
    }

    m.Close()

    if m.depth != rootDepth || m.queueWait != (messageFilter{}) || !m.stopped {
        t.Fatal("closing the guest retained its nested wait")
    }
}

// TestMessageWorkerWait prevents repeated scheduling of a worker whose
// presentation still contains an unrelated message. The matching post
// must resume its saved call and release its stack exactly once.
func TestMessageWorkerWait(t *testing.T) {
    const workerID = pmThreadID + 1 // First secondary thread.

    for _, api := range []string{queueGet, queueWait} {
        m := filteredQueueMachine(t, api)
        m.workers = []worker{{id: workerID, entry: rasterPage, stack: minWorkerStack}}

        m.post(event{m.clientHWND, queueTagA})
        m.runWorker()

        if !m.waitingForMessage() || len(m.workers) != 0 || len(m.blocked) == 0 {
            t.Fatalf("%s rescheduled the blocked owner for an ineligible post", api)
        }

        m.post(event{m.clientHWND, queueTagB})

        if !m.waitingForMessage() || len(m.workers) == 0 || len(m.blocked) != 0 {
            t.Fatalf("%s did not resume the waiting owner", api)
        }

        m.runWorker()

        if m.threadSlots != 0 || len(m.workers) != 0 || len(m.blocked) != 0 ||
            m.queue[0].event[1] != queueTagA || api == queueGet && m.word(queueID) != queueTagB {
            t.Fatalf("%s left a worker or consumed unrelated input", api)
        }
    }
}
