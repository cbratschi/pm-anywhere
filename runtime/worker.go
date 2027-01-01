package pm

import (
    "fmt"
    "math"
    "time"
)

// eventTimer posts an event once or at a fixed interval during guest execution.
type eventTimer struct {
    event    int
    next     time.Time
    interval time.Duration // Zero for DosAsyncTimer.
}

// expireSemaphoreWaits completes timed semaphore and named pipe waits before
// a later signal can acquire the same waiter. Suspended workers stay suspended.
func (m *Machine) expireSemaphoreWaits(now time.Time) {
    pending := m.blocked[:0]

    for _, w := range m.blocked {
        if w.pipe != nil && !w.pipe.deadline.IsZero() && !now.Before(w.pipe.deadline) {
            w.pipe = nil
            w.waitCode = rcSemTimeout

            if !w.suspended {
                m.workers = append(m.workers, w)

                continue
            }
        }

        if w.event != 0 && !w.until.IsZero() && !now.Before(w.until) {
            w.event = nullHandle
            w.until = time.Time{}
            w.waitCode = rcTimeout

            if !w.suspended {
                m.workers = append(m.workers, w)

                continue
            }
        }

        pending = append(pending, w)
    }

    m.blocked = pending
}

// pollTimers posts due events and resumes their waiters without a host thread.
func (m *Machine) pollTimers(now time.Time) {
    m.expireSemaphoreWaits(now)

    for id, timer := range m.eventTimers {
        if now.Before(timer.next) {
            continue
        }

        if _, ok := m.events[timer.event]; !ok {
            delete(m.eventTimers, id)

            continue
        }

        m.events[timer.event]++

        m.signalWorkers(timer.event)

        if timer.interval == 0 {
            delete(m.eventTimers, id)

            continue
        }

        timer.next = now.Add(timer.interval - now.Sub(timer.next) % timer.interval)
        m.eventTimers[id] = timer
    }
}

// worker owns a private stack and TIB while sharing the process address space.
// A blocked thread keeps its CPU context until the semaphore is posted.
type worker struct {
    id, entry, arg, stack int
    base                  int // Zero before the first dispatch.
    ctx                   uintptr
    turn                  computeTurn   // Remaining x86 allowance after an interrupted compute burst.
    frameClock            glFrameClock  // GL rendering and idle time since the last frame wake.
    serialAt              int           // Resume this thread on the process CPU at a known conflicting instruction.
    queue                 *Presentation // PM queue whose next message resumes this thread.
    filter                messageFilter // Window, range and HMQ captured when the worker blocked.
    suspended             bool
    input                 terminalWait // Far keyboard, mouse or monitor read awaiting input.
    readQueue             *dosQueue    // A blocking DOS queue read or peek, independent of the PM queue.
    pipe                  *pipeRequest // Private pipe request to resume after a state change.
    pipeRetry             *pipeRequest // Recheck the original peer before retrying I/O.
    event                 int          // Nonzero while waiting for an event or mutex semaphore.
    until                 time.Time    // Semaphore deadline, cleared on wakeup.
    muxOutput             int          // User key destination while blocked on a muxwait.
    waitCode              int          // Deferred APIRET for a timeout, pipe transition or abandoned mutex.
    wake                  time.Time    // DosSleep deadline. Resumption returns NO_ERROR.
}

// noWake indicates that the host needs no timer for the next guest turn.
const noWake = 0

