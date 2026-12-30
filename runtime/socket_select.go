package pm

import (
    "context"
    "errors"
    "io"
    "net"
    "sync"
    "time"
)

// pendingConnect holds the sole outstanding nonblocking connect for a
// descriptor. The machine takes ownership of a successful dial on polling.
type pendingConnect struct {
    result <-chan socketResult
    cancel context.CancelFunc
}

// pollConnect publishes an asynchronous connection only on the owning
// machine. SO_ERROR and select can both observe a refused connection.
func (s *guestSocket) pollConnect() {
    if s.connecting == nil {
        return
    }

    select {
    case result := <-s.connecting.result:
        s.connecting.cancel()

        s.connecting = nil
        s.conn = result.conn
        s.connectError = socketCode(result.err)

    default:
    }
}

// disconnect cancels a pending dial and releases any established connection.
func (s *guestSocket) disconnect() {
    if s.connecting != nil {
        s.connecting.cancel()
    }

    if s.conn != nil {
        s.conn.Close()
    }
}

// socketInput buffers at most one read for readiness queries. The read
// slot serializes connection reads and the lock protects observations by
// the guest thread while a background read fills the buffer.
type socketInput struct {
    mu      sync.Mutex
    polling bool
    data    []byte
    err     error
}

// available starts at most one bounded read ahead. EOF also counts as
// readable. A probe never consumes guest data or blocks the machine.
func (s *guestSocket) available() (int, bool) {
    if s.readClosed {
        return 0, true
    }

    if s.conn == nil {
        return 0, false
    }

    input := &s.input

    input.mu.Lock()

    defer input.mu.Unlock()

    if input.data != nil || input.err != nil {
        return len(input.data), true
    }

    if !input.polling {
        input.polling = true

        go s.readAhead(s.conn)
    }

    return 0, false
}

// readAhead retains one complete datagram or a bounded stream chunk.
// The slot remains held until bytes are visible to the next receiver.
func (s *guestSocket) readAhead(conn net.Conn) {
    store := func(data []byte) (int, error) {
        n, err := conn.Read(data)

        s.input.mu.Lock()

        if !errors.Is(err, context.DeadlineExceeded) && socketCode(err) != soceTimedOut {
            s.input.data, s.input.err = data[:n], err
        }

        s.input.mu.Unlock()

        return n, err
    }

    socketTransfer(context.Background(), s.readSlot, conn.SetReadDeadline, store, make([]byte, socketChunk))
    s.input.mu.Lock()

    s.input.polling = false

    s.input.mu.Unlock()
}

// takeBuffered transfers a fragment of the most recent readiness probe.
// The reader allocates fresh storage for each probe. A short datagram
// read discards the rest of that packet, while TCP retains the remainder.
func (s *guestSocket) takeBuffered(limit int) (socketResult, bool) {
    input := &s.input

    input.mu.Lock()

    defer input.mu.Unlock()

    if input.data == nil && input.err == nil {
        return socketResult{}, false
    }

    n := min(len(input.data), limit)
    result := socketResult{n: n, data: input.data[:n]}

    if n == len(input.data) || s.network == "udp4" {
        result.err = input.err
        input.data = nil

        if !errors.Is(result.err, io.EOF) {
            input.err = nil
        }
    } else {
        input.data = input.data[n:]
    }

    return result, true
}

// socketSelection snapshots a guest's three consecutive arrays. Identity
// checks prevent a recycled descriptor from satisfying an earlier wait.
type socketSelection struct {
    address, reads, writes int
    until                  time.Time
    handles                []int
    sockets                []*guestSocket
}

// arraySelect implements SO32DLL select and TCPIP32 os2_select. Replace
// unready descriptors by -1 only when the call completes. A negative one
// millisecond timeout requests an indefinite wait.
func (m *Machine) arraySelect(p params) int {
    const (
        selectInfinite = -1 // OS/2 select has a signed LONG timeout.
        notSelected    = -1 // Unready entry in the original descriptor array.
    )

    t := m.socketThread()
    selection := t.selection
    t.selection = nil

    if selection == nil {
        total := 0

        for _, count := range p[1:4] {
            if count < 0 || count > maxSockets {
                return m.socketFailure(soceInvalid)
            }

            total += count
        }

        timeout := int32(p[4])

        if timeout < selectInfinite {
            return m.socketFailure(soceInvalid)
        }

        if total > 0 && !m.guestBuffer(p[0], total * dwordBytes, dataPermissions) {
            return m.socketFailure(soceFault)
        }

        selection = &socketSelection{address: p[0], reads: p[1], writes: p[2]}

        if timeout != selectInfinite {
            selection.until = time.Now().Add(time.Duration(timeout) * time.Millisecond)
        }

        for i := range total {
            fd := m.word(p[0] + i * dwordBytes)
            selection.handles = append(selection.handles, fd)
            selection.sockets = append(selection.sockets, m.network.sockets[fd])
        }
    }

    results := make([]int, len(selection.handles))
    count := 0

    for i, fd := range selection.handles {
        s := m.network.sockets[fd]

        if s == nil || s != selection.sockets[i] {
            return m.socketFailure(soceNotSocket)
        }

        s.pollConnect()

        var ready bool

        switch {
            case i < selection.reads:
                _, ready = s.available()

            case i < selection.reads + selection.writes:
                ready = s.conn != nil && !s.writeClosed && len(s.writeSlot) == 0 || s.connectError != rcOK

            default:
                ready = s.connectError != rcOK
        }

        results[i] = notSelected

        if ready {
            results[i] = fd

            count++
        }
    }

    if count == 0 && (selection.until.IsZero() || time.Now().Before(selection.until)) {
        if !m.atThreadRoot() {
            return m.socketFailure(soceInterrupted)
        }

        t.selection = selection

        return wait
    }

    if len(results) > 0 {
        if !m.guestBuffer(selection.address, len(results) * dwordBytes, writeAccess) {
            return m.socketFailure(soceFault)
        }

        m.words(selection.address, results...)
    }

    return count
}
