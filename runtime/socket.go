package pm

import (
    "context"
    "errors"
    "io"
    "net"
    "net/netip"
    "time"
)

// firstSocket starts each process's independent descriptor table. Cap one
// stream transfer at 64 KiB. A datagram must fit in one IPv4 packet with
// both headers. The host bounds stalled requests, including idle reads.
const (
    firstSocket     = 1
    maxSockets      = 64
    socketChunk     = 64 << 10
    ipv4HeaderBytes = 20
    udpHeaderBytes  = 8
    maxDatagram     = wordMask - ipv4HeaderBytes - udpHeaderBytes
    socketTimeout   = 30 * time.Second
    directionSlots  = 1 // Only one operation can own a connection's read or write deadline.
    socketNoFlags   = 0
    socketRaw       = 3 // SOCK_RAW requires a privileged host facility.
)

// guestSocket is owned by the emulator. Each transfer takes a snapshot of
// the connection. Independent channels serialize readers and writers and
// allow a queued operation to stop without waiting for the preceding one.
type guestSocket struct {
    listed                  bool // Membership in the guest library cleanup list.
    nonblocking             bool // FIONBIO on this descriptor.
    readClosed, writeClosed bool
    options                 int // SOL_SOCKET flags.
    connectError            int // SO_ERROR after a nonblocking dial.
    connecting              *pendingConnect
    input                   socketInput
    network                 string
    peer                    netip.AddrPort
    conn                    net.Conn
    readSlot                chan struct{}
    writeSlot               chan struct{}
}

// socketInit initializes no host resources. The virtual TCP/IP library
// remains available for byte order and service lookups in offline sessions.
func (m *Machine) socketInit(_ params) int {
    return rcOK
}

// openSocket reserves a private descriptor. No OS socket is opened until
// connect or the first datagram with an explicit destination.
func (m *Machine) openSocket(p params) int {
    if p[0] != socketIPv4 {
        return m.socketFailure(soceFamily)
    }

    var network string
    var protocol int

    switch p[1] {
        case socketStream:
            network, protocol = "tcp4", socketTCP

        case socketDatagram:
            network, protocol = "udp4", socketUDP

        case socketRaw:
            return m.socketFailure(soceAccess)

        default:
            return m.socketFailure(soceSocketType)
    }

    if p[2] != socketDefault && p[2] != protocol {
        if p[2] == socketUDP || p[2] == socketTCP {
            return m.socketFailure(soceProtocolType)
        }

        return m.socketFailure(soceProtocol)
    }

    if m.network.sockets == nil {
        m.network.sockets = make(map[int]*guestSocket)
    }

    for fd := firstSocket; fd < firstSocket + maxSockets; fd++ {
        if m.network.sockets[fd] == nil {
            m.network.sockets[fd] = &guestSocket{
                listed:    true,
                network:   network,
                readSlot:  make(chan struct{}, directionSlots),
                writeSlot: make(chan struct{}, directionSlots),
            }

            return fd
        }
    }

    return m.socketFailure(soceTooMany)
}

// closeSocket interrupts waiting threads before the descriptor can be
// reused. A canceled dial closes its own unclaimed connection.
func (m *Machine) closeSocket(p params) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    delete(m.network.sockets, p[0])

    for _, r := range m.network.pending {
        if r.socket == s {
            r.failed = soceInterrupted

            r.cancel()
        }
    }

    s.disconnect()

    return rcOK
}

// connectSocket connects a guest stream or selects a datagram peer.
func (m *Machine) connectSocket(p params, legacy bool) int {
    if result, retry := m.resumeSocket(); retry {
        return result
    }

    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    s.pollConnect()

    if s.connecting != nil {
        return m.socketFailure(soceAlready)
    }

    if s.conn != nil {
        return m.socketFailure(soceConnected)
    }

    peer, code := m.readSocketAddress(p[1], p[2], legacy)

    if code != rcOK {
        return m.socketFailure(code)
    }

    return m.dialSocket(s, peer, nil)
}