// WakeDelay returns the delay in milliseconds until the next worker turn,
// PM timer, socket completion, video or raster poll, audio refill or MIDI
// event. Zero means no timer is needed. A modal loop keeps its own PM timers
// and process workers active while its owner's message loop is suspended.
func (m *Machine) WakeDelay() int {
    if m.stopped || m.Busy() {
        return noWake
    }

    next := m.audio.wake

    if m.NetworkWaiting() {
        poll := time.Now().Add(socketPollInterval)

        if next.IsZero() || poll.Before(next) {
            next = poll
        }
    }

    if r := m.mainEvent; r != nil {
        if r.posted {
            return nextTurn
        }

        if !r.until.IsZero() && (next.IsZero() || r.until.Before(next)) {
            next = r.until
        }
    }

    if r := m.mainMux; r != nil {
        if r.result != wait {
            return nextTurn
        }

        if !r.until.IsZero() && (next.IsZero() || r.until.Before(next)) {
            next = r.until
        }
    }

    for _, timer := range m.eventTimers {
        if next.IsZero() || timer.next.Before(next) {
            next = timer.next
        }
    }

    if wake := m.element.wake; !wake.IsZero() && (next.IsZero() || wake.Before(next)) {
        next = wake
    }

    if wake := m.sequence.wake; !wake.IsZero() && (next.IsZero() || wake.Before(next)) {
        next = wake
    }

    if _, timer := m.nextTimer(m.queueWait); !timer.next.IsZero() &&
        (next.IsZero() || timer.next.Before(next)) {
        next = timer.next
    }

    modal := m.Modal()

    for _, w := range m.blocked {
        if w.suspended || modal && m.workerTIB != nullPointer {
            continue
        }

        if !modal && w.acceptsFrame(m.Presentation) {
            if m.readyFor(w.filter) {
                return nextTurn
            }

            if _, timer := m.nextTimer(w.filter); !timer.next.IsZero() &&
                (next.IsZero() || timer.next.Before(next)) {
                next = timer.next
            }
        }

        if w.pipe != nil && !w.pipe.deadline.IsZero() &&
            (next.IsZero() || w.pipe.deadline.Before(next)) {
            next = w.pipe.deadline
        }

        if !w.wake.IsZero() && (next.IsZero() || w.wake.Before(next)) {
            next = w.wake
        }

        //ordinary events use the poll path. Timed mutexes and muxwaits
        //need a host turn even while all of their peers are idle
        if (m.mutex[w.event] != nil || m.muxes[w.event] != nil) &&
            !w.until.IsZero() &&
            (next.IsZero() || w.until.Before(next)) {
            next = w.until
        }
    }

    if modal {
        return wakeMilliseconds(next)
    }

    if !m.process.mainSuspended && m.mainReadQueue != nil && m.mainReadQueue.readable() {
        return nextTurn
    }

    if m.rasterPending || m.pump.workerPending {
        return nextTurn
    }

    if m.display.pending {
        if m.display.clockWake.IsZero() || len(m.workers) != 0 {
            return nextTurn
        }

        if next.IsZero() || m.display.clockWake.Before(next) {
            next = m.display.clockWake
        }
    }

    if len(m.audio.waiting) != 0 && (next.IsZero() || m.audio.waiting[0].due.Before(next)) {
        next = m.audio.waiting[0].due
    }

    if m.mainPipe != nil && !m.mainPipe.deadline.IsZero() &&
        (next.IsZero() || m.mainPipe.deadline.Before(next)) {
        next = m.mainPipe.deadline
    }

    return wakeMilliseconds(next)
}

// nextTurn allows queued host input to run before another guest turn.
const nextTurn = 1 // Millisecond.

// wakeMilliseconds rounds a deadline up to a host timer interval. An unset
// deadline keeps the host idle until the next input event.
func wakeMilliseconds(next time.Time) int {
    if next.IsZero() {
        return noWake
    }

    remaining := (time.Until(next) + time.Millisecond - 1) / time.Millisecond

    //bound the host wakeup before narrowing a full ULONG interval
    return int(min(math.MaxInt32, max(nextTurn, remaining)))
}

// resumeSleepers makes expired DosSleep calls runnable. A synchronous
// guest wait advances the workers' clocks without blocking the UI thread.
// It reports whether a previously sleeping worker is ready for dispatch.
func (m *Machine) resumeSleepers(now time.Time, elapsed time.Duration) bool {
    pending := m.blocked[:0]
    ready := false

    for _, w := range m.blocked {
        if !w.wake.IsZero() {
            w.wake = w.wake.Add(-elapsed)

            if !w.wake.After(now) {
                w.wake = time.Time{}

                if !w.suspended {
                    m.workers = append(m.workers, w)
                    ready = true

                    continue
                }
            }
        }

        pending = append(pending, w)
    }

    m.blocked = pending

    return ready
}

// workerExit unwinds only the current thread for DosExit(EXIT_THREAD).
type workerExit struct{}

// glWorkerFrameInterval targets 60 turns per second including rendering.
const glWorkerFrameInterval = time.Second / 60

// workerBase leaves room for the heap and the virtual terminal. Each slot
// holds a bounded stack, thread state and an unmapped gap.
const (
    workerBase           = diveBase + diveApertureBytes
    maxWorkerStack       = 8 << 20                      // IBM GLUT requests an 8 MiB event worker.
    maxTotalWorkerStacks = maxWorkerThreads * (1 << 20) // Preserve the prior 16 MiB aggregate stack limit.
    workerSlotBytes      = maxWorkerStack + (64 << 10)  // Reserve 64 KiB for state and separation.
    createSuspended      = 1                            // CREATE_SUSPENDED for DosCreateThread.
    createStackCommitted = 2                            // STACK_COMMITTED is implicit in our memory mappings.
)

