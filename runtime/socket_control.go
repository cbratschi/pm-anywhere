package pm

import "net/netip"

// socketLevel selects the SO_* options from OS/2 Toolkit sys/socket.h.
// File commands follow sys/ioctl.h.
// SO32DLL encodes the command group above the low request byte.
const (
    socketLevel      = 0xffff              // SOL_SOCKET
    socketAccepting  = 0x0002              // SO_ACCEPTCONN
    socketReuse      = 0x0004              // SO_REUSEADDR
    socketKeepAlive  = 0x0008              // SO_KEEPALIVE
    socketSendBuffer = 0x1001              // SO_SNDBUF
    socketReadBuffer = 0x1002              // SO_RCVBUF
    socketLastError  = 0x1007              // SO_ERROR
    socketKind       = 0x1008              // SO_TYPE
    ioNonblocking    = 'f' << byteBits | 126 // FIONBIO
    ioAvailable      = 'f' << byteBits | 127 // FIONREAD
    soceBadOption    = socBaseErr + 42     // SOCENOPROTOOPT
    soceWouldBlock   = socBaseErr + 35     // SOCEWOULDBLOCK
    soceInProgress   = socBaseErr + 36     // SOCEINPROGRESS
    shutRead         = 0                   // Stop receiving.
    shutWrite        = 1                   // Stop sending.
    shutBoth         = 2                   // Disable both directions without releasing the descriptor.
)

// denyInbound enforces the outbound-only capability for bind, listen and
// accept. A guest descriptor never grants access to a host listener.
func (m *Machine) denyInbound(p params) int {
    if m.network.sockets[p[0]] == nil {
        return m.socketFailure(soceNotSocket)
    }

    return m.socketFailure(soceAccess)
}

// addSocketToList marks an existing virtual socket for library cleanup.
// No host descriptor can be imported by its integer value.
func (m *Machine) addSocketToList(p params) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    s.listed = true

    return rcOK
}

// removeSocketFromList detaches the library entry without releasing the
// descriptor. Process teardown still closes all virtual sockets.
func (m *Machine) removeSocketFromList(p params) int {
    s := m.network.sockets[p[0]]

    if s == nil || !s.listed {
        return m.socketFailure(soceNotSocket)
    }

    s.listed = false

    return rcOK
}

// socketName returns the virtual local endpoint in TCPIP32 format.
func (m *Machine) socketName(p params) int {
    return m.endpointName(p, false, false)
}

// legacySocketName uses the original SO32DLL address family layout.
func (m *Machine) legacySocketName(p params) int {
    return m.endpointName(p, false, true)
}

// peerName returns the connected remote endpoint in TCPIP32 format.
func (m *Machine) peerName(p params) int {
    return m.endpointName(p, true, false)
}

// legacyPeerName returns the remote address with a USHORT family.
func (m *Machine) legacyPeerName(p params) int {
    return m.endpointName(p, true, true)
}

// endpointName respects the caller's address capacity. Local addresses and
// ports are private to the host and appear as the guest wildcard endpoint.
func (m *Machine) endpointName(p params, remote, legacy bool) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    addr := netip.AddrPortFrom(netip.IPv4Unspecified(), socketNoPort)

    if remote {
        if s.conn == nil {
            return m.socketFailure(soceNotConnected)
        }

        addr = s.peer
    }

    if !m.guestBuffer(p[2], dwordBytes, dataPermissions) {
        return m.socketFailure(soceFault)
    }

    n := min(int(int32(m.word(p[2]))), socketAddrBytes)

    if n < 0 || n > 0 && !m.guestBuffer(p[1], n, writeAccess) {
        return m.socketFailure(soceFault)
    }

    m.write(p[1], socketAddress(addr, legacy)[:n])
    m.words(p[2], n)

    return rcOK
}

// getSocketOption reads common integer SOL_SOCKET values. Reading SO_ERROR
// consumes the last asynchronous connection error only after validation.
func (m *Machine) getSocketOption(p params) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    if p[1] != socketLevel {
        return m.socketFailure(soceBadOption)
    }

    if !m.guestBuffer(p[4], dwordBytes, dataPermissions) || !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return m.socketFailure(soceFault)
    }

    if int32(m.word(p[4])) < dwordBytes {
        return m.socketFailure(soceInvalid)
    }

    var value int

    switch p[2] {
        case socketKind:
            value = socketStream

            if s.network == "udp4" {
                value = socketDatagram
            }

        case socketLastError:
            s.pollConnect()

            value, s.connectError = s.connectError, rcOK

        case socketReadBuffer, socketSendBuffer:
            value = socketChunk

        case socketAccepting, socketReuse, socketKeepAlive:
            value = s.options & p[2]

        default:
            return m.socketFailure(soceBadOption)
    }

    m.words(p[3], value)
    m.words(p[4], dwordBytes)

    return rcOK
}

// setSocketOption applies supported flags to the virtual endpoint. The
// caller cannot change host binding policy or request unbounded buffers.
func (m *Machine) setSocketOption(p params) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    if p[1] != socketLevel || p[2] != socketReuse && p[2] != socketKeepAlive {
        return m.socketFailure(soceBadOption)
    }

    if int32(p[4]) < dwordBytes || !m.guestBuffer(p[3], dwordBytes, readAccess) {
        return m.socketFailure(soceFault)
    }

    enabled := m.word(p[3]) != 0

    if p[2] == socketKeepAlive && s.conn != nil {
        if tcp, ok := s.conn.(interface{ SetKeepAlive(bool) error }); ok {
            if err := tcp.SetKeepAlive(enabled); err != nil {
                return m.socketFailure(socketCode(err))
            }
        }
    }

    s.options &^= p[2]

    if enabled {
        s.options |= p[2]
    }

    return rcOK
}

// socketIOCtl accepts only the documented guest commands. No host ioctl
// number or pointer crosses the process boundary.
func (m *Machine) socketIOCtl(p params) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    switch p[1] {
        case ioNonblocking:
            if !m.guestBuffer(p[2], dwordBytes, readAccess) {
                return m.socketFailure(soceFault)
            }

            s.nonblocking = m.word(p[2]) != 0

        case ioAvailable:
            if !m.guestBuffer(p[2], dwordBytes, writeAccess) {
                return m.socketFailure(soceFault)
            }

            n, _ := s.available()

            m.words(p[2], n)

        default:
            return m.socketFailure(soceNotSupported)
    }

    return rcOK
}

// shutdownSocket ends one or both directions of a connected guest socket.
// Keep its handle until soclose so the caller can still query it.
func (m *Machine) shutdownSocket(p params) int {
    s := m.network.sockets[p[0]]

    if s == nil {
        return m.socketFailure(soceNotSocket)
    }

    if s.conn == nil {
        return m.socketFailure(soceNotConnected)
    }

    if p[1] < shutRead || p[1] > shutBoth {
        return m.socketFailure(soceInvalid)
    }

    if p[1] != shutWrite && !s.readClosed {
        s.readClosed = true

        if reader, ok := s.conn.(interface{ CloseRead() error }); ok {
            reader.CloseRead()
        }
    }

    if p[1] != shutRead && !s.writeClosed {
        s.writeClosed = true

        if writer, ok := s.conn.(interface{ CloseWrite() error }); ok {
            writer.CloseWrite()
        }
    }

    if s.readClosed && s.writeClosed {
        s.conn.Close()
    }

    return rcOK
}