// dialSocket pins a numeric endpoint for the lifetime of this descriptor.
// An optional payload sends the first UDP datagram on the same connection.
func (m *Machine) dialSocket(s *guestSocket, peer netip.AddrPort, payload []byte) int {
    if peer.Port() == socketNoPort {
        return m.socketFailure(soceDestination)
    }

    transport, network := m.network.transport, s.network

    if transport == nil {
        return m.socketFailure(soceAccess)
    }

    for _, r := range m.network.pending {
        if r.socket == s {
            return m.socketFailure(soceAlready)
        }
    }

    dial := func(ctx context.Context) socketResult {
        conn, err := transport.dial(ctx, network, peer)

        if err != nil {
            return socketResult{err: err}
        }

        result := socketResult{conn: conn}

        if payload != nil {
            result.n, result.err = socketTransfer(ctx, s.writeSlot, conn.SetWriteDeadline, conn.Write, payload)
        }

        return result
    }

    if s.nonblocking && payload == nil {
        ctx, cancel := context.WithCancel(context.Background())
        result := make(chan socketResult)
        s.peer = peer
        s.connectError = rcOK
        s.connecting = &pendingConnect{result, cancel}

        go runSocketOperation(ctx, dial, result)

        return m.socketFailure(soceInProgress)
    }

    finish := func(result socketResult) int {
        if result.err != nil {
            if result.conn != nil {
                result.conn.Close()
            }

            return m.socketFailure(socketCode(result.err))
        }

        s.conn, s.peer = result.conn, peer

        return result.n
    }

    return m.awaitSocket(s, dial, finish)
}

// socketTransfer serializes a single direction while permitting a reader
// and a writer to make progress together. Canceling a worker interrupts its
// own operation without closing a socket still owned by other threads.
// The same timeout covers queueing and I/O.
func socketTransfer(
    ctx context.Context,
    slot chan struct{},
    deadline func(time.Time) error,
    transfer func([]byte) (int, error),
    data []byte,
) (int, error) {
    ctx, cancel := context.WithTimeout(ctx, socketTimeout)

    defer cancel()

    select {
    case slot <- struct{}{}:
        defer func() {
            <-slot
        }()

    case <-ctx.Done():
        return 0, ctx.Err()
    }

    if err := ctx.Err(); err != nil {
        return 0, err
    }

    limit, _ := ctx.Deadline()

    //a peer can close before the last read sets its deadline
    //let the operation distinguish stream EOF from a failed write
    if err := deadline(limit); err != nil && !errors.Is(err, io.ErrClosedPipe) {
        return 0, err
    }

    done := make(chan struct{})
    stop := context.AfterFunc(ctx, func() {
        deadline(time.Now())
        close(done)
    })
    n, err := transfer(data)

    if !stop() {
        <-done
    }

    return n, err
}

// socketSend sends bytes to the current peer only.
func (m *Machine) socketSend(p params) int {
    if result, retry := m.resumeSocket(); retry {
        return result
    }

    return m.sendSocketData(p, netip.AddrPort{})
}

// socketSendTo decodes the optional destination separately from the
// common four send arguments.
func (m *Machine) socketSendTo(p params, legacy bool) int {
    if result, retry := m.resumeSocket(); retry {
        return result
    }

    if p[4] == nullPointer {
        return m.sendSocketData(p, netip.AddrPort{})
    }

    peer, code := m.readSocketAddress(p[4], p[5], legacy)

    if code != rcOK {
        return m.socketFailure(code)
    }

    return m.sendSocketData(p, peer)
}

