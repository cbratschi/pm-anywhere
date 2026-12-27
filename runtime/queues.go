package pm

import (
    "slices"
    "strings"
)

// queueEntry preserves the writer's PID, caller-defined request and guest
// pointer. OS/2 queues pass the address without copying the pointed-to bytes.
type queueEntry struct {
    id       int
    pid      int
    request  int
    size     int
    address  int
    priority int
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

        if p[1] &^ 7 != 0 || p[1] & 3 == 3 {
            return rcQueueInvalidPriority
        }

        q = &dosQueue{
            name:  name,
            owner: m,
            mode:  p[1] & 3,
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
    if len(q.entries) >= 1024 {
        return rcQueueNoMemory
    }

    if p[4] > 15 {
        return rcQueueInvalidPriority
    }

    index := len(q.entries)

    switch q.mode {
        case 1:
            index = 0

        case 2:
            for index > 0 && q.entries[index - 1].priority < p[4] {
                index--
            }
    }

    q.sequence++

    q.entries = slices.Insert(q.entries, index, queueEntry{
        id:       q.sequence,
        pid:      pid,
        request:  p[1],
        size:     p[2],
        address:  p[3],
        priority: p[4],
    })

    for sem := range q.notify {
        if _, ok := q.owner.events[sem]; ok {
            q.owner.events[sem]++

            q.owner.signalWorkers(sem)
        }
    }

    clear(q.notify)

    return 0
}

// readRequest implements a destructive read or a peek with an element ID.
// A nonblocking empty request can register an event for the next write.
func (m *Machine) readRequest(q *dosQueue, peek bool, p params) int {
    if p[5] > 1 {
        return rcQueueInvalidWait
    }

    if p[5] == 0 && m.workerID == 0 && m.depth == 0 {
        for len(q.entries) == 0 && len(m.workers) != 0 {
            m.runWorker()
        }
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

    entry := q.entries[index]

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

// queueAPI dispatches QUECALLS requests against the caller's private
// queue handles. Closing the owner's last handle invalidates open writers.
func (m *Machine) queueAPI(api string, p params) int {
    if api == "DosCreateQueue" || api == "DosOpenQueue" {
        return m.openQueue(api == "DosCreateQueue", p)
    }

    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    switch api {
        case "DosCloseQueue":
            delete(m.queues, p[0])

            if q.owner == m {
                for _, other := range m.queues {
                    if other == q {
                        return 0
                    }
                }

                q.owner = nil
                q.entries = nil
            }

        case "DosWriteQueue":
            return q.writeRequest(m.word(pib), p)

        case "DosQueryQueue":
            m.words(p[1], len(q.entries))

        case "DosPurgeQueue", "DosReadQueue", "DosPeekQueue":
            if q.owner != m {
                return rcQueueNotOwned
            }

            if api == "DosPurgeQueue" {
                q.entries = nil

                return 0
            }

            return m.readRequest(q, api == "DosPeekQueue", p)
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

// dosCloseQueue releases a handle and invalidates writers when the owner closes its
// last handle.
func (m *Machine) dosCloseQueue(p params) int {
    q := m.queues[p[0]]

    if q == nil || q.owner == nil {
        return rcQueueInvalidHandle
    }

    delete(m.queues, p[0])

    if q.owner == m {
        for _, other := range m.queues {
            if other == q {
                return rcOK
            }
        }

        q.owner = nil
        q.entries = nil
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
