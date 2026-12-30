package pm

import (
    "slices"
    "time"
)

// exlstAdd and the other DosExitList operations occupy the low byte of
// ulFunctionOrder. The next byte holds the invocation priority. Callbacks
// receive a reason code independent of the application's exit status.
const (
    exlstAdd             = 1                      // EXLST_ADD
    exlstRemove          = 2                      // EXLST_REMOVE
    exlstExit            = 3                      // EXLST_EXIT
    tcExit               = 0                      // TC_EXIT, normal process termination.
    tcKillProcess        = 3                      // TC_KILLPROCESS in BSEDOS.H, also TC_SIGNAL in BSEERR.H.
    maxExitRoutines      = 256                    // Bound process storage independently of the guest heap.
    exitCallLimit        = 4096                   // Enough for buffered streams and module cleanup, shared by all callbacks.
    exitInstructionLimit = 1 << 20                // Bound CPU work between API calls even in a long-running tool.
    exitTimeLimit        = 250 * time.Millisecond // Keep the host responsive when a guest refuses to exit.
    noExitExtension      = time.Duration(0)       // Cleanup output never renews the process deadline.
)

// exitRoutine names a flat PFNEXITLIST procedure and its invocation order.
type exitRoutine struct {
    address int
    order   int // Lower priorities run first, newest registration first for ties.
}

// processExit unwinds nested dispatch and worker CPU state on normal exit.
type processExit struct {
    code int
}

// nextExitRoutine returns control to the process termination dispatcher.
type nextExitRoutine struct{}

// dosExitList registers or removes a guest termination function, or leaves
// the running one. Reject invalid function words and non-code pointers.
func (m *Machine) dosExitList(p params) int {
    const instructionByte = 1 // Check the first executable byte, not a host pointer.

    action, order := p[0] & byteMask, p[0] >> byteBits
    address := p[1]

    if p[0] &^ wordMask != 0 || action != exlstAdd && order != 0 {
        return rcInvalidData
    }

    switch action {
        case exlstAdd:
            if !m.guestBuffer(address, instructionByte, executeAccess) {
                return rcInvalidData
            }

            if len(m.process.exits) >= maxExitRoutines {
                return rcNotEnoughMemory
            }

            i := 0

            for i < len(m.process.exits) && m.process.exits[i].order < order {
                i++
            }

            item := exitRoutine{address: address, order: order}
            m.process.exits = slices.Insert(m.process.exits, i, item)

            return rcOK

        case exlstRemove:
            for i, item := range m.process.exits {
                if item.address == address {
                    m.process.exits = slices.Delete(m.process.exits, i, i + 1)

                    return rcOK
                }
            }

            return rcInvalidData

        case exlstExit:
            if m.process.exiting {
                panic(nextExitRoutine{})
            }
    }

    return rcInvalidFunction
}

// finishProcessExit catches only an explicit process exit after restoring
// the main thread. Forced stops and faults never execute guest cleanup code.
func (m *Machine) finishProcessExit() {
    reason := recover()

    if reason == nil {
        return
    }

    exit, ok := reason.(processExit)

    if !ok {
        panic(reason)
    }

    m.endProcess(exit.code)
}

// endProcess gives all callbacks a single bounded part of the remaining
// request. Thread one inherits owned mutexes and runs alone during cleanup.
// A routine may remove a later entry. It cannot open a host picker, wait
// for a modal reply or renew its budget by writing output.
func (m *Machine) endProcess(code int) {
    m.ExitCode = code
    m.process.exiting = true

    defer m.network.close()

    if len(m.process.exits) == 0 {
        m.stopped = true

        return
    }

    //keep the saved CPU contexts for Close without scheduling another worker
    workers, blocked := m.workers, m.blocked
    m.workers, m.blocked = nil, nil

    defer func() {
        m.workers, m.blocked = workers, blocked
    }()

    for _, sem := range m.mutex {
        if sem.owned() {
            sem.tid = pmThreadID
        }
    }

    m.yieldUI, m.Choose, m.ChooseSave = nil, nil, nil
    m.outputWait = noExitExtension
    m.manualFrame = false
    m.instructions = min(m.instructions, exitInstructionLimit)
    m.budget = min(m.budget, exitCallLimit)

    if limit := time.Now().Add(exitTimeLimit); m.deadline.IsZero() || limit.Before(m.deadline) {
        m.deadline = limit
    }

    m.jobEnd = m.deadline

    for len(m.process.exits) != 0 {
        routine := m.process.exits[0]
        m.process.exits = m.process.exits[1:]

        m.invokeExitRoutine(routine.address)
    }

    m.stopped = true
}

// invokeExitRoutine transfers EXLST_EXIT to the next routine without
// returning to guest code after that call. Preserve all other faults.
func (m *Machine) invokeExitRoutine(address int) {
    defer func() {
        if x := recover(); x != nil {
            if _, ok := x.(nextExitRoutine); !ok {
                panic(x)
            }
        }
    }()

    m.invoke(address, m.process.exitReason)
}
