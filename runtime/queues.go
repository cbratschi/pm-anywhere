package pm

import (
    "slices"
    "strings"
)

// queLIFO and quePriority select the non-default queue orders in BSEDOS.H.
// Zero selects QUE_FIFO. QUE_CONVERT_ADDRESS is independent of the order.
const (
    queLIFO           = 1 // QUE_LIFO
    quePriority       = 2 // QUE_PRIORITY
    queConvertAddress = 4 // QUE_CONVERT_ADDRESS
    queueOrderMask    = queLIFO | quePriority
    queueOptions      = queueOrderMask | queConvertAddress
)

// queueEntry preserves the writer's PID, caller-defined request and guest
// pointer. OS/2 queues pass the address without copying the pointed-to bytes.
type queueEntry struct {
    id         int
    pid        int
    request    int
    size       int
    address    int
    priority   int
    completion int // Packed CHILDINFO, allocated in the reader only upon delivery.
}

// dosQueue is named within a virtual process tree. Only its creator can
// remove entries or request a semaphore notification.
type dosQueue struct {
    name     string
    owner    *Machine
    mode     int
    entries  []queueEntry
    sequence int
    notify   map[int]bool
}

// queueTable maps process-local read and write handles to queue objects.
type queueTable map[int]*dosQueue

// namedQueue finds an active queue without consulting the host. A child
// can open a queue created by the application that started it.
func (m *Machine) namedQueue(name string) *dosQueue {
    root := m

    if m.parent != nil {
        root = m.parent
    }

    for _, process := range []*Machine{m, root} {
        for _, q := range process.queues {
            if q.name == name && q.owner != nil {
                return q
            }
        }
    }

    for _, child := range root.toolsRunning {
        if child != nil && !child.stopped {
            for _, q := range child.queues {
                if q.name == name && q.owner != nil {
                    return q
                }
            }
        }
    }

    return nil
}

// openQueue creates a named FIFO, LIFO or priority queue or returns an
// existing writer handle. Handles never refer to a host queue.
func (m *Machine) openQueue(create bool, p params) int {
    name := strings.ToUpper(m.text(p[2]))

    if !strings.HasPrefix(name, "\\QUEUES\\") || len(name) <= 8 || len(name) > 255 {
        return rcQueueInvalidName
    }

    q := m.namedQueue(name)
    out := p[1]

    if create {
        if q != nil {
            return rcQueueDuplicate
        }

        if p[1] &^ queueOptions != 0 || p[1] & queueOrderMask == queueOrderMask {
            return rcQueueInvalidPriority
        }

        q = &dosQueue{
            name:  name,
            owner: m,
            mode:  p[1] & queueOrderMask,
        }
        out = p[0]
    } else if q == nil {
        return rcQueueNameNotFound
    }

    if len(m.queues) >= 64 {
        return rcQueueNoMemory
    }

    if m.queues == nil {
        m.queues = make(queueTable)
    }

    handle := m.next()
    m.queues[handle] = q

    if !create {
        m.words(p[0], q.owner.word(pib))
    }

    m.words(out, handle)

    return 0
}

// writeRequest orders an element according to the creator's policy and
// posts each registered event at most once for this arrival.
func (q *dosQueue) writeRequest(pid int, p params) int {
    return q.enqueue(queueEntry{
        pid:      pid,
        request:  p[1],
        size:     p[2],
        address:  p[3],
        priority: p[4],
    })
}

// enqueue inserts a guest request or a session manager notification using
// the queue's ordering policy. Notify each registered semaphore once.
func (q *dosQueue) enqueue(entry queueEntry) int {
    const (
        maxQueueEntries  = 1024 // Bound pending entries in one virtual queue.
        maxQueuePriority = 15   // Highest DosWriteQueue element priority.
    )

    if len(q.entries) >= maxQueueEntries {
        return rcQueueNoMemory
    }

    if entry.priority > maxQueuePriority {
        return rcQueueInvalidPriority
    }

    index := len(q.entries)

    switch q.mode {
        case queLIFO:
            index = 0

        case quePriority:
            for index > 0 && q.entries[index - 1].priority < entry.priority {
                index--
            }
    }

    q.sequence++

    entry.id = q.sequence

    q.entries = slices.Insert(q.entries, index, entry)

    for sem := range q.notify {
        if _, ok := q.owner.events[sem]; ok {
            q.owner.events[sem]++

            q.owner.signalWorkers(sem)
        }
    }

    clear(q.notify)

    if q.owner != nil {
        q.owner.wakeQueueReaders(q)
    }

    return rcOK
}

// readable reports whether a suspended queue call can return data or
// observe that the owner closed the handle.
func (q *dosQueue) readable() bool {
    return q.owner == nil || len(q.entries) != 0
}

