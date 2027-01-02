package pm

import (
    "slices"
    "time"
)

// pmAnchor and pmQueue are the virtual HAB and initial HMQ for a PM session.
// hwndObject and hwndDesktop are the OS/2 object and desktop windows.
const (
    pmAnchor          = 16
    pmQueue           = 17
    hwndObject        = 2   // HWND_OBJECT
    maxQueuedMessages = 256 // Bound pending events before returning to guest code.
)

// queuedMessage captures the desktop location and monotonic time when PM
// queues an event. Moving the pointer later must not change a pending QMSG.
type queuedMessage struct {
    event
    posted time.Time
    at     pair
    serial uint64 // Queue-local insertion order for WinWaitMsg.
    target int    // Explicit secondary HMQ for a message posted without an HWND.
}

// messageSample holds the fields shared by QMSG, WinQueryMsgPos and
// WinQueryMsgTime. The guest time is a wrapping ULONG in milliseconds.
type messageSample struct {
    time int
    at   pair
}

// stampMessage records the posting context only for events that survived
// paint and quit coalescing.
func stampMessage(e event, at pair, serial uint64) queuedMessage {
    return queuedMessage{event: e, posted: time.Now(), at: at, serial: serial}
}

// retrieveMessage reads the front of an unfiltered dialog or Help queue.
func (m *Machine) retrieveMessage(remove bool) event {
    return m.readMessageAt(0, remove)
}

// readMessageAt samples an expired timer or an ordinary queue entry,
// including on a nonremoving peek.
// Removing a later match keeps earlier messages in their original order.
func (m *Machine) readMessageAt(index int, remove bool) event {
    if index == timerMessage {
        return m.readTimer(remove)
    }

    item := m.queue[index]
    msg := m.eventAt(index)
    m.callerInput().lastMessage = messageSample{time: m.uptimeMS(item.posted), at: item.at}

    if remove {
        if index == 0 {
            m.queue = m.queue[1:]
        } else {
            m.queue = slices.Delete(m.queue, index, index + 1)
        }
    }

    return msg
}

// winQueryMsgTime returns the time of the last successful PM queue read.
func (m *Machine) winQueryMsgTime(_ params) int {
    return m.callerInput().lastMessage.time
}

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

// winCreateMsgQueue assigns each secondary PM thread an independent HMQ.
func (m *Machine) winCreateMsgQueue(_ params) int {
    if m.workerID != mainThreadID && m.workerQueues[m.workerID] == nil {
        if m.workerQueues == nil {
            m.workerQueues = make(map[int]*threadQueue)
        }

        m.workerQueues[m.workerID] = &threadQueue{handle: m.next()}
    }

    return m.currentQueue()
}

// winDestroyMsgQueue retires the caller's HMQ without affecting other threads.
func (m *Machine) winDestroyMsgQueue(p params) int {
    if p[0] != m.currentQueue() && p[0] != hmqCurrent {
        return m.pmFailure(pmerrInvalidHMQ)
    }

    m.retireQueue(m.workerID)

    return pmTrue
}

// winQueryQueueInfo writes the owning process and PM thread in MQINFO without
// removing messages. Each member of a live desktop has a distinct PID.
// An invalid handle, a null destination, or a short buffer leaves guest memory intact.
func (m *Machine) winQueryQueueInfo(p params) int {
    const infoBytes = 5 * dwordBytes // MQINFO.cb, pid, tid, cmsgs, and pReserved.

    hmq, tid := m.resolveQueue(p[0])

    if hmq == nullHandle || p[1] == nullPointer || p[2] < infoBytes {
        return pmFalse
    }

    pid := pmProcessID

    if m.desktop != nil {
        pid = m.desktopPID
    }

    m.words(p[1], infoBytes, pid, tid, m.queueCount(hmq), nullPointer)

    return pmTrue
}

// winGetMsg removes the first matching message or yields for input.
func (m *Machine) winGetMsg(p params) int {
    return m.nextMessage(p, true)
}

// winPeekMsg checks for a message using the supplied removal flags without blocking.
func (m *Machine) winPeekMsg(p params) int {
    return m.nextMessage(p, false)
}

// qmsgBytes includes the dispatch fields, ULONG time, POINTL ptl and
// reserved ULONG in the 32-bit PMWIN.H layout.
const qmsgBytes = 8 * dwordBytes

// messageFields reads the dispatchable prefix of a guest QMSG in one
// transfer. Translation leaves the following time and pointer fields alone.
func (m *Machine) messageFields(address int) event {
    const (
        messageOffset = dwordBytes                 // QMSG.msg after hwnd.
        firstParam    = messageOffset + dwordBytes // QMSG.mp1
        secondParam   = firstParam + dwordBytes    // QMSG.mp2
        dispatchBytes = secondParam + dwordBytes   // Time and pointer position are not sent.
    )

    msg := m.read(address, dispatchBytes)

    return event{
        int(le.Uint32(msg)),
        int(le.Uint32(msg[messageOffset:])),
        int(le.Uint32(msg[firstParam:])),
        int(le.Uint32(msg[secondParam:])),
    }
}

// winDispatchMsg dispatches the caller's current QMSG to its owning window.
func (m *Machine) winDispatchMsg(p params) int {
    msg := m.messageFields(p[1])

    return m.send(msg[0], msg[1], msg[2], msg[3])
}

// winSendMsg dispatches synchronously on the owning frame and returns its result.
func (m *Machine) winSendMsg(p params) int {
    if m.desktop != nil && p[0] > wordMask {
        if p[1] == wmQueryIcon {
            return m.desktopFrameIcon(p[0])
        }

        //message parameters can contain pointers valid only in the sender
        return m.pmFailure(pmerrInvalidHWND)
    }

    return m.sendWindowMessage(p)
}

// winPostMsg appends a message for later delivery on the owning queue.
func (m *Machine) winPostMsg(p params) int {
    if p[0] == nullHandle {
        return m.winPostQueueMsg(params{hmqCurrent, p[1], p[2], p[3]})
    }

    m.post(event{p[0], p[1], p[2], p[3]})

    return pmTrue
}

// winShutdownSystem requests shutdown of the originating guest queue only.
func (m *Machine) winShutdownSystem(p params) int {
    if p[0] != pmAnchor || p[1] != m.currentQueue() && p[1] != hmqCurrent {
        return pmFalse
    }

    //only the originating virtual PM session can receive this request
    return m.winPostQueueMsg(params{p[1], quit})
}

// winCancelShutdown acknowledges a cancellation without affecting the host session.
func (m *Machine) winCancelShutdown(_ params) int {
    return pmTrue
}

// winGetCurrentTime uses the same millisecond counter as QSV_MS_COUNT.
func (m *Machine) winGetCurrentTime(_ params) int {
    return m.uptimeMS(time.Now())
}
