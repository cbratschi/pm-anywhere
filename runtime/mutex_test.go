package pm

import (
    "testing"
    "time"
)

// Exercise the actual DOSCALLS and PMWIN ordinals against one HMTX table.
const (
    createMutex       = "DOSCALLS.331"
    openMutex         = "DOSCALLS.332"
    closeMutex        = "DOSCALLS.333"
    requestMutex      = "DOSCALLS.334"
    releaseMutex      = "DOSCALLS.335"
    queryMutex        = "DOSCALLS.336"
    requestPMMutex    = "PMWIN.979"
    privateSemaphore  = 0 // flAttr without DC_SEM_SHARED.
    noMutexOwner      = 0 // Unowned PID, TID and request count.
    initialMutexDepth = 1 // An owned creation is the first request.
)

// TestQueryMutexSem checks public process and thread IDs, recursive ownership,
// handle references and all-or-nothing writes through the OS/2 API.
func TestQueryMutexSem(t *testing.T) {
    const (
        out       = rasterPage
        second    = out + dwordBytes
        pid       = second + dwordBytes
        tid       = pid + dwordBytes
        depth     = tid + dwordBytes
        name      = depth + dwordBytes
        semaphore = "\\SEM32\\GROUP\\GUARD"
        childPID  = 8 // A guest process other than main PID 1.
        peerTID   = pmThreadID + 1
        nested    = initialMutexDepth + 1
        boundary  = rasterPage + page - 1
        sentinel  = 0x76543210 // Untouched if an output pointer is invalid.
    )

    m := newAPIMachine(t)

    m.words(pib, childPID)
    m.putText(name, semaphore, guestPathBytes)

    if rc := callOrdinal(t, m, createMutex, name, out, privateSemaphore, pmFalse); rc != rcOK {
        t.Fatalf("create unowned mutex returned %d", rc)
    }

    h := m.word(out)

    m.words(pid, sentinel, sentinel, sentinel)

    if callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcOK ||
        m.word(pid) != noMutexOwner || m.word(tid) != noMutexOwner || m.word(depth) != noMutexOwner {
        t.Fatal("unowned semaphore retained an owner or request count")
    }

    if callOrdinal(t, m, openMutex, name, second) != rcOK || m.word(second) != h ||
        callOrdinal(t, m, requestMutex, h, semImmediate) != rcOK ||
        callOrdinal(t, m, requestPMMutex, m.word(second), semImmediate) != rcOK {
        t.Fatal("the two requests did not use the same named mutex")
    }

    m.workerID = peerTID

    if rc := callOrdinal(t, m, queryMutex, h, pid, tid, depth); rc != rcOK ||
        m.word(pid) != childPID || m.word(tid) != pmThreadID || m.word(depth) != nested {
        t.Fatalf("owner query returned %d, PID %d TID %d depth %d", rc, m.word(pid), m.word(tid), m.word(depth))
    }

    if callOrdinal(t, m, requestMutex, h, semImmediate) != rcTimeout ||
        callOrdinal(t, m, releaseMutex, h) != rcNotOwner ||
        callOrdinal(t, m, closeMutex, h) != rcOK || callOrdinal(t, m, closeMutex, h) != rcSemBusy {
        t.Fatal("a second thread acquired, released or destroyed a live mutex")
    }

    m.workerID = mainThreadID

    m.words(pid, sentinel, sentinel, sentinel)

    if callOrdinal(t, m, queryMutex, h, nullPointer, tid, depth) != rcInvalidParameter ||
        callOrdinal(t, m, queryMutex, h, pid, boundary, depth) != rcInvalidParameter ||
        callOrdinal(t, m, queryMutex, h, pid, tid, boundary) != rcInvalidParameter ||
        m.word(pid) != sentinel || m.word(tid) != sentinel || m.word(depth) != sentinel {
        t.Fatal("a bad output pointer caused a partial query")
    }

    if callOrdinal(t, m, releaseMutex, h) != rcOK || callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcOK ||
        m.word(depth) != initialMutexDepth || callOrdinal(t, m, releaseMutex, h) != rcOK ||
        callOrdinal(t, m, closeMutex, h) != rcOK ||
        callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcInvalidHandle ||
        callOrdinal(t, m, openMutex, name, second) != rcSemNotFound {
        t.Fatal("recursive ownership or final close failed")
    }
}

