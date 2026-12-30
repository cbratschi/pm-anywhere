package pm

import "time"

// pipeOperation separates waits that finish on a state transition from
// I/O requests that must retry with the actual guest registers and memory.
type pipeOperation uint8

// pipeConnect, pipeWaitName and pipeFlush complete on notification.
// Reads and writes retry on the original thread without a host pointer.
const (
    pipeConnect pipeOperation = iota
    pipeWaitName
    pipeFlush
    pipeRead
    pipeWrite
)

// pipeRequest models a single blocked guest call. A wait by name uses no
// endpoint, since another instance may become available first.
type pipeRequest struct {
    operation pipeOperation
    endpoint  *pipe
    peer      *pipe // Original peer identity across a disconnect and reconnect.
    actual    int   // Address of the read count, checked again on forced EOF.
    handle    int
    name      string
    deadline  time.Time // Zero for an indefinite DosWaitNPipe.
    size      int       // Bytes the writer needs to fit into a receiver's queue.
    completed bool      // A control operation can finish before the main thread retries its import.
    result    int       // Saved OS/2 return code when completed is true.
}

// blockPipe parks a worker or yields the main thread to the session loop.
// Nested callbacks cannot be suspended and return ERROR_INTERRUPT.
func (m *Machine) blockPipe(request pipeRequest) int {
    if !m.atThreadRoot() {
        return rcInterrupt
    }

    if request.endpoint != nil {
        request.peer = request.endpoint.named.peer
    }

    if m.workerID == mainThreadID {
        m.mainPipe = &request
    } else {
        m.pendingPipe = &request
    }

    return wait
}

// notifyPipes resumes waiting workers and a blocked prelinked child after
// an endpoint changes. A suspended worker waits for DosResumeThread.
func (m *Machine) notifyPipes() {
    if m.parent != nil {
        m.parent.postPipeEvents()
        m.parent.wakePipeWorkers()
    }

    m.postPipeEvents()
    m.wakePipeWorkers()
    m.resumePipeChild()
}

// resumePipeControl consumes a blocked main-thread control call exactly
// once. Preserve the deadline until the request finishes. Reads and writes
// still need their original buffer transfer.
func (m *Machine) resumePipeControl(operation pipeOperation) (int, bool) {
    r := m.mainPipe

    if r == nil || r.operation != operation || !m.atMainRoot() {
        return rcOK, false
    }

    result := m.pipeResult(r, time.Now())

    if result != wait {
        m.mainPipe = nil
    }

    return result, true
}

// wakePipeWorkers observes the main thread before scheduling any workers.
// A second worker can consume a listener or refill an empty queue before
// the waiting import runs again. Retain the first completion on both paths.
func (m *Machine) wakePipeWorkers() {
    if len(m.blocked) == 0 && m.mainPipe == nil {
        return
    }

    now := time.Now()

    if r := m.mainPipe; r != nil && !r.completed && r.operation != pipeRead && r.operation != pipeWrite {
        r.result = m.pipeResult(r, now)
        r.completed = r.result != wait
    }

    pending := m.blocked[:0]

    for _, w := range m.blocked {
        if w.pipe != nil {
            code := m.pipeResult(w.pipe, now)

            if code != wait {
                if w.pipe.operation == pipeRead || w.pipe.operation == pipeWrite {
                    w.pipeRetry = w.pipe
                }

                w.pipe = nil
                w.waitCode = code

                if !w.suspended {
                    m.workers = append(m.workers, w)

                    continue
                }
            }
        }

        pending = append(pending, w)
    }

    m.blocked = pending
}

// interruptedPipeTransfer prevents a blocked read or write from being
// retried against a replacement connection, even if the handle stayed open.
// A disconnected read ends at EOF. The opposite end's last close can leave
// unread data, which remains available to the surviving handle.
func (m *Machine) interruptedPipeTransfer(r *pipeRequest) (int, bool) {
    s := m.pipes[r.handle]

    if s == r.endpoint && (s.named.peer == r.peer ||
        r.operation == pipeRead && s.named.state == pipeClosing && len(s.data) > 0) {
        return rcOK, false
    }

    if r.operation == pipeWrite {
        return rcBrokenPipe, true
    }

    if !m.guestBuffer(r.actual, dwordBytes, writeAccess) {
        return rcInvalidAddress, true
    }

    m.words(r.actual, 0)

    return rcOK, true
}

// pipeResult tests a saved wait without polling the CPU. Completion of a
// read or write merely retries the import on its original thread.
func (m *Machine) pipeResult(r *pipeRequest, now time.Time) int {
    if r.completed {
        return r.result
    }

    if r.operation == pipeWaitName {
        if !r.deadline.IsZero() && !now.Before(r.deadline) {
            return rcSemTimeout
        }

        s, _ := m.pipeServers(r.name)

        if s == nil {
            return rcFileNotFound
        }

        if s.named.state == pipeListening {
            return rcOK
        }

        return wait
    }

    s := r.endpoint
    end := s.named

    if m.pipes[r.handle] != s || end.state != pipeConnected || r.operation != pipeConnect && end.peer != r.peer {
        if r.operation == pipeFlush {
            return rcInvalidHandle
        }

        if r.operation == pipeConnect {
            if end.state == pipeListening && m.pipes[r.handle] == s {
                return wait
            }

            return rcBrokenPipe
        }

        return rcOK
    }

    switch r.operation {
        case pipeFlush:
            if len(end.peer.data) != 0 {
                return wait
            }

        case pipeRead:
            if len(s.data) == 0 {
                return wait
            }

        case pipeWrite:
            if !s.writablePipe(r.size) {
                return wait
            }
    }

    return rcOK
}
