package pm

import (
    "context"
    "net"
    "net/netip"
    "time"
)

// socketPollInterval limits polling to a few milliseconds while an import
// is blocked. No timer runs for sockets with no outstanding calls.
const socketPollInterval = 4 * time.Millisecond

// socketTransport is the capability to resolve a name or connect to a
// numeric endpoint. No transport is installed by the loader or browser.
type socketTransport interface {
    lookup(context.Context, string) (netip.Addr, error)
    dial(context.Context, string, netip.AddrPort) (net.Conn, error)
}

// socketState belongs to one virtual process. A descriptor never represents
// a host file handle and error codes and library storage are thread-local.
type socketState struct {
    hostError int // Legacy TCP32DLL h_errno data export, shared by the process.
    transport socketTransport
    sockets   map[int]*guestSocket
    threads   map[int]*socketThread
    pending   map[int]*socketRequest
}

// socketThread owns reusable OS/2 library results for one guest thread.
type socketThread struct {
    selection *socketSelection // Live array select across cooperative scheduler turns.
    hostErrno int              // Thread-local resolver result exposed by tcp_h_errno.
    errno     int
    records   int // Base address of nonoverlapping hostent, servent and address buffers.
}

// socketResult contains only copied data and host resources. A successful
// dial transfers ownership to the machine when the original thread resumes.
type socketResult struct {
    conn net.Conn
    addr netip.Addr
    data []byte
    n    int
    err  error
}

// socketRequest keeps the guest continuation on the emulation goroutine.
// A canceled request can never publish a result to a recycled descriptor.
type socketRequest struct {
    socket *guestSocket
    result <-chan socketResult
    cancel context.CancelFunc
    finish func(socketResult) int
    failed int
}

// socketThread returns private result storage for the running OS/2 thread.
func (m *Machine) socketThread() *socketThread {
    n := &m.network

    if n.threads == nil {
        n.threads = make(map[int]*socketThread)
    }

    if n.threads[m.workerID] == nil {
        n.threads[m.workerID] = &socketThread{}
    }

    return n.threads[m.workerID]
}

// NetworkWaiting reports a suspended main-thread socket call. A native
// console host can resume it with Run after WakeDelay milliseconds.
func (m *Machine) NetworkWaiting() bool {
    return !m.stopped && m.network.waiting(mainThreadID)
}

// waiting checks socket calls that retry on the original guest thread.
func (n *socketState) waiting(tid int) bool {
    t := n.threads[tid]

    return n.pending[tid] != nil || t != nil && t.selection != nil
}

// resumeSocket consumes the saved operation on a retry without repeating
// a write or reading arguments changed by another thread. A false flag
// means the calling thread is entering a new socket operation.
func (m *Machine) resumeSocket() (int, bool) {
    r := m.network.pending[m.workerID]

    if r == nil || !m.atThreadRoot() {
        return rcOK, false
    }

    if r.failed != rcOK {
        delete(m.network.pending, m.workerID)

        return m.socketFailure(r.failed), true
    }

    select {
    case result := <-r.result:
        delete(m.network.pending, m.workerID)
        r.cancel()

        return r.finish(result), true

    default:
        return wait, true
    }
}

// awaitSocket starts one blocking host operation without lending it any
// guest pointers or machine state. Only the original thread runs finish.
// A nested callback has no independent CPU context to park.
func (m *Machine) awaitSocket(
    socket *guestSocket,
    run func(context.Context) socketResult,
    finish func(socketResult) int,
) int {
    if !m.atThreadRoot() {
        return m.socketFailure(soceInterrupted)
    }

    if m.network.pending == nil {
        m.network.pending = make(map[int]*socketRequest)
    }

    ctx, cancel := context.WithCancel(context.Background())
    result := make(chan socketResult)

    m.network.pending[m.workerID] = &socketRequest{
        socket: socket,
        result: result,
        cancel: cancel,
        finish: finish,
    }

    go runSocketOperation(ctx, run, result)

    return wait
}

// runSocketOperation delivers a host result or closes an unclaimed
// connection when the guest exits before accepting it.
func runSocketOperation(ctx context.Context, run func(context.Context) socketResult, out chan<- socketResult) {
    result := run(ctx)

    select {
    case out <- result:

    case <-ctx.Done():
        if result.conn != nil {
            result.conn.Close()
        }
    }
}

// releaseThread cancels any outstanding operation before a TID is retired.
func (n *socketState) releaseThread(id int) {
    if r := n.pending[id]; r != nil {
        r.cancel()
        delete(n.pending, id)
    }

    delete(n.threads, id)
}

// close interrupts all operations and releases every transport endpoint.
func (n *socketState) close() {
    for id := range n.pending {
        n.releaseThread(id)
    }

    for _, s := range n.sockets {
        s.disconnect()
    }

    *n = socketState{}
}
