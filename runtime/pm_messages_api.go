package pm

import "time"

// pmAnchor and pmQueue are the virtual HAB and HMQ for a PM session.
// hwndObject and hwndDesktop are the OS/2 object and desktop windows.
const (
    pmAnchor          = 16
    pmQueue           = 17
    hwndObject        = 2   // HWND_OBJECT
    maxQueuedMessages = 256 // Bound pending events before returning to guest code.
)

// winInitialize returns the private anchor block shared by the session.
func (m *Machine) winInitialize(_ params) int {
    return pmAnchor
}

// winQueryAnchorBlock returns the anchor for a guest window.
func (m *Machine) winQueryAnchorBlock(_ params) int {
    return pmAnchor
}

// winTerminate acknowledges PM shutdown before the machine releases its resources.
func (m *Machine) winTerminate(_ params) int {
    return pmTrue
}

// winCreateMsgQueue returns the process-local PM message queue.
func (m *Machine) winCreateMsgQueue(_ params) int {
    return pmQueue
}

// winDestroyMsgQueue acknowledges release of the session queue.
func (m *Machine) winDestroyMsgQueue(_ params) int {
    return pmTrue
}

// winQueryQueueInfo writes the virtual PM thread's MQINFO without removing messages.
// An invalid handle, a null destination, or a short buffer leaves guest memory intact.
func (m *Machine) winQueryQueueInfo(p params) int {
    const infoBytes = 5 * dwordBytes // MQINFO.cb, pid, tid, cmsgs, and pReserved.

    if p[0] != pmQueue || p[1] == nullPointer || p[2] < infoBytes {
        return pmFalse
    }

    m.words(p[1], infoBytes, pmProcessID, pmThreadID, len(m.queue), nullPointer)

    return pmTrue
}

// winGetMsg removes the front message or yields to the host for input.
func (m *Machine) winGetMsg(p params) int {
    return m.nextMessage(p, true)
}

// winPeekMsg checks for a message using the supplied removal flags without blocking.
func (m *Machine) winPeekMsg(p params) int {
    return m.nextMessage(p, false)
}

// winDispatchMsg reads the four contiguous QMSG words in one transfer and dispatches
// them to the owning window.
func (m *Machine) winDispatchMsg(p params) int {
    const (
        messageOffset = dwordBytes                 // QMSG.msg after hwnd.
        firstParam    = messageOffset + dwordBytes // QMSG.mp1
        secondParam   = firstParam + dwordBytes    // QMSG.mp2
        dispatchBytes = secondParam + dwordBytes   // Time and pointer position are not sent.
    )

    msg := m.read(p[1], dispatchBytes)

    return m.send(
        int(le.Uint32(msg)),
        int(le.Uint32(msg[messageOffset:])),
        int(le.Uint32(msg[firstParam:])),
        int(le.Uint32(msg[secondParam:])),
    )
}

// winSendMsg dispatches synchronously on the owning frame and returns its result.
func (m *Machine) winSendMsg(p params) int {
    return m.sendWindowMessage(p)
}

// winPostMsg appends a message for later delivery on the owning queue.
func (m *Machine) winPostMsg(p params) int {
    m.post(event{p[0], p[1], p[2], p[3]})

    return pmTrue
}

// winShutdownSystem requests shutdown of the originating guest queue only.
func (m *Machine) winShutdownSystem(p params) int {
    if p[0] != pmAnchor || p[1] != pmQueue {
        return pmFalse
    }

    //only the originating virtual PM session can receive this request
    m.post(event{nullHandle, quit})

    return pmTrue
}

// winCancelShutdown acknowledges a cancellation without affecting the host session.
func (m *Machine) winCancelShutdown(_ params) int {
    return pmTrue
}

// objectTimer runs on the PM message queue of a registered HWND_OBJECT
// child. The monotonic deadline advances by complete intervals on delivery.
type objectTimer struct {
    next     time.Time
    interval time.Duration
}

// postObjectTimer posts one due WM_TIMER behind pending input, coalescing
// missed periods. A busy guest or modal dialog defers delivery until idle.
func (m *Machine) postObjectTimer(now time.Time) {
    if m.Presentation == nil || len(m.objectTimers) == 0 || m.Busy() ||
        m.stopped || m.Modal() || len(m.queue) != 0 {
        return
    }

    var selected pair
    var due objectTimer

    for key, timer := range m.objectTimers {
        if timer.next.After(now) {
            continue
        }

        if due.next.IsZero() || timer.next.Before(due.next) ||
            timer.next.Equal(due.next) && (key[0] < selected[0] || key[0] == selected[0] && key[1] < selected[1]) {
            selected, due = key, timer
        }
    }

    if due.next.IsZero() {
        return
    }

    due.next = now.Add(due.interval - now.Sub(due.next) % due.interval)
    m.objectTimers[selected] = due

    m.post(event{selected[0], wmTimer, selected[1]})
}

// winStartTimer returns a timer ID and schedules object-window or popup
// timers. Restarting a timer replaces only the matching window and ID.
func (m *Machine) winStartTimer(p params) int {
    const (
        allocateID = 0 // Ask PM for a fresh timer identifier.
        minPeriod  = 1 // Keep the timer interval positive in milliseconds.
    )

    id := p[2]

    if id == allocateID {
        id = m.next()
    }

    if m.parents[p[1]] == hwndObject && m.systemClasses[p[1]] == registeredClass &&
        m.procs[p[1]] != nullPointer && !m.destroying[p[1]] {
        key := pair{p[1], id}

        //bound pending timer state by the capacity of a PM message queue
        if _, running := m.objectTimers[key]; !running && len(m.objectTimers) >= maxQueuedMessages {
            return nullHandle
        }

        if m.objectTimers == nil {
            m.objectTimers = make(map[pair]objectTimer)
        }

        period := time.Duration(max(minPeriod, p[3])) * time.Millisecond
        m.objectTimers[key] = objectTimer{next: time.Now().Add(period), interval: period}
    } else if m.parents[p[1]] == hwndDesktop && p[1] != m.frameHWND ||
        p[1] != nullHandle && p[1] == m.hotWindow && m.procs[p[1]] != nullPointer {
        m.timerSerial++

        m.popupTimers[p[1]] = popupTimer{id, max(minPeriod, p[3]), m.timerSerial}
    }

    return id
}

// winStopTimer drops a matching timer without disturbing another window.
func (m *Machine) winStopTimer(p params) int {
    delete(m.objectTimers, pair{p[1], p[2]})

    if m.popupTimers[p[1]].id == p[2] {
        delete(m.popupTimers, p[1])
    }

    return pmTrue
}

// winGetCurrentTime uses the same millisecond counter as QSV_MS_COUNT.
func (m *Machine) winGetCurrentTime(_ params) int {
    return m.uptimeMS(time.Now())
}