// enqueueWorker returns to the creator before allowing a new thread to run.
// PMApp assigns ThreadID and releases startup mutexes after DosCreateThread.
func (m *Machine) enqueueWorker(p params) int {
    count := len(m.workers) + len(m.blocked) + m.nestedWorkers

    if m.workerTIB != nullPointer {
        count++
    }

    stack := (max(minWorkerStack, p[4]) + page - 1) & -page
    reserved := 0

    for _, size := range m.workerStacks {
        reserved += size
    }

    if p[3] &^ (createSuspended | createStackCommitted) != 0 ||
        p[4] < 0 || p[4] > maxWorkerStack || stack > maxTotalWorkerStacks - reserved ||
        count >= maxWorkerThreads {
        m.DeniedThreads++

        return rcMaxThreads
    }

    m.nextTID++

    w := worker{
        id:        m.nextTID + pmThreadID,
        entry:     p[1],
        arg:       p[2],
        stack:     stack,
        suspended: p[3] & createSuspended != 0,
    }

    if m.workerStacks == nil {
        m.workerStacks = make(map[int]int)
    }

    m.workerStacks[w.id] = stack

    m.words(p[0], w.id)

    if w.suspended {
        m.blocked = append(m.blocked, w)
    } else {
        m.workers = append(m.workers, w)
    }

    return rcOK
}

// resumeWorker removes an explicit suspension while preserving any pending
// message or semaphore wait. A signaled worker can run on the next turn.
func (m *Machine) resumeWorker(id int) int {
    if id == pmThreadID && m.process.mainSuspended {
        m.process.mainSuspended = false

        return rcOK
    }

    for i, w := range m.blocked {
        if w.id == id && w.suspended {
            if w.queue != nil || w.readQueue != nil || w.event != nullHandle ||
                w.input != noInputWait || w.pipe != nil || !w.wake.IsZero() {
                m.blocked[i].suspended = false

                return 0
            }

            w.suspended = false
            m.workers = append(m.workers, w)
            m.blocked = append(m.blocked[:i], m.blocked[i + 1:]...)

            return 0
        }
    }

    return rcInvalidTID
}

// signalWorkers wakes every thread waiting on event, even if another
// thread resets it before the next dispatch.
func (m *Machine) signalWorkers(event int) {
    if r := m.mainEvent; r != nil && r.handle == event {
        r.posted = true
    }

    m.notifyMainMux(event)

    pending := m.blocked[:0]

    for _, w := range m.blocked {
        if mux := m.muxes[w.event]; mux != nil && mux.contains(event) {
            rc := m.acquireMux(mux, w.id, w.muxOutput)

            if rc == rcTimeout {
                pending = append(pending, w)

                continue
            }

            w.waitCode = rc
        } else if w.event != event {
            pending = append(pending, w)

            continue
        }

        w.event = 0
        w.until = time.Time{}

        if w.suspended {
            pending = append(pending, w)
        } else {
            m.workers = append(m.workers, w)
        }
    }

    m.blocked = pending
}

// killWorker cancels a queued OS/2 task or unwinds the calling worker.
// The main thread and host threads are outside the worker table.
func (m *Machine) killWorker(id int) int {
    if id != 0 && id == m.workerID {
        panic(workerExit{})
    }

    for _, list := range []*[]worker{&m.workers, &m.blocked} {
        for i, w := range *list {
            if w.id == id {
                *list = append((*list)[:i], (*list)[i + 1:]...)

                m.releaseWorker(w)

                return 0
            }
        }
    }

    return rcInvalidTID // ERROR_INVALID_THREADID
}

// hasWorker reports whether a thread is queued, blocked or temporarily
// suspended while the main thread handles a synchronous message from it.
func (m *Machine) hasWorker(id int) bool {
    if m.workerTIB != nullPointer && m.workerID == mainThreadID &&
        m.word(m.workerTIB + tib2Offset) == id {
        return true
    }

    for _, list := range [][]worker{m.workers, m.blocked} {
        for _, w := range list {
            if w.id == id {
                return true
            }
        }
    }

    return false
}

