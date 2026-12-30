package pm

import (
    "maps"
    "slices"
)

// pipeEndOfInfo terminates the packed PIPESEMSTATE records. Each has a
// status byte, a flag byte and two USHORTs. Status codes are NPSS_EOI,
// NPSS_RDATA, NPSS_WSPACE and NPSS_CLOSE.
const (
    pipeEndOfInfo    = 0
    pipeReadReady    = 1
    pipeWriteReady   = 2
    pipePeerClosed   = 3
    pipePresent      = 1 // Internal marker for a condition without a byte count.
    pipeStatusSize   = 3 * wordBytes
    pipeKeyOffset    = wordBytes
    pipeAmountOffset = 2 * wordBytes
)

// pipeWatch stores one endpoint's event association and readiness edges.
type pipeWatch struct {
    event, key int
    ready      int // Bit by NPSS status, cleared when the condition stops.
}

// dosSetNPipeSem associates a named endpoint with a guest event semaphore.
// A null event removes the association without closing the handle.
func (m *Machine) dosSetNPipeSem(p params) int {
    s := m.pipes[p[0]]

    if s == nil || s.named == nil {
        return rcInvalidHandle
    }

    if _, exists := m.events[p[1]]; p[1] != nullHandle && !exists {
        return rcInvalidHandle
    }

    if p[2] > wordMask {
        return rcInvalidParameter
    }

    s.named.watch = pipeWatch{event: p[1], key: p[2]}

    m.postPipeEvents()

    return rcOK
}

// pipeConditions reports the number of bytes immediately transferable in
// each supported direction. A closing pipe can still have buffered input.
func (s *pipe) pipeConditions() [pipePeerClosed + 1]int {
    var state [pipePeerClosed + 1]int

    if s.named.access & openAccessMask != openAccessWriteOnly {
        state[pipeReadReady] = len(s.data)
    }

    if s.named.state == pipeConnected && s.named.peer != nil &&
        s.named.access & openAccessMask != openAccessReadOnly {
        state[pipeWriteReady] = s.pipeSpace()
    }

    if s.named.state == pipeClosing {
        state[pipePeerClosed] = pipePresent
    }

    return state
}

// postPipeEvents wakes waiters only on new readable, writable or closed
// conditions. Resetting an event never consumes a pipe's buffered bytes.
func (m *Machine) postPipeEvents() {
    for _, s := range m.pipes {
        if s == nil || s.named == nil || s.named.owner != m || s.named.watch.event == nullHandle {
            continue
        }

        watch := &s.named.watch
        ready := 0

        for status, size := range s.pipeConditions() {
            if size > 0 {
                ready |= 1 << status
            }
        }

        if ready &^ watch.ready != 0 {
            m.dosPostEventSem(params{watch.event})
        }

        watch.ready = ready
    }
}

// dosQueryNPipeSemState writes the associated records in handle order.
// Count duplicate handles only once and reserve the final EOI record.
func (m *Machine) dosQueryNPipeSemState(p params) int {
    if _, exists := m.events[p[0]]; !exists {
        return rcInvalidHandle
    }

    var data []byte

    seen := make(map[*pipe]bool)

    for _, id := range slices.Sorted(maps.Keys(m.pipes)) {
        s := m.pipes[id]

        if s == nil || s.named == nil || seen[s] || s.named.owner != m || s.named.watch.event != p[0] {
            continue
        }

        seen[s] = true

        for status, size := range s.pipeConditions() {
            if size == 0 {
                continue
            }

            var record [pipeStatusSize]byte

            record[0] = byte(status)

            le.PutUint16(record[pipeKeyOffset:], uint16(s.named.watch.key))

            if status != pipePeerClosed {
                le.PutUint16(record[pipeAmountOffset:], uint16(min(wordMask, size)))
            }

            data = append(data, record[:]...)
        }
    }

    data = append(data, make([]byte, pipeStatusSize)...)

    if len(data) > p[2] {
        return rcBufferOverflow
    }

    if !m.guestBuffer(p[1], len(data), writeAccess) {
        return rcInvalidAddress
    }

    m.write(p[1], data)

    return rcOK
}
