package pm

import (
    "testing"
    "time"
)

// TestQueueSkipsDestroyedOwners closes a dialog and its containing frame in
// one callback. The next message belongs to the surviving document.
func TestQueueSkipsDestroyedOwners(t *testing.T) {
    m := newAPIMachine(t)
    document := m.Presentation

    m.pushFrame()

    owner := m.Presentation

    m.pushFrame()

    dialog := m.Presentation
    dialog.templateWindow = true
    dialog.parents[dialog.clientHWND] = owner.clientHWND
    owner.parents[owner.clientHWND] = owner.frameHWND
    owner.parents[owner.frameHWND] = hwndDesktop

    m.destroyWindow(owner.frameHWND)

    if !owner.destroying[owner.frameHWND] || !dialog.destroying[dialog.frameHWND] {
        t.Fatal("destroying the container should also destroy its embedded dialog")
    }

    index, result := m.selectMessage(messageFilter{}, false)

    if m.Presentation != document || m.serial != dialog.serial ||
        result != pmTrue || index == noMessage || index == timerMessage ||
        m.queue[index].event != (event{document.clientHWND, paint}) {
        t.Fatalf("window chain after closing the embedded dialog = %v, queue = %v", m.Frames(), queuedEvents(m.queue))
    }
}

// queuedEvents returns the message words for tests of message ordering,
// which should be independent of when the messages were posted.
func queuedEvents(queue []queuedMessage) []event {
    events := make([]event, len(queue))

    for i, msg := range queue {
        events[i] = msg.event
    }

    return events
}

// TestMessageSamples checks the packed QMSG layout against PMWIN.H and
// the last retrieved time and point after both peeking and removing.
func TestMessageSamples(t *testing.T) {
    const (
        get        = "PMWIN.915"
        peek       = "PMWIN.918"
        position   = "PMWIN.818"
        timestamp  = "PMWIN.819"
        live       = "PMWIN.823"
        start      = rasterPage // Writable scratch space for one QMSG and a separate POINTL.
        qmsgTime   = 16         // Byte offsets in the 32-bit toolkit QMSG.
        qmsgX      = 20
        qmsgY      = 24
        reserved   = 28
        out        = start + 32
        keep       = 0   // PM_NOREMOVE
        firstTime  = 145 // Synthetic input times in milliseconds from virtual boot.
        secondTime = 277
        systemOnly = 0 // Reserved QMSG value returned by the virtual queue.
    )

    m := newAPIMachine(t)
    first := pair{37, 123}
    second := pair{-9, 416}
    current := pair{302, 64}
    m.timerOrigin = time.Now().Add(-time.Second)
    m.origins[m.frameHWND] = pair{155, 62}
    m.pointer = first

    m.post(event{m.clientHWND, wmMouseMove})

    m.pointer = second

    m.post(event{m.clientHWND, wmButton1Up})

    m.pointer = current
    m.queue[0].posted = m.timerOrigin.Add(firstTime * time.Millisecond)
    m.queue[1].posted = m.timerOrigin.Add(secondTime * time.Millisecond)

    verify := func(want pair, when int) {
        t.Helper()

        if m.word(start + qmsgTime) != when || int(int32(m.word(start + qmsgX))) != want[0] ||
            int(int32(m.word(start + qmsgY))) != want[1] || m.word(start + reserved) != systemOnly {
            t.Fatalf("wrong QMSG sample, expected %v at %d ms", want, when)
        }

        if callOrdinal(t, m, position, pmAnchor, out) != pmTrue ||
            int(int32(m.word(out))) != want[0] || int(int32(m.word(out + dwordBytes))) != want[1] ||
            callOrdinal(t, m, timestamp, pmAnchor) != when {
            t.Fatalf("message query disagrees with QMSG %v at %d ms", want, when)
        }

        if callOrdinal(t, m, live, hwndDesktop, out) != pmTrue ||
            m.word(out) != current[0] || m.word(out + dwordBytes) != current[1] {
            t.Fatal("queue inspection moved the current pointer")
        }
    }

    if callOrdinal(t, m, peek, pmAnchor, start, nullHandle, unusedParam, unusedParam, keep) != pmTrue {
        t.Fatal("peek missed the first event")
    }

    verify(first, firstTime)

    if callOrdinal(t, m, get, pmAnchor, start, nullHandle, unusedParam, unusedParam) != pmTrue {
        t.Fatal("peek removed the first message")
    }

    verify(first, firstTime)

    if callOrdinal(t, m, peek, pmAnchor, start, nullHandle, unusedParam, unusedParam, pmRemove) != pmTrue {
        t.Fatal("removing peek missed the next message")
    }

    verify(second, secondTime)

    if callOrdinal(t, m, peek, pmAnchor, start, nullHandle, unusedParam, unusedParam, keep) != pmFalse ||
        callOrdinal(t, m, position, pmAnchor, nullPointer) != pmFalse {
        t.Fatal("empty queue or null result buffer was accepted")
    }

    verify(second, secondTime)
}
