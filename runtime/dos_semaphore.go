package pm

import (
    "strings"
    "time"
)

// maxSemaphores applies independently to event and recursive mutex tables.
// The timer bound limits scheduled notifications against those events.
const (
    maxSemaphores  = 1024
    maxEventTimers = 256
    semImmediate   = 0          // SEM_IMMEDIATE_RETURN in milliseconds.
    semIndefinite  = 0xffffffff // SEM_INDEFINITE_WAIT has no expiration.
)

// dosCreateEventSem creates an unnamed process-local event and returns its handle.
func (m *Machine) dosCreateEventSem(p params) int {
    if len(m.events) >= maxSemaphores {
        return rcNotEnoughMemory
    }

    if p[0] != nullPointer {
        return rcInvalidName
    }

    id := m.next()
    m.events[id] = p[3]

    m.words(p[1], id)

    return rcOK
}

// dosOpenEventSem opens an existing unnamed event and rejects unsupported event
// names.
func (m *Machine) dosOpenEventSem(p params) int {
    id := m.word(p[1])

    if p[0] != nullPointer {
        return rcSemNotFound
    }

    return m.retainSemaphore(m.events, id, p[1])
}

// dosCloseEventSem releases one event reference or removes the last handle.
func (m *Machine) dosCloseEventSem(p params) int {
    _, ok := m.events[p[0]]

    if !ok {
        return rcInvalidHandle
    }

    if m.semRefs[p[0]] > 0 {
        m.semRefs[p[0]]--
    } else {
        delete(m.events, p[0])
    }

    return rcOK
}

// dosPostEventSem increments the post count and wakes waiting workers, reporting an
// already posted event.
func (m *Machine) dosPostEventSem(p params) int {
    count, ok := m.events[p[0]]

    if !ok {
        return rcInvalidHandle
    }

    m.events[p[0]]++

    m.signalWorkers(p[0])

    if count != 0 {
        return rcAlreadyPosted
    }

    return rcOK
}

// dosWaitEventSem waits cooperatively for a post and preserves the retry state of a
// suspended caller.
func (m *Machine) dosWaitEventSem(p params) int {
    count, ok := m.events[p[0]]

    if !ok {
        return rcInvalidHandle
    }

    if count == 0 && p[1] != semImmediate && m.workerID != mainThreadID && m.atThreadRoot() {
        m.waitEvent = p[0]

        if p[1] != semIndefinite {
            m.waitUntil = time.Now().Add(time.Duration(uint32(p[1])) * time.Millisecond)
        }

        return wait
    }

    if count == 0 && p[1] != semImmediate && m.workerID == mainThreadID && len(m.workers) > 0 {
        until := time.Now().Add(time.Duration(uint32(p[1])) * time.Millisecond)

        //a worker can yield before the thread posting the event runs
        for len(m.workers) > 0 && time.Now().Before(until) {
            m.runWaitingWorker()

            count = m.events[p[0]]

            if count != 0 {
                break
            }
        }
    }

    if count == 0 {
        return rcTimeout
    }

    return rcOK
}

// dosQueryEventSem writes the event post count without resetting it.
func (m *Machine) dosQueryEventSem(p params) int {
    count, ok := m.events[p[0]]

    if !ok {
        return rcInvalidHandle
    }

    m.words(p[1], count)

    return rcOK
}

// dosResetEventSem writes and clears the post count, reporting an already reset
// event.
func (m *Machine) dosResetEventSem(p params) int {
    count, ok := m.events[p[0]]

    if !ok {
        return rcInvalidHandle
    }

    m.words(p[1], count)

    m.events[p[0]] = 0

    if count == 0 {
        return rcAlreadyReset
    }

    return rcOK
}