// sendSocketData copies guest bytes before yielding. Datagram sockets
// support a single remote peer, never a wildcard or implicit listener.
func (m *Machine) sendSocketData(p params, peer netip.AddrPort) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    if p[3] != socketNoFlags {
        return m.socketFailure(soceNotSupported)
    }

    if int32(p[2]) < 0 || s.network == "udp4" && p[2] > maxDatagram {
        return m.socketFailure(soceMessageSize)
    }

    if peer.IsValid() && (s.network != "udp4" || s.conn != nil && peer != s.peer) {
        return m.socketFailure(soceConnected)
    }

    n := min(p[2], socketChunk)

    if n > 0 && !m.guestBuffer(p[1], n, readAccess) {
        return m.socketFailure(soceFault)
    }

    s.pollConnect()

    if s.writeClosed {
        return m.socketFailure(socePipe)
    }

    if s.nonblocking && (s.connecting != nil || len(s.writeSlot) != 0) {
        return m.socketFailure(soceWouldBlock)
    }

    data := m.read(p[1], n)
    conn := s.conn

    if conn == nil {
        if peer.IsValid() {
            return m.dialSocket(s, peer, data)
        }

        return m.socketFailure(soceNotConnected)
    }

    if n == 0 && s.network == "tcp4" {
        return 0
    }

    send := func(ctx context.Context) socketResult {
        count, err := socketTransfer(ctx, s.writeSlot, conn.SetWriteDeadline, conn.Write, data)

        return socketResult{n: count, err: err}
    }
    finish := func(result socketResult) int {
        if result.n == 0 && result.err != nil {
            return m.socketFailure(socketCode(result.err))
        }

        return result.n
    }

    return m.awaitSocket(s, send, finish)
}

// socketReceive reads the next stream fragment or datagram.
func (m *Machine) socketReceive(p params) int {
    p[4], p[5] = nullPointer, nullPointer

    return m.socketReceiveFrom(p, false)
}

// socketReceiveFrom snapshots the request and revalidates every output
// after the wait. Another OS/2 thread can free or protect a buffer while
// data is in flight. A stream EOF is a successful zero-byte read.
func (m *Machine) socketReceiveFrom(p params, legacy bool) int {
    if result, retry := m.resumeSocket(); retry {
        return result
    }

    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    s.pollConnect()

    if s.readClosed {
        return 0
    }

    conn := s.conn

    if conn == nil {
        return m.socketFailure(soceNotConnected)
    }

    if p[3] != socketNoFlags {
        return m.socketFailure(soceNotSupported)
    }

    if int32(p[2]) < 0 {
        return m.socketFailure(soceInvalid)
    }

    count := min(p[2], socketChunk)
    sourceBytes := 0

    if p[4] != nullPointer {
        if !m.guestBuffer(p[5], dwordBytes, readAccess | writeAccess) {
            return m.socketFailure(soceFault)
        }

        sourceBytes = min(int(int32(m.word(p[5]))), socketAddrBytes)

        if sourceBytes < 0 {
            return m.socketFailure(soceInvalid)
        }
    }

    valid := func() bool {
        return (count == 0 || m.guestBuffer(p[1], count, writeAccess)) &&
            (p[4] == nullPointer || m.guestBuffer(p[5], dwordBytes, writeAccess) &&
                (sourceBytes == 0 || m.guestBuffer(p[4], sourceBytes, writeAccess)))
    }

    if !valid() {
        return m.socketFailure(soceFault)
    }

    if count == 0 {
        return 0
    }

    finish := func(result socketResult) int {
        if result.n == 0 && result.err != nil && !errors.Is(result.err, io.EOF) {
            return m.socketFailure(socketCode(result.err))
        }

        if !valid() {
            return m.socketFailure(soceFault)
        }

        m.write(p[1], result.data)

        if p[4] != nullPointer {
            m.write(p[4], socketAddress(s.peer, legacy)[:sourceBytes])
            m.words(p[5], sourceBytes)
        }

        return result.n
    }

    if s.nonblocking {
        if _, ready := s.available(); ready {
            if result, ok := s.takeBuffered(count); ok {
                return finish(result)
            }
        }

        //another worker may have consumed the ready fragment first
        return m.socketFailure(soceWouldBlock)
    }

    read := func(data []byte) (int, error) {
        if result, ok := s.takeBuffered(len(data)); ok {
            return copy(data, result.data), result.err
        }

        return conn.Read(data)
    }
    receive := func(ctx context.Context) socketResult {
        data := make([]byte, count)
        n, err := socketTransfer(ctx, s.readSlot, conn.SetReadDeadline, read, data)

        return socketResult{data: data[:n], n: n, err: err}
    }

    return m.awaitSocket(s, receive, finish)
}
