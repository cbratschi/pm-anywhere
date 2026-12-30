package pm

import (
    "strings"
    "time"
)

// muxShared allows an unnamed shared set. DosCreateMuxWaitSem accepts
// up to 64 SEMRECORDs, each an HSEM and a user-defined ULONG.
const (
    muxShared         = 0x01 // DC_SEM_SHARED
    muxAny            = 0x02 // DCMW_WAIT_ANY
    muxAll            = 0x04 // DCMW_WAIT_ALL
    muxLimit          = 64
    muxRecordBytes    = 2 * dwordBytes
    rcDuplicateHandle = 284 // ERROR_DUPLICATE_HANDLE
    rcEmptyMux        = 286 // ERROR_EMPTY_MUXWAIT
    rcTooManyHandles  = 290 // ERROR_TOO_MANY_HANDLES
    rcWrongType       = 292 // ERROR_WRONG_TYPE
)

// muxRecord retains the guest key independently of the handle value.
type muxRecord struct {
    handle, key int
}

// muxSemaphore snapshots one homogeneous set in application order.
type muxSemaphore struct {
    name       string
    all, mutex bool
    records    []muxRecord
}

// muxWait preserves a main thread deadline and a latched result across
// yields. A worker may post and reset a member before the next dispatch.
type muxWait struct {
    handle, output int
    until          time.Time
    result         int
}

// contains reports whether an event or mutex belongs to this set.
func (mux *muxSemaphore) contains(handle int) bool {
    for _, member := range mux.records {
        if member.handle == handle {
            return true
        }
    }

    return false
}

// dosCreateMuxWaitSem validates all records before retaining any references.
func (m *Machine) dosCreateMuxWaitSem(p params) int {
    count, addr, mode := p[2], p[3], p[4] &^ muxShared

    if mode != muxAny && mode != muxAll || !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return rcInvalidParameter
    }

    if count > muxLimit || count < 0 {
        return rcTooManyHandles
    }

    if count > 0 && !m.guestBuffer(addr, count * muxRecordBytes, readAccess) {
        return rcInvalidAddress
    }

    if len(m.muxes) >= maxSemaphores {
        return rcNotEnoughMemory
    }

    mux := &muxSemaphore{all: mode == muxAll}

    if p[0] != nullPointer {
        mux.name = strings.ToUpper(m.text(p[0]))

        for _, other := range m.muxes {
            if other.name == mux.name {
                return rcDuplicateName
            }
        }
    }

    for i := range count {
        record := addr + i * muxRecordBytes
        handle := m.word(record)
        _, event := m.events[handle]

        if !event && m.mutex[handle] == nil {
            return rcInvalidHandle
        }

        if mux.contains(handle) {
            return rcDuplicateHandle
        }

        if i > 0 && mux.mutex == event {
            return rcWrongType
        }

        mux.mutex = !event
        mux.records = append(mux.records, muxRecord{handle, m.word(record + dwordBytes)})
    }

    if m.muxes == nil {
        m.muxes = make(map[int]*muxSemaphore)
    }

    if m.semRefs == nil {
        m.semRefs = make(map[int]int)
    }

    for _, member := range mux.records {
        m.semRefs[member.handle]++
    }

    handle := m.next()
    m.muxes[handle] = mux

    m.words(p[1], handle)

    return rcOK
}

// dosCloseMuxWaitSem releases the set without interrupting active waits.
func (m *Machine) dosCloseMuxWaitSem(p params) int {
    mux := m.muxes[p[0]]

    if mux == nil {
        return rcInvalidHandle
    }

    if m.mainMux != nil && m.mainMux.handle == p[0] {
        return rcSemBusy
    }

    for _, w := range m.blocked {
        if w.event == p[0] {
            return rcSemBusy
        }
    }

    delete(m.muxes, p[0])

    for _, member := range mux.records {
        if mux.mutex {
            m.dosCloseMutExSem(params{member.handle})
        } else {
            m.dosCloseEventSem(params{member.handle})
        }
    }

    return rcOK
}

// acquireMux checks the entire requested set before taking any mutex.
// A wait for any returns the first ready member in the supplied order.
func (m *Machine) acquireMux(mux *muxSemaphore, tid, output int) int {
    if !m.guestBuffer(output, dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if len(mux.records) == 0 {
        return rcEmptyMux
    }

    var selected []muxRecord

    for _, member := range mux.records {
        ready := m.events[member.handle] != 0

        if mux.mutex {
            sem := m.mutex[member.handle]

            if sem.abandoned {
                return rcSemOwnerDied
            }

            ready = !sem.owned() || sem.tid == tid

            if ready && sem.depth >= maxMutexRequests {
                return rcTooManySemRequests
            }
        }

        if ready {
            selected = append(selected, member)

            if !mux.all {
                break
            }
        } else if mux.all {
            return rcTimeout
        }
    }

    if len(selected) == 0 {
        return rcTimeout
    }

    if mux.mutex {
        for _, member := range selected {
            sem := m.mutex[member.handle]
            sem.tid = tid

            sem.depth++
        }
    }

    m.words(output, selected[0].key)

    return rcOK
}

// notifyMainMux latches a ready set even if the posting worker resets it.
func (m *Machine) notifyMainMux(event int) {
    req := m.mainMux

    if req == nil || req.result != wait {
        return
    }

    if !req.until.IsZero() && !time.Now().Before(req.until) {
        req.result = rcTimeout

        return
    }

    if mux := m.muxes[req.handle]; mux != nil && mux.contains(event) {
        if rc := m.acquireMux(mux, pmThreadID, req.output); rc != rcTimeout {
            req.result = rc
        }
    }
}

// dosWaitMuxWaitSem suspends a guest thread until the set is ready or
// the original millisecond timeout expires. Polls never suspend a caller.
func (m *Machine) dosWaitMuxWaitSem(p params) int {
    handle, timeout, output := p[0], p[1], p[2]
    mux := m.muxes[handle]

    if mux == nil {
        return rcInvalidHandle
    }

    if req := m.mainMux; req != nil && m.atMainRoot() {
        if req.result == wait && (req.until.IsZero() || time.Now().Before(req.until)) {
            return wait
        }

        m.mainMux = nil

        if req.result == wait {
            return rcTimeout
        }

        return req.result
    }

    rc := m.acquireMux(mux, m.mutexTID(), output)

    if rc != rcTimeout || timeout == semImmediate {
        return rc
    }

    if !m.atThreadRoot() {
        return rcInterrupt
    }

    var until time.Time

    if timeout != semIndefinite {
        until = time.Now().Add(time.Duration(uint32(timeout)) * time.Millisecond)
    }

    if m.workerID == mainThreadID {
        m.mainMux = &muxWait{handle, output, until, wait}
    } else {
        m.waitEvent, m.waitUntil, m.muxOutput = handle, until, output
    }

    return wait
}