// dosCreateMutExSem creates a recursive mutex and rejects duplicate names in this
// process.
func (m *Machine) dosCreateMutExSem(p params) int {
    if len(m.mutex) >= maxSemaphores {
        return rcNotEnoughMemory
    }

    id := m.next()

    if p[0] != nullPointer {
        name := strings.ToUpper(m.text(p[0]))

        if m.mutexNames[name] != nullHandle {
            return rcDuplicateName
        }

        m.mutexNames[name] = id
    }

    m.mutex[id] = p[3]

    m.words(p[1], id)

    return rcOK
}

// dosOpenMutExSem opens a virtual mutex by name or by an existing handle.
func (m *Machine) dosOpenMutExSem(p params) int {
    id := m.word(p[1])

    if p[0] != nullPointer {
        id = m.mutexNames[strings.ToUpper(m.text(p[0]))]

        if id == nullHandle {
            return rcSemNotFound
        }
    }

    return m.retainSemaphore(m.mutex, id, p[1])
}

// retainSemaphore acquires another reference to a process-local semaphore and writes
// the resolved handle.
func (m *Machine) retainSemaphore(table map[int]int, id, out int) int {
    if _, ok := table[id]; !ok {
        return rcInvalidHandle
    }

    m.semRefs[id]++

    m.words(out, id)

    return rcOK
}

// dosRequestMutExSem acquires a virtual mutex recursively during serialized guest
// execution.
func (m *Machine) dosRequestMutExSem(p params) int {
    if _, ok := m.mutex[p[0]]; !ok {
        return rcInvalidHandle
    }

    m.mutex[p[0]]++

    return rcOK
}

// dosReleaseMutExSem releases one level of ownership or reports an unmatched release.
func (m *Machine) dosReleaseMutExSem(p params) int {
    depth, ok := m.mutex[p[0]]

    if !ok {
        return rcInvalidHandle
    }

    if depth <= 0 {
        return rcNotOwner
    }

    m.mutex[p[0]]--

    return rcOK
}

// dosCloseMutExSem drops a reference and unlinks the name on the final close.
func (m *Machine) dosCloseMutExSem(p params) int {
    handle := p[0]

    if _, ok := m.mutex[handle]; !ok {
        return rcInvalidHandle
    }

    if m.semRefs[handle] > 0 {
        m.semRefs[handle]--

        return rcOK
    }

    delete(m.mutex, handle)

    for name, id := range m.mutexNames {
        if id == handle {
            delete(m.mutexNames, name)
        }
    }

    return rcOK
}

// winRequestMutExSem uses the same recursive mutex as the DOS entry point.
func (m *Machine) winRequestMutExSem(p params) int {
    return m.dosRequestMutExSem(p)
}

// winWaitEventSem waits on the same process-local event as DosWaitEventSem.
func (m *Machine) winWaitEventSem(p params) int {
    return m.dosWaitEventSem(p)
}

// dosAsyncTimer posts one event after a millisecond delay.
func (m *Machine) dosAsyncTimer(p params) int {
    return m.createEventTimer(p, false)
}

// dosStartTimer starts a repeating event timer with a period in milliseconds.
func (m *Machine) dosStartTimer(p params) int {
    return m.createEventTimer(p, true)
}

// createEventTimer schedules the first post of a one-shot or repeating timer and
// returns its handle.
func (m *Machine) createEventTimer(p params, repeat bool) int {
    if _, ok := m.events[p[1]]; !ok || p[0] <= 0 || len(m.eventTimers) >= maxEventTimers {
        return rcInvalidParameter
    }

    if m.eventTimers == nil {
        m.eventTimers = make(map[int]eventTimer)
    }

    id := m.next()
    period := time.Duration(p[0]) * time.Millisecond
    timer := eventTimer{event: p[1], next: time.Now().Add(period)}

    if repeat {
        timer.interval = period
    }

    m.eventTimers[id] = timer

    m.words(p[2], id)

    return rcOK
}

// dosStopTimer cancels an active event timer or returns the OS/2 timer error.
func (m *Machine) dosStopTimer(p params) int {
    if _, ok := m.eventTimers[p[0]]; !ok {
        return rcTimerDateTime
    }

    delete(m.eventTimers, p[0])

    return rcOK
}