// waitThread joins a specific guest thread. The owner dispatches runnable
// peers while a worker can yield and retry its import. Polls never run guest
// code. A blocked target with no runnable peer cannot complete this turn.
func (m *Machine) waitThread(addr, option int) int {
    if addr == nullPointer || (option != dcwwWait && option != dcwwNoWait) {
        return rcInvalidParameter
    }

    id := m.word(addr)

    if id <= pmThreadID || id > m.nextTID + pmThreadID || id == m.workerID {
        return rcInvalidTID
    }

    for m.hasWorker(id) {
        if option == dcwwNoWait || len(m.workers) == 0 {
            return rcThreadNotTerminated
        }

        if m.workerID == mainThreadID {
            m.runWaitingWorker()

            continue
        }

        if !m.atThreadRoot() {
            return rcThreadNotTerminated
        }

        m.preempted = true

        return wait
    }

    return rcOK
}

// releaseWorker cancels pending reads and frees a thread's socket results,
// saved registers and stack mapping.
func (m *Machine) releaseWorker(w worker) {
    m.retireQueue(w.id)

    if thread := m.network.threads[w.id]; thread != nil && thread.records != nullPointer {
        m.freePages(thread.records)
    }

    m.network.releaseThread(w.id)
    delete(m.workerStacks, w.id)

    if !m.process.exiting {
        m.abandonMutexes(w.id)
    }

    delete(m.storage.saved, w.id)
    delete(m.pmErrors.pending, w.id)
    delete(m.opengl.current, w.id)
    delete(m.opengl.workerPresented, w.id)
    delete(m.opengl.workerUnbound, w.id)
    delete(m.process.mustComplete, w.id)

    if m.process.critical.owner == w.id {
        m.process.critical = criticalSection{}
    }

    if m.media != nil {
        delete(m.media.ready, w.id)
    }

    if w.ctx != 0 {
        freeContext(w.ctx)
    }

    if w.base != nullPointer {
        m.threadSlots &^= 1 << ((w.base - workerBase) / workerSlotBytes)

        uc(memUnmap(m.handle, uint64(w.base), uintptr(w.stack + workerOverhead)))
    }
}

// startWorker initializes a fresh thread without inheriting the creator's
// registers. Virtual Pascal indexes the FS exception chain with ECX at entry.
func (m *Machine) startWorker(w *worker) {
    const (
        initialFlags = 1 << 1         // Keep x86 EFLAGS bit 1 set and the direction flag clear.
        startupBytes = 2 * dwordBytes // Return address and worker argument.
    )

    for i := range maxWorkerThreads {
        if m.threadSlots & (1 << i) == 0 {
            w.base = workerBase + i * workerSlotBytes
            m.threadSlots |= 1 << i

            break
        }
    }

    check(w.base != nullPointer, "thread stack limit")
    uc(memMap(m.handle, uint64(w.base), uintptr(w.stack + workerOverhead), dataPermissions))

    for _, reg := range [...]int32{ax, bp, bx, cx, di, dx, si} {
        m.set(reg, 0)
    }

    m.set(eflags, initialFlags)

    bottom := w.base + page
    top := bottom + w.stack

    stack := top - startupBytes

    m.initializeThread(w.base, bottom, top, w.id)
    m.words(stack, traps, w.arg)
    m.set(sp, stack)
    m.set(ip, w.entry)
}

// atThreadRoot reports whether the active thread can block between guest
// instructions. A worker dispatched inside an owner's callback still starts
// at its own root. A synchronous callback on that worker cannot be suspended.
func (m *Machine) atThreadRoot() bool {
    return m.depth == m.workerDepth
}

// emulateSlices splits worker or raster computation in backend counter units.
// Interactive workers can rotate at a safe boundary. Bounded jobs retain the
// remaining count across repaints. A trap or fault ends the turn immediately.
func (m *Machine) emulateSlices(pc int, remaining, quantum uintptr) int32 {
    const noTimeout = 0 // Use only the backend instruction or translation block counter.

    for {
        size := min(remaining, quantum)
        rc := m.emulate(uint64(pc), noTimeout, size)
        remaining -= size

        if rc != ucSuccess || remaining == 0 {
            return rc
        }

        pc = m.reg(ip)

        if pc == nullPointer {
            return rc
        }

        if time.Now().After(m.sliceEnd) {
            if m.AsyncWorkers && m.canRotateWorker() {
                //let the owner reach its next message wait before accepting input
                return rc
            }

            m.yieldJob()

            m.sliceEnd = time.Now().Add(hostSlice)
        }

        if !time.Now().Before(m.deadline) {
            check(m.interactiveTurn(), "execution budget exceeded")

            m.yieldJob()
        }
    }
}

