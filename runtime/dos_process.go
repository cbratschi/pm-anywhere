package pm

import (
    "math"
    "time"
)

// mainThreadID is the runtime's internal ID for the initial thread.
// OS/2-visible TIDs are stored separately in guest information blocks.
const mainThreadID = 0

// currentTIB returns the active worker's information block or the main TIB.
func (m *Machine) currentTIB() int {
    if m.workerID != mainThreadID {
        return m.workerTIB
    }

    return tib
}

// dosGetInfoBlocks writes the addresses of the requested information blocks.
// Callers may omit either output, including the TIB during DLL startup.
func (m *Machine) dosGetInfoBlocks(p params) int {
    for _, output := range p[:2] {
        if output != nullPointer && !m.guestBuffer(output, dwordBytes, writeAccess) {
            return rcInvalidAddress
        }
    }

    if p[0] != nullPointer {
        m.words(p[0], m.currentTIB())
    }

    if p[1] != nullPointer {
        m.words(p[1], pib)
    }

    return rcOK
}

// dosSetPriority updates the guest TIB2 priority without changing the host scheduler.
func (m *Machine) dosSetPriority(p params) int {
    const (
        threadScope    = 2                       // PRTYS_THREAD
        callingThread  = 0                       // The virtual scheduler supports only the caller.
        relative       = 0                       // PRTYC_NOCHANGE
        maxClass       = 4                       // PRTYC_FOREGROUNDSERVER
        maxDelta       = 31                      // Maximum absolute OS/2 priority adjustment.
        priorityOffset = tib2Offset + dwordBytes // tib2_ulpri follows the thread ID.
    )

    if p[0] != threadScope || p[3] != callingThread || p[1] > maxClass {
        return rcInvalidParameter
    }

    addr := m.currentTIB() + priorityOffset
    class, delta := p[1], int(int32(p[2]))

    if delta < -maxDelta || delta > maxDelta {
        return rcInvalidParameter
    }

    if class == relative {
        old := m.word(addr)
        class = old >> byteBits
        delta += int(int8(old))
    }

    m.words(addr, class << byteBits | (min(maxDelta, max(-maxDelta, delta)) & byteMask))
    m.refreshLocalInfo()

    return rcOK
}

// dosAcknowledgeSignalException clears the pending bit for an accepted guest signal.
func (m *Machine) dosAcknowledgeSignalException(p params) int {
    signal := p[0]

    if signal != signalInterrupt && signal != signalTerminate && signal != signalBreak {
        return rcInvalidSignal
    }

    m.process.pendingSignals &^= 1 << signal

    return rcOK
}

// dosSetExceptionHandler pushes a handler record onto the active TIB chain.
func (m *Machine) dosSetExceptionHandler(p params) int {
    head := m.currentTIB()

    m.words(p[0], m.word(head))
    m.words(head, p[0])

    return rcOK
}

// dosUnsetExceptionHandler removes the top exception record, rejecting an
// out-of-order removal.
func (m *Machine) dosUnsetExceptionHandler(p params) int {
    head := m.currentTIB()

    if m.word(head) != p[0] {
        return rcInvalidParameter
    }

    m.words(head, m.word(p[0]))

    return rcOK
}

// dosRaiseException delivers a guest software exception to registered handlers.
func (m *Machine) dosRaiseException(p params) int {
    return m.handleException(p, false)
}

// dosUnwindException unwinds registered guest handlers through the target record.
func (m *Machine) dosUnwindException(p params) int {
    return m.handleException(p, true)
}

// dosEnterMustComplete enters a critical section and writes the new per-thread
// nesting depth.
func (m *Machine) dosEnterMustComplete(p params) int {
    return m.mustComplete(true, p[0])
}

// dosExitMustComplete leaves a critical section and reports underflow or the new
// nesting depth.
func (m *Machine) dosExitMustComplete(p params) int {
    return m.mustComplete(false, p[0])
}

// dosExit terminates a worker or requests normal termination on thread one.
func (m *Machine) dosExit(p params) int {
    const exitThread = 0 // EXIT_THREAD

    if p[0] == exitThread && m.workerID != mainThreadID {
        panic(workerExit{})
    }

    if m.process.exiting {
        panic(exited{})
    }

    //a worker requesting process exit must not abandon its owned mutexes
    m.process.exiting = true

    panic(processExit{code: p[1]})
}

// dosSleep yields a worker or gives runnable peers a turn while the main
// thread sleeps. A synchronous PM callback can depend on an object window
// created during that turn. Interactive hosts resume at the next deadline.
func (m *Machine) dosSleep(p params) int {
    const (
        yieldOnly  = 0 // DosSleep(0) yields to runnable peers.
        shortDelay = 1 // One millisecond, eligible for a bounded cooperative yield.
    )

    if m.workerID != mainThreadID && m.atThreadRoot() {
        if p[0] != yieldOnly && m.parent == nil && !m.Profile.TimedJobs {
            //loaders can yield repeatedly while waiting for their peers
            //give the other threads a turn before reporting an idle window
            if p[0] == shortDelay && m.shortYields > 0 {
                m.shortYields--

                return wait
            }

            m.waitUntil = time.Now().Add(time.Duration(uint32(p[0])) * time.Millisecond)

            return wait
        }

        if len(m.workers) > 0 {
            return wait
        }
    }

    if m.workerID == mainThreadID {
        delay := time.Duration(uint32(p[0])) * time.Millisecond

        if t := m.term; t != nil && m.atMainRoot() {
            //a polling VIO host can paint and collect input during the wait
            //the interpreter retries a blocked import at the same instruction
            switch {
                case !t.sleepUntil.IsZero():
                    delay = max(0, time.Until(t.sleepUntil))
                    t.sleepUntil = time.Time{}

                case t.polls <= 0 || p[0] != yieldOnly && !t.queued && t.key == noQueuedKey:
                    if p[0] != yieldOnly {
                        t.sleepUntil = time.Now().Add(delay)
                    }

                    return wait
            }

            t.polls--
        }

        m.sleepMainThread(delay)
    }

    return rcOK
}

