package pm

// noMessage indicates that the pending queue has no eligible entry.
const noMessage = -1

// messageFilter represents the PMWIN.H HWND and ULONG bounds. WinWaitMsg
// considers only posts since the last queue inspection (PM2.INF, topic 3548).
type messageFilter struct {
    hmq         int // Zero when the presentation has only its implicit queue.
    window      int
    first, last uint32
    unseen      bool
}

// includes tests the inclusive ULONG message range from WinGetMsg
// (PM2.INF, topic 1078). Reversed bounds exclude that interval.
func (f messageFilter) includes(id uint32) bool {
    switch {
        case f.first == 0 && f.last == 0:
            return true

        case f.first > f.last:
            return id < f.last || id > f.first

        default:
            return id >= f.first && id <= f.last
    }
}

// matchesMessage tests the ID and the receiving window's parent chain.
// A frame's implicit client also belongs to its window tree.
func (p *Presentation) matchesMessage(filter messageFilter, window, id int) bool {
    if !filter.includes(uint32(id)) {
        return false
    }

    if filter.window == nullHandle {
        return true
    }

    for depth := 0; depth < maxWindowDepth && window != nullHandle; depth++ {
        if window == filter.window {
            return true
        }

        window = p.windowParent(window)
    }

    return false
}

// messageIndex finds the first eligible message without rotating the queue.
// Resolve an unclaimed physical release against current mouse capture before
// applying either filter. A later WinPeekMsg can see a different capture.
func (p *Presentation) messageIndex(filter messageFilter) int {
    if len(p.queue) != 0 && filter == (messageFilter{}) {
        return 0
    }

    for i := range p.queue {
        if filter.hmq != nullHandle && p.messageQueue(i) != filter.hmq {
            continue
        }

        if filter.unseen && p.queue[i].serial <= p.seenByQueue(filter.hmq) {
            continue
        }

        msg := p.eventAt(i)

        if p.matchesMessage(filter, msg[0], msg[1]) {
            return i
        }
    }

    return noMessage
}

// validFilter distinguishes an invalid window from a valid window with no
// pending messages. A blocked caller must also wake if its HWND goes away.
func (p *Presentation) validFilter(filter messageFilter) bool {
    return filter.window == nullHandle || p.messageFrame(filter.window).liveWindow(filter.window)
}

// queueReady reports whether retrying a blocked import can return a message
// or a window error. Unrelated queued input must not spin a sleeping worker.
func (p *Presentation) queueReady() bool {
    return p.readyFor(p.queueWait)
}

// readyFor tests one suspended PM call without changing any peer's filter.
func (p *Presentation) readyFor(filter messageFilter) bool {
    return !p.validFilter(filter) || p.messageIndex(filter) != noMessage ||
        p.timerReady(filter)
}

// selectMessage returns a queue index or timerMessage and TRUE for a
// matching event. FALSE indicates failure or a polling miss. A result of
// wait tells the interpreter to retry a blocking call.
// A posted message outside the requested range remains pending throughout.
func (m *Machine) selectMessage(filter messageFilter, blocking bool) (int, int) {
    if len(m.workerQueues) != 0 {
        filter.hmq = m.currentQueue()
    }

    if m.depth == rootDepth {
        m.retainDialog()
    }

    //resume only after WM_DESTROY and all nested guest callbacks return
    if (blocking || m.depth == rootDepth) && m.previous != nil && m.destroying[m.frameHWND] {
        m.previous.serial = m.serial
        m.previous.timerSerial = m.timerSerial
        m.Presentation = m.previous

        m.post(event{m.clientHWND, paint})
    }

    if blocking {
        if queue := m.workerQueues[m.workerID]; queue != nil {
            queue.filter = messageFilter{}
        } else {
            m.queueWait = messageFilter{}
        }
    }

    if len(m.queue) == 0 && m.atMainRoot() && m.validFilter(filter) {
        if m.pendingFocus != nullHandle {
            m.activatePendingFocus()
        }

        if blocking && len(m.queue) == 0 && m.modal == nil {
            if m.manualFrame && m.yieldUI != nil {
                m.discoverFrame()
            } else if m.clientHWND == client {
                m.detectDesktopClient()
            }
        }
    }

    for {
        if !m.validFilter(filter) {
            return noMessage, m.pmFailure(pmerrInvalidHWND)
        }

        index := m.messageIndex(filter)

        //PM synthesizes WM_TIMER only after higher-priority matching input
        if index == noMessage && m.selectTimer(filter) {
            index = timerMessage
        }

        if index != noMessage || !blocking {
            if !filter.unseen {
                m.markQueueSeen(filter.hmq)
            }

            if index == noMessage {
                return noMessage, pmFalse
            }

            return index, pmTrue
        }

        if m.atThreadRoot() || m.yieldUI == nil {
            if queue := m.workerQueues[m.workerID]; queue != nil {
                queue.filter = filter
            } else {
                m.queueWait = filter
            }

            if m.AsyncWorkers && (m.parallel != nil || m.interactiveTurn()) {
                m.yieldWorkers()
            }

            return noMessage, wait
        }

        m.awaitNestedMessage(filter)
    }
}

// awaitNestedMessage preserves a nested callback's stack until the guest
// finds a match. Stopping the host iterator unwinds the interrupted call.
func (m *Machine) awaitNestedMessage(filter messageFilter) {
    if len(m.workers) != 0 && m.workerID == mainThreadID {
        m.runWaitingWorker()

        return
    }

    owner := m.Presentation
    previous := owner.queueWait
    owner.queueWait = filter

    defer func() {
        owner.queueWait = previous
    }()

    if !m.yieldUI(nil) {
        panic(exited{})
    }
}

// winWaitMsg waits for a new matching post without copying or removing a
// QMSG or changing the sample returned by WinQueryMsgTime and WinQueryMsgPos.
func (m *Machine) winWaitMsg(p params) int {
    filter := messageFilter{
        first:  uint32(p[1]),
        last:   uint32(p[2]),
        unseen: true,
    }
    _, result := m.selectMessage(filter, true)

    return result
}