// TestMutexRequestLimit checks the documented 16-bit count limit against a
// 32-bit query result without performing thousands of guest transitions.
func TestMutexRequestLimit(t *testing.T) {
    const (
        out   = rasterPage
        pid   = out + dwordBytes
        tid   = pid + dwordBytes
        depth = tid + dwordBytes
        limit = 65535 // Control Program Guide, Requesting a Mutex Semaphore.
    )

    m := newAPIMachine(t)

    if rc := callOrdinal(t, m, createMutex, nullPointer, out, privateSemaphore, pmTrue); rc != rcOK {
        t.Fatalf("owned creation returned %d", rc)
    }

    h := m.word(out)
    m.mutex[h].depth = limit - 1

    if callOrdinal(t, m, requestMutex, h, semImmediate) != rcOK ||
        callOrdinal(t, m, requestMutex, h, semImmediate) != rcTooManySemRequests ||
        callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcOK || m.word(depth) != limit {
        t.Fatal("recursive request count wrapped or changed after failure")
    }
}

// mutexResult holds the APIRET written by the x86 waiter. The helper leaves
// separate guest output space for semaphore creation and ownership queries.
const mutexResult = rasterPage + page / 2

// mutexWaitMachine runs an x86 worker that requests its argument semaphore,
// records the APIRET, releases on success and returns to the dispatcher.
func mutexWaitMachine(t *testing.T, timeout int) (*Machine, int) {
    t.Helper()

    const (
        out         = mutexResult + dwordBytes
        requestSlot = 0          // First trap, DosRequestMutexSem.
        releaseSlot = 1          // Second trap, DosReleaseMutexSem.
        awaiting    = 0xffffffff // Distinguish a suspended request from NO_ERROR.
    )

    //mov ebx,[esp+4], push timeout, push ebx, call DosRequestMutexSem
    code := []byte{0x8b, 0x5c, 0x24, 0x04, 0x68}
    code = le.AppendUint32(code, uint32(timeout))
    code = append(code, 0x53, 0xb8)
    code = le.AppendUint32(code, uint32(trapAddress(requestSlot)))

    //clean the stack, save EAX, return early for a failed request
    code = append(code, 0xff, 0xd0, 0x83, 0xc4, 0x08, 0xa3)
    code = le.AppendUint32(code, mutexResult)
    code = append(code, 0x85, 0xc0, 0x75, 0x0b, 0x53, 0xb8)
    code = le.AppendUint32(code, uint32(trapAddress(releaseSlot)))
    code = append(code, 0xff, 0xd0, 0x83, 0xc4, 0x04, nearReturn)

    m := newCallbackMachine(t, code)

    m.bindImports([]string{requestMutex, releaseMutex})
    m.words(mutexResult, awaiting)

    if rc := callOrdinal(t, m, createMutex, nullPointer, out, privateSemaphore, pmTrue); rc != rcOK {
        t.Fatalf("initial mutex acquisition returned %d", rc)
    }

    return m, m.word(out)
}