// sleepMainThread schedules peers until the caller's own deadline. An
// interactive host can suspend the entire callback between turns. Synchronous
// startup and tests retain their original execution deadline.
func (m *Machine) sleepMainThread(delay time.Duration) {
    now := time.Now()
    until := now.Add(delay)
    interactive := m.interactiveTurn()

    if !interactive && !m.deadline.IsZero() && m.deadline.Before(until) {
        until = m.deadline
    }

    for {
        if len(m.blocked) != 0 {
            m.resumeSleepers(now)
        }

        //bound each pass even if a worker immediately yields or creates another thread
        for range len(m.workers) {
            if len(m.workers) == 0 {
                break
            }

            m.runWaitingWorker()
        }

        now = time.Now()

        if !now.Before(until) || m.process.exiting {
            return
        }

        if len(m.workers) == 0 {
            //wake at the first peer deadline, even if the caller sleeps longer
            next := until

            for _, peer := range m.blocked {
                if !peer.suspended && !peer.wake.IsZero() && peer.wake.Before(next) {
                    next = peer.wake
                }
            }

            m.waitUntilReady(next)
        } else if interactive {
            m.yieldJob()
        }

        now = time.Now()
    }
}

// dosSuspendThread pauses the selected guest thread.
func (m *Machine) dosSuspendThread(p params) int {
    return m.suspendWorker(p[0])
}

// dosVerifyPidTid checks a guest process and thread identifier pair.
func (m *Machine) dosVerifyPidTid(p params) int {
    return m.verifyThread(p[0], p[1])
}

// dosSetSignalExceptionFocus counts outstanding requests within this VIO
// screen group. The host terminal's own signal disposition is unchanged.
func (m *Machine) dosSetSignalExceptionFocus(p params) int {
    const (
        unsetFocus = 0 // SIG_UNSETFOCUS
        setFocus   = 1 // SIG_SETFOCUS
    )

    if m.Image.kind == windowAPI && m.term == nil {
        return rcInvalidFunction
    }

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    switch p[0] {
        case setFocus:
            if m.process.signalFocus == dwordMask {
                return rcNestingTooDeep
            }

            m.process.signalFocus++

        case unsetFocus:
            if m.process.signalFocus == 0 {
                return rcAlreadyReset
            }

            m.process.signalFocus--

        default:
            return rcInvalidFunction
    }

    m.words(p[1], m.process.signalFocus)

    return rcOK
}

// dosKillProcess terminates a child or the current process within the guest tree.
func (m *Machine) dosKillProcess(p params) int {
    return m.killProcess(p[0], p[1])
}

// dosWaitThread waits for or polls a guest thread without blocking its runnable peers.
func (m *Machine) dosWaitThread(p params) int {
    return m.waitThread(p[0], p[1])
}

// dosKillThread terminates the selected guest worker.
func (m *Machine) dosKillThread(p params) int {
    return m.killWorker(p[0])
}

// dosResumeThread returns a suspended worker to the runnable queue.
func (m *Machine) dosResumeThread(p params) int {
    return m.resumeWorker(p[0])
}

// dosCreateThread schedules a new guest worker with its own stack.
func (m *Machine) dosCreateThread(p params) int {
    if m.process.exiting {
        return rcAccessDenied
    }

    return m.enqueueWorker(p)
}

// dosSelectSession accepts only the detached guest debugger session.
func (m *Machine) dosSelectSession(p params) int {
    if m.term == nil || !m.term.debugSession || p[0] != terminalPID {
        return rcAccessDenied
    }

    return rcOK
}

// dosDebug services the virtual debugger lifecycle request.
func (m *Machine) dosDebug(p params) int {
    return m.debugDetached(p[0])
}

// dosStartSession starts a child from explicitly available virtual session data.
func (m *Machine) dosStartSession(p params) int {
    if m.process.exiting {
        return rcAccessDenied
    }

    return m.startSession(p)
}

// dosExecPgm invokes an available guest tool inside its own process.
func (m *Machine) dosExecPgm(p params) int {
    if m.process.exiting {
        return rcAccessDenied
    }

    return m.execGuest(p)
}

// dosWaitChild collects completion status from an eligible child.
func (m *Machine) dosWaitChild(p params) int {
    return m.waitChild(p)
}

// criticalSection stores the process-wide owner and the WORD nesting
// count specified by DosEnterCritSec. Zero depth means there is no owner.
type criticalSection struct {
    owner int
    depth uint16
}

// dosEnterCritSec keeps an exclusive region on the process CPU until the
// last matching exit. A serial worker must also retain its turn.
func (m *Machine) dosEnterCritSec(_ params) int {
    section := &m.process.critical

    if section.depth != 0 && section.owner != m.workerID {
        //thread one may be handling a signal while another thread owns the section
        return rcInvalidTID
    }

    if section.depth == math.MaxUint16 {
        return rcCriticalOverflow
    }

    section.owner = m.workerID

    section.depth++

    return rcOK
}

// dosExitCritSec restores worker rotation and parallel eligibility after
// the outermost exit. An idle rendering worker can yield at this boundary.
func (m *Machine) dosExitCritSec(_ params) int {
    section := &m.process.critical

    if section.depth == 0 {
        return rcCriticalUnderflow
    }

    if section.owner != m.workerID {
        return rcInvalidTID
    }

    section.depth--

    if section.depth == 0 && m.workerID != mainThreadID {
        m.glPollWorker()
    }

    return rcOK
}