// wakeQueueReaders requeues each matching worker at its original import.
// Only the retry consumes data. A reader losing the race for the first
// element blocks again, while an explicitly suspended reader stays parked.
func (m *Machine) wakeQueueReaders(q *dosQueue) {
    pending := m.blocked[:0]

    for _, w := range m.blocked {
        if w.readQueue == q {
            w.readQueue = nil

            if !w.suspended {
                m.workers = append(m.workers, w)

                continue
            }
        }

        pending = append(pending, w)
    }

    m.blocked = pending
}

// readRequest implements a destructive read or a peek with an element ID.
// DCWW_WAIT yields to other threads without advancing the guest instruction.
// Only a nonblocking empty request registers an event for the next write.
func (m *Machine) readRequest(q *dosQueue, peek bool, p params) int {
    if p[5] != dcwwWait && p[5] != dcwwNoWait {
        return rcQueueInvalidWait
    }

    if len(q.entries) == 0 && p[5] == dcwwWait && m.waitPresentation(q) {
        return wait
    }

    if len(q.entries) == 0 && m.command != nil && m.command.related != 0 {
        m.advanceSessions(q, p[5] == dcwwWait)
    }

    if len(q.entries) == 0 && p[5] == dcwwWait {
        if !m.atThreadRoot() {
            return rcInterrupt
        }

        if m.workerID == mainThreadID {
            m.mainReadQueue = q
        } else {
            m.pendingReadQueue = q
        }

        return wait
    }

    if len(q.entries) == 0 {
        if p[7] != 0 {
            if _, ok := m.events[p[7]]; !ok {
                return rcInvalidHandle
            }

            if q.notify == nil {
                q.notify = make(map[int]bool)
            }

            q.notify[p[7]] = true
        }

        return rcQueueEmpty
    }

    element := p[4]

    if peek {
        element = m.word(p[4])
    }

    index := 0

    if element != 0 {
        for index < len(q.entries) && q.entries[index].id != element {
            index++
        }

        if index == len(q.entries) {
            return rcQueueNoElement
        }

        if peek {
            index++

            if index == len(q.entries) {
                return rcQueuePrevAtEnd
            }
        }
    }

    entry := &q.entries[index]

    if entry.completion != 0 && entry.address == nullPointer {
        entry.address = m.mapPages(entry.size, true)

        if entry.address == nullPointer {
            return rcQueueNoMemory
        }

        m.recordAllocation(entry.address, pagShared | pagCommit | dataPermissions)
        m.words(entry.address, entry.completion)
    }

    m.words(p[1], entry.pid, entry.request)
    m.words(p[2], entry.size)
    m.words(p[3], entry.address)

    if p[6] != 0 {
        m.write(p[6], []byte{byte(entry.priority)})
    }

    if peek {
        m.words(p[4], entry.id)
    } else {
        q.entries = slices.Delete(q.entries, index, index + 1)
    }

    return 0
}

// dosCreateQueue creates a named queue owned by the calling process.
func (m *Machine) dosCreateQueue(p params) int {
    return m.openQueue(true, p)
}

// dosOpenQueue returns a writer handle to an existing guest queue.
func (m *Machine) dosOpenQueue(p params) int {
    return m.openQueue(false, p)
}

// dosCloseQueue removes the queue when its owning process closes it,
// including through an alias obtained with DosOpenQueue. Other processes
// only lose their own writer handle.
func (m *Machine) dosCloseQueue(p params) int {
    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    delete(m.queues, p[0])

    if q.owner == m {
        for handle, other := range m.queues {
            if other == q {
                delete(m.queues, handle)
            }
        }

        q.owner = nil
        q.entries = nil
        q.notify = nil

        m.wakeQueueReaders(q)
    }

    return rcOK
}

// dosWriteQueue submits an element with the current guest PID.
func (m *Machine) dosWriteQueue(p params) int {
    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    return q.writeRequest(m.word(pib), p)
}

// dosQueryQueue writes the number of pending entries to guest memory.
func (m *Machine) dosQueryQueue(p params) int {
    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    m.words(p[1], len(q.entries))

    return rcOK
}

// dosPurgeQueue discards all entries if the caller owns the queue.
func (m *Machine) dosPurgeQueue(p params) int {
    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    if q.owner != m {
        return rcQueueNotOwned
    }

    q.entries = nil

    return rcOK
}

// dosReadQueue removes one entry from an owned queue or requests notification.
func (m *Machine) dosReadQueue(p params) int {
    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    if q.owner != m {
        return rcQueueNotOwned
    }

    return m.readRequest(q, false, p)
}

// dosPeekQueue inspects a queue entry without removing it.
func (m *Machine) dosPeekQueue(p params) int {
    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    if q.owner != m {
        return rcQueueNotOwned
    }

    return m.readRequest(q, true, p)
}
