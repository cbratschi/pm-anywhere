package pm

import (
    "strings"
    "time"
)

// maxMutexRequests is the OS/2 Control Program Guide's limit on recursive
// requests. The count itself is exposed as a 32-bit ULONG.
const maxMutexRequests = 65535

// mutexSemaphore retains the last owner and request count when a thread dies.
// Handles are private to one virtual process, whose PID is in its PIB.
type mutexSemaphore struct {
    tid       int // Guest-visible TID, zero while unowned.
    depth     int
    abandoned bool
}

// owned reports whether a live thread holds the semaphore.
func (s *mutexSemaphore) owned() bool {
    return s.depth > 0 && !s.abandoned
}

// mutexTID converts the scheduler's main-thread sentinel into the TID stored
// in the guest TIB. Worker IDs already use the OS/2 numbering scheme.
func (m *Machine) mutexTID() int {
    if m.workerID == mainThreadID {
        return pmThreadID
    }

    return m.workerID
}

// dosCreateMutExSem creates a recursive mutex and rejects duplicate names in this
// process. The caller owns an initially acquired mutex at depth one.
func (m *Machine) dosCreateMutExSem(p params) int {
    const dcSemShared = 0x01 // DC_SEM_SHARED for an unnamed semaphore.

    if len(m.mutex) >= maxSemaphores {
        return rcNotEnoughMemory
    }

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) ||
        p[0] == nullPointer && p[2] &^ dcSemShared != 0 ||
        p[3] != pmFalse && p[3] != pmTrue {
        return rcInvalidParameter
    }

    if m.mutex == nil {
        m.mutex = make(map[int]*mutexSemaphore)
    }

    id := m.next()

    if p[0] != nullPointer {
        name := strings.ToUpper(m.text(p[0]))

        if m.mutexNames[name] != nullHandle {
            return rcDuplicateName
        }

        if m.mutexNames == nil {
            m.mutexNames = make(map[string]int)
        }

        m.mutexNames[name] = id
    }

    sem := &mutexSemaphore{}

    if p[3] == pmTrue {
        sem.tid = m.mutexTID()

        sem.depth++
    }

    m.mutex[id] = sem

    m.words(p[1], id)

    return rcOK
}

// dosOpenMutExSem opens a virtual mutex by name or by an existing handle.
// A dead owner is reported after opening, so the caller can query and close it.
func (m *Machine) dosOpenMutExSem(p params) int {
    if !m.guestBuffer(p[1], dwordBytes, dataPermissions) {
        return rcInvalidParameter
    }

    id := m.word(p[1])

    if p[0] != nullPointer {
        id = m.mutexNames[strings.ToUpper(m.text(p[0]))]

        if id == nullHandle {
            return rcSemNotFound
        }
    }

    sem := m.mutex[id]

    if sem == nil {
        return rcInvalidHandle
    }

    if rc := m.retainSemaphore(id, p[1]); rc != rcOK {
        return rc
    }

    if sem.abandoned {
        return rcSemOwnerDied
    }

    return rcOK
}

// dosQueryMutexSem writes the owner's PID, TID and request count without
// taking ownership. A dead owner's details remain available until close.
func (m *Machine) dosQueryMutexSem(p params) int {
    sem := m.mutex[p[0]]

    if sem == nil {
        return rcInvalidHandle
    }

    for _, out := range p[1:4] {
        if !m.guestBuffer(out, dwordBytes, writeAccess) {
            return rcInvalidParameter
        }
    }

    var pid int

    if sem.depth > 0 {
        pid = m.word(pib)
    }

    m.words(p[1], pid)
    m.words(p[2], sem.tid)
    m.words(p[3], sem.depth)

    if sem.abandoned {
        return rcSemOwnerDied
    }

    return rcOK
}

// dosRequestMutExSem acquires a mutex recursively for its owning thread.
// A contending worker yields until release, timeout or owner exit. On the
// main thread, only a runnable peer can release the mutex during this call.
func (m *Machine) dosRequestMutExSem(p params) int {
    handle, timeout := p[0], p[1]
    caller := m.mutexTID()
    sem := m.mutex[handle]

    if sem == nil {
        return rcInvalidHandle
    }

    if sem.owned() && sem.tid != caller && timeout != semImmediate {
        var until time.Time

        if timeout != semIndefinite {
            until = time.Now().Add(time.Duration(uint32(timeout)) * time.Millisecond)
        }

        if m.workerID != mainThreadID && m.atThreadRoot() {
            m.waitEvent = handle
            m.waitUntil = until

            return wait
        }

        for m.workerID == mainThreadID && len(m.workers) > 0 && sem.owned() &&
            (until.IsZero() || time.Now().Before(until)) {
            m.runWaitingWorker()

            if m.mutex[handle] != sem {
                return rcInvalidHandle
            }
        }
    }

    if sem.abandoned {
        return rcSemOwnerDied
    }

    if sem.owned() && sem.tid != caller {
        return rcTimeout
    }

    if sem.depth >= maxMutexRequests {
        return rcTooManySemRequests
    }

    sem.tid = caller

    sem.depth++

    return rcOK
}

// dosReleaseMutExSem releases one level of ownership or reports an unmatched
// release. At the final release, one equal-priority waiter inherits the mutex.
func (m *Machine) dosReleaseMutExSem(p params) int {
    handle := p[0]
    sem := m.mutex[handle]

    if sem == nil {
        return rcInvalidHandle
    }

    if !sem.owned() || sem.tid != m.mutexTID() {
        return rcNotOwner
    }

    sem.depth--

    if sem.depth == 0 {
        *sem = mutexSemaphore{}

        m.passMutex(handle, sem)

        if !sem.owned() {
            m.signalWorkers(handle)
        }
    }

    return rcOK
}

// passMutex transfers ownership before resuming the first unexpired waiter.
// A prior explicit suspension remains in force until DosResumeThread.
func (m *Machine) passMutex(handle int, sem *mutexSemaphore) {
    if len(m.blocked) == 0 {
        return
    }

    m.expireSemaphoreWaits(time.Now())

    for i, w := range m.blocked {
        if w.event != handle {
            continue
        }

        sem.tid = w.id

        sem.depth++

        w.event = nullHandle
        w.until = time.Time{}

        if w.suspended {
            m.blocked[i] = w
        } else {
            m.blocked = append(m.blocked[:i], m.blocked[i + 1:]...)
            m.workers = append(m.workers, w)
        }

        return
    }
}

// abandonMutexes records an ended owner's last request count. Waiting threads
// receive ERROR_SEM_OWNER_DIED and cannot enter the abandoned critical section.
func (m *Machine) abandonMutexes(tid int) {
    for handle, sem := range m.mutex {
        if !sem.owned() || sem.tid != tid {
            continue
        }

        sem.abandoned = true

        for i, w := range m.blocked {
            if w.event == handle {
                m.blocked[i].waitCode = rcSemOwnerDied
            }
        }

        m.signalWorkers(handle)
    }
}

// dosCloseMutExSem drops a reference and unlinks the name on the final close.
// A final close fails while a live thread still owns the semaphore.
func (m *Machine) dosCloseMutExSem(p params) int {
    handle := p[0]
    sem := m.mutex[handle]

    if sem == nil {
        return rcInvalidHandle
    }

    if m.semRefs[handle] > 0 {
        m.semRefs[handle]--

        return rcOK
    }

    if sem.owned() {
        return rcSemBusy
    }

    delete(m.mutex, handle)
    delete(m.semRefs, handle)

    for name, id := range m.mutexNames {
        if id == handle {
            delete(m.mutexNames, name)
        }
    }

    return rcOK
}