// runWorker dispatches independent native compute turns together if possible.
// All API calls, waits and fallback execution use the saved process CPU.
func (m *Machine) runWorker() {
    if m.parallel != nil && m.parallel.pool.advance(m) {
        return
    }

    w := m.workers[0]
    m.workers = m.workers[1:]

    if m.Trace != nil {
        fmt.Fprintf(m.Trace, "Worker %d entry %#x arg %#x\n", w.id, w.entry, w.arg)
    }

    if m.workerCtx == 0 {
        uc(ctxAlloc(m.handle, &m.workerCtx))
    }

    m.mainSP = m.reg(sp)

    uc(ctxSave(m.handle, m.workerCtx))

    defer func() { uc(ctxRestore(m.handle, m.workerCtx)) }()

    if w.ctx != 0 {
        uc(ctxRestore(m.handle, w.ctx))

        if w.pipeRetry != nil {
            if code, done := m.interruptedPipeTransfer(w.pipeRetry); done {
                m.set(ip, m.reg(ip) + breakpointBytes)
                m.set(ax, code)
            }

            w.pipeRetry = nil
        }

        if w.waitCode != rcOK {
            m.set(ax, w.waitCode)

            w.waitCode = rcOK
        }
    } else {
        m.startWorker(&w)
    }

    yielded := false

    m.switchStorage(0, w.id)

    if m.parallel != nil {
        m.parallel.current = w.turn
        w.turn = computeTurn{}
    }

    m.workerID = w.id
    m.workerDepth = m.depth
    m.workerTIB = w.base
    m.process.activeStack = w.stack + workerOverhead

    m.refreshLocalInfo()
    m.descriptor(threadInfoSlot, w.base, threadInfoAccess, flatMode)
    m.set(fs, threadInfoSelector)

    defer func() {
        m.switchStorage(w.id, 0)

        m.workerID = 0
        m.workerDepth = 0
        m.workerTIB = 0
        m.process.activeStack = 0

        m.refreshLocalInfo()
        m.descriptor(threadInfoSlot, tib, threadInfoAccess, flatMode)

        if !yielded {
            m.releaseWorker(w)
        }

        if x := recover(); x != nil {
            if _, ok := x.(workerExit); !ok {
                panic(x)
            }
        }
    }()

    if _, presented := m.opengl.workerPresented[w.id]; presented && w.frameClock.started.IsZero() {
        w.frameClock.started = time.Now()
    }

    if m.execute() {
        return
    }

    if w.ctx == 0 {
        uc(ctxAlloc(m.handle, &w.ctx))
    }

    if m.preempted {
        m.preempted = false

        if m.parallel != nil {
            w.turn = m.parallel.current
            m.parallel.current = computeTurn{}

            if w.turn.eligible && w.serialAt != nullPointer && w.serialAt == m.reg(ip) {
                w.turn.eligible = false
            }
        }

        uc(ctxSave(m.handle, w.ctx))

        if m.opengl.workerPause {
            w.wake = w.frameClock.nextWake(time.Now(), m.opengl.workerIdle)
            m.opengl.workerPause, m.opengl.workerIdle = false, false
            m.blocked = append(m.blocked, w)
        } else {
            m.workers = append(m.workers, w)
        }

        yielded = true

        return
    }

    if m.LastAPI == "DosSleep" {
        //give other runnable workers a turn before resuming the caller
        m.set(ip, m.reg(ip) + breakpointBytes)
        m.set(ax, 0)
        uc(ctxSave(m.handle, w.ctx))

        if !m.waitUntil.IsZero() {
            w.wake, m.waitUntil = m.waitUntil, time.Time{}
            m.blocked = append(m.blocked, w)
        } else {
            m.workers = append(m.workers, w)
        }

        yielded = true

        return
    }

    if m.pendingInput != noInputWait {
        w.input, m.pendingInput = m.pendingInput, noInputWait
    } else if m.network.waiting(w.id) {
        //retry at the original instruction with the same thread and arguments
        w.wake = time.Now().Add(socketPollInterval)
    } else if m.pendingReadQueue != nil {
        //keep the saved PC on the original import until a writer or close wakes it
        w.readQueue, m.pendingReadQueue = m.pendingReadQueue, nil
    } else if m.pendingPipe != nil {
        w.pipe, m.pendingPipe = m.pendingPipe, nil

        if w.pipe.operation != pipeRead && w.pipe.operation != pipeWrite {
            m.set(ip, m.reg(ip) + breakpointBytes)
            m.set(ax, rcOK)
        }
    } else if m.waitEvent != 0 {
        //the semaphore wakeup completes this import with NO_ERROR
        m.set(ip, m.reg(ip) + breakpointBytes)
        m.set(ax, 0)

        w.muxOutput, m.muxOutput = m.muxOutput, nullPointer
        w.event, w.until = m.waitEvent, m.waitUntil
        m.waitEvent, m.waitUntil = 0, time.Time{}
    } else {
        //retry the original PM call only when a matching message arrives
        check(m.LastAPI == "WinGetMsg" || m.LastAPI == "WinWaitMsg", "unsupported worker wait")

        w.queue = m.Presentation
        w.filter = m.queueWait

        if queue := m.workerQueues[w.id]; queue != nil {
            w.filter = queue.filter
        }
    }

    uc(ctxSave(m.handle, w.ctx))

    m.blocked = append(m.blocked, w)
    yielded = true
}