// TestMutexWorkers checks FIFO handoff to only one waiter and the main
// thread's ability to wait cooperatively for a running worker to release it.
func TestMutexWorkers(t *testing.T) {
    const (
        first       = pmThreadID + 1
        second      = first + 1
        oneWaiter   = 1
        bothWaiting = 2
        pid         = mutexResult + dwordBytes
        tid         = pid + dwordBytes
        depth       = tid + dwordBytes
    )

    m, h := mutexWaitMachine(t, semIndefinite)
    m.workers = []worker{
        {id: first, entry: rasterPage, stack: minWorkerStack, arg: h},
        {id: second, entry: rasterPage, stack: minWorkerStack, arg: h},
    }

    m.runWorker()
    m.runWorker()

    if len(m.blocked) != bothWaiting || len(m.workers) != 0 || m.WakeDelay() != noWake {
        t.Fatalf("expected two indefinite waiters, got %+v", m.blocked)
    }

    if callOrdinal(t, m, releaseMutex, h) != rcOK || len(m.blocked) != oneWaiter ||
        callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcOK ||
        m.word(tid) != first || m.word(depth) != initialMutexDepth {
        t.Fatal("final release did not transfer ownership to the first waiter")
    }

    m.runWorker()

    if m.word(mutexResult) != rcOK || len(m.blocked) != 0 || len(m.workers) != oneWaiter ||
        callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcOK || m.word(tid) != second {
        t.Fatal("the first worker did not transfer ownership to the second")
    }

    if callOrdinal(t, m, requestMutex, h, semIndefinite) != rcOK ||
        callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcOK || m.word(tid) != pmThreadID ||
        m.threadSlots != 0 || len(m.workers) != 0 {
        t.Fatal("the main thread did not wait for the final worker")
    }
}

// TestMutexTimeout simulates a worker deadline without a real-time sleep.
// A later release must not transfer ownership to the timed-out thread.
func TestMutexTimeout(t *testing.T) {
    const (
        caller  = pmThreadID + 1
        timeout = int(time.Minute / time.Millisecond)
        waiting = 1
    )

    m, h := mutexWaitMachine(t, timeout)
    m.workers = []worker{{id: caller, entry: rasterPage, stack: minWorkerStack, arg: h}}

    m.runWorker()

    if len(m.blocked) != waiting || m.blocked[0].until.IsZero() || m.WakeDelay() == noWake {
        t.Fatalf("missing worker timeout, blocked %+v", m.blocked)
    }

    m.pollTimers(m.blocked[0].until)

    if callOrdinal(t, m, releaseMutex, h) != rcOK || len(m.workers) != waiting {
        t.Fatal("a timed-out thread still owned the mutex")
    }

    m.runWorker()

    if m.word(mutexResult) != rcTimeout || m.mutex[h].owned() || m.threadSlots != 0 {
        t.Fatal("timeout did not resume the guest with ERROR_TIMEOUT")
    }
}

// TestMutexOwnerExit preserves the ended owner's ID and request count,
// unblocks a real waiting thread and permits closing the abandoned mutex.
func TestMutexOwnerExit(t *testing.T) {
    const (
        ended     = pmThreadID + 1
        waiter    = ended + 1
        pid       = mutexResult + dwordBytes
        tid       = pid + dwordBytes
        depth     = tid + dwordBytes
        nested    = initialMutexDepth + 1
        oneWaiter = 1
    )

    m, h := mutexWaitMachine(t, semIndefinite)

    if callOrdinal(t, m, releaseMutex, h) != rcOK {
        t.Fatal("initial release failed")
    }

    m.workerID = ended

    for range nested {
        if callOrdinal(t, m, requestMutex, h, semImmediate) != rcOK {
            t.Fatal("worker request failed")
        }
    }

    m.workerID = mainThreadID
    m.workers = []worker{{id: waiter, entry: rasterPage, stack: minWorkerStack, arg: h}}

    m.runWorker()
    m.releaseWorker(worker{id: ended})

    if len(m.workers) != oneWaiter || callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcSemOwnerDied ||
        m.word(pid) != pmProcessID || m.word(tid) != ended || m.word(depth) != nested {
        t.Fatal("owner exit lost its diagnostic metadata or stranded a worker")
    }

    m.runWorker()
    m.words(pid, h)

    if m.word(mutexResult) != rcSemOwnerDied || callOrdinal(t, m, requestMutex, h, semImmediate) != rcSemOwnerDied ||
        callOrdinal(t, m, openMutex, nullPointer, pid) != rcSemOwnerDied ||
        callOrdinal(t, m, closeMutex, h) != rcOK || callOrdinal(t, m, closeMutex, h) != rcOK ||
        callOrdinal(t, m, queryMutex, h, pid, tid, depth) != rcInvalidHandle {
        t.Fatal("abandoned mutex became available or could not be closed")
    }
}
