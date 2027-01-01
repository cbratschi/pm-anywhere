package pm

// hmqCurrent and qwlHMQ are HMQ_CURRENT and QWL_HMQ from PMWIN.H.
// The former names the caller's queue. The latter is a signed window index.
const (
    hmqCurrent = 1
    qwlHMQ     = 0xfffffffc
)

// queueInput stores the state changed by reading messages or setting the
// keyboard code page. It lives with the receiving queue across frame changes.
type queueInput struct {
    queuePage   int           // WinSetCp encoding, defaulting to CP850.
    lastMessage messageSample // Most recent QMSG time and pointer position.
}

// threadQueue separates explicit secondary queues from the main message
// loop. A worker without its own HMQ retains the implicit frame queue.
type threadQueue struct {
    queueInput
    handle int
    filter messageFilter // Saved at a blocking WinGetMsg or WinWaitMsg.
}

// callerInput returns the input state of the executing thread's queue.
func (m *Machine) callerInput() *queueInput {
    if queue := m.workerQueues[m.workerID]; queue != nil {
        return &queue.queueInput
    }

    return &m.queueInput
}

// queueForInput resolves a WinQueryCp or WinSetCp parameter. PM accepts
// a null handle for these calls in addition to HMQ_CURRENT.
func (m *Machine) queueForInput(handle int) *queueInput {
    if handle == nullHandle || handle == hmqCurrent {
        return m.callerInput()
    }

    if handle == pmQueue {
        return &m.queueInput
    }

    if _, tid := m.resolveQueue(handle); tid != nullHandle {
        return &m.workerQueues[tid].queueInput
    }

    return nil
}

// currentQueue returns the caller's HMQ. The initial thread and implicit
// single-queue callers retain the session's default queue.
func (m *Machine) currentQueue() int {
    if queue := m.workerQueues[m.workerID]; queue != nil {
        return queue.handle
    }

    return pmQueue
}

// resolveQueue resolves HMQ_CURRENT and returns a live queue and its
// owning guest TID. A stale handle cannot address a later worker.
func (m *Machine) resolveQueue(hmq int) (int, int) {
    if hmq == hmqCurrent {
        hmq = m.currentQueue()
    }

    if hmq == pmQueue {
        return hmq, pmThreadID
    }

    for thread, queue := range m.workerQueues {
        if queue.handle == hmq {
            return hmq, thread
        }
    }

    return nullHandle, nullHandle
}

// retireQueue drops a departing worker's pending input before releasing
// its handle. In particular, a queued WM_QUIT must not end the main loop.
func (m *Machine) retireQueue(thread int) {
    queue := m.workerQueues[thread]

    if queue == nil {
        return
    }

    delete(m.workerQueues, thread)

    for view := range m.messageFrames {
        view.discardQueue(queue.handle)
    }
}

// discardQueue removes only messages, timers and window bindings owned
// by the retired HMQ, preserving the posting order of all surviving input.
func (p *Presentation) discardQueue(hmq int) {
    pending := p.queue[:0]

    for index, item := range p.queue {
        if p.messageQueue(index) != hmq {
            pending = append(pending, item)
        }
    }

    clear(p.queue[len(pending):])

    p.queue = pending

    for key, timer := range p.windowTimers {
        if p.timerQueue(key, timer) == hmq {
            delete(p.windowTimers, key)
        }
    }

    for hwnd, target := range p.windowQueues {
        if target == hmq {
            delete(p.windowQueues, hwnd)
        }
    }

    delete(p.workerSeen, hmq)
}

// bindWindowQueue records the creating PM thread before WM_CREATE can
// post anything. A child on a different thread has its own queue.
func (m *Machine) bindWindowQueue(hwnd int) {
    if len(m.workerQueues) == 0 {
        return
    }

    if m.windowQueues == nil {
        m.windowQueues = make(map[int]int)
    }

    m.windowQueues[hwnd] = m.currentQueue()
}

// windowQueue finds the PM thread for a window. Implicit frame controls
// and dialog children inherit their parent's queue.
func (p *Presentation) windowQueue(hwnd int) int {
    if len(p.windowQueues) != 0 {
        for depth := 0; depth < maxWindowDepth && hwnd != nullHandle; depth++ {
            if q := p.windowQueues[hwnd]; q != nullHandle {
                return q
            }

            hwnd = p.windowParent(hwnd)
        }
    }

    return pmQueue
}

// messageQueue routes a windowless post by HMQ and a window message by
// its current destination, including redirected mouse capture.
func (p *Presentation) messageQueue(index int) int {
    if hmq := p.queue[index].target; hmq != nullHandle {
        return hmq
    }

    return p.windowQueue(p.eventAt(index)[0])
}

// queueCount counts pending messages for one thread on the current frame.
func (p *Presentation) queueCount(hmq int) int {
    count := 0

    for index := range p.queue {
        if p.messageQueue(index) == hmq {
            count++
        }
    }

    return count
}

// seenByQueue keeps WinWaitMsg's inspection point separate for each
// thread even though the frame retains a single posting order.
func (p *Presentation) seenByQueue(hmq int) uint64 {
    if hmq == nullHandle || hmq == pmQueue {
        return p.queueSeen
    }

    return p.workerSeen[hmq]
}

// markQueueSeen records only the calling thread's last inspection.
func (p *Presentation) markQueueSeen(hmq int) {
    if hmq == nullHandle || hmq == pmQueue {
        p.queueSeen = p.queueSerial

        return
    }

    if p.workerSeen == nil {
        p.workerSeen = make(map[int]uint64)
    }

    p.workerSeen[hmq] = p.queueSerial
}