// acceptsFrame follows an explicit HMQ when its creating PM thread opens
// a modeless dialog after entering WinGetMsg. Implicit waits stay with
// their original frame. A DOS queue wait cannot take PM input.
func (w *worker) acceptsFrame(view *Presentation) bool {
    if w.queue == nil || view == nil {
        return false
    }

    return w.queue == view ||
        w.filter.hmq != nullHandle && w.filter.hmq != pmQueue &&
            w.filter.hmq == view.windowQueue(view.clientHWND)
}

// waitingForMessage wakes the first eligible receiver. A worker taking
// over the implicit frame queue suspends its previous owner. An explicit
// secondary queue can sleep independently while the initial thread runs.
// Let PM workers continue to service input while the initial thread waits
// for a DOS queue instead of its own frame messages.
func (m *Machine) waitingForMessage() bool {
    ownsFrame := false

    for i, w := range m.blocked {
        if w.suspended || !w.acceptsFrame(m.Presentation) {
            continue
        }

        if w.filter.hmq == nullHandle {
            ownsFrame = true
        }

        if m.readyFor(w.filter) {
            w.queue = nil
            m.blocked = append(m.blocked[:i], m.blocked[i + 1:]...)
            m.workers = append(m.workers, w)

            return true
        }
    }

    if m.mainReadQueue != nil {
        return !m.mainReadQueue.readable()
    }

    return ownsFrame
}

// runWaitingWorker runs a peer while the owner waits for a post or a thread
// exit. During WinSendMsg the interrupted sender's CPU and guest stack must
// survive this nested dispatch. Only the receiving PM thread can enter here.
func (m *Machine) runWaitingWorker() {
    if m.workerTIB == nullPointer {
        m.runWorker()

        return
    }

    context := m.workerCtx
    stack := m.mainSP
    sender := m.workerTIB
    depth := m.workerDepth
    active := m.process.activeStack
    dispatch := m.pump.dispatch

    m.nestedWorkers++

    m.workerCtx = nullHandle
    m.pump.dispatch = false

    defer func() {
        if m.workerCtx != nullHandle {
            freeContext(m.workerCtx)
        }

        m.nestedWorkers--

        m.workerCtx = context
        m.mainSP = stack
        m.workerTIB = sender
        m.workerDepth = depth
        m.process.activeStack = active
        m.pump.dispatch = dispatch
    }()

    m.runWorker()
}

// sendToOwner dispatches a synchronous worker message using the receiving
// PM thread's exception chain and thread-local state.
func (m *Machine) sendToOwner(p params) int {
    if m.workerID == 0 || m.procs[p[0]] == 0 {
        return m.send(p[0], p[1], p[2], p[3])
    }

    id, stack := m.workerID, m.reg(sp)
    m.workerID = 0

    m.switchStorage(id, 0)
    m.refreshLocalInfo()
    m.set(sp, m.mainSP)

    m.descriptor(threadInfoSlot, tib, threadInfoAccess, flatMode)
    m.set(fs, threadInfoSelector)

    defer func() {
        m.workerID = id

        m.switchStorage(0, id)
        m.refreshLocalInfo()
        m.set(sp, stack)
        m.descriptor(threadInfoSlot, m.workerTIB, threadInfoAccess, flatMode)
        m.set(fs, threadInfoSelector)
    }()

    return m.send(p[0], p[1], p[2], p[3])
}
