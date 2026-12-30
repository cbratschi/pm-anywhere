package pm

import (
    "encoding/binary"
    "math/bits"
    "net/netip"
)

// registerSockets maps the IBM OS/2 Toolkit's flat socket and network
// database imports. SO32DLL and TCP32DLL use the older sockaddr layout.
func (c exportCatalog) registerSockets() {
    tcp := c.module("TCPIP32")
    old := c.module("SO32DLL")
    db := c.module("TCP32DLL")

    tcp.add(3, "connect", (*Machine).connect)
    tcp.add(5, "getpeername", (*Machine).peerName)
    tcp.add(6, "getsockname", (*Machine).socketName)
    tcp.add(11, "recvfrom", (*Machine).recvfrom)
    tcp.add(12, "os2_select", (*Machine).arraySelect)
    tcp.add(14, "sendto", (*Machine).sendto)
    old.add(3, "connect", (*Machine).legacyConnect)
    old.add(5, "getpeername", (*Machine).legacyPeerName)
    old.add(6, "getsockname", (*Machine).legacySocketName)
    old.add(11, "recvfrom", (*Machine).legacyRecvFrom)
    old.add(12, "select", (*Machine).arraySelect)
    old.add(14, "sendto", (*Machine).legacySendTo)

    for _, mod := range []exportModule{tcp, old} {
        mod.add(1, "accept", (*Machine).denyInbound)
        mod.add(2, "bind", (*Machine).denyInbound)
        mod.add(4, "gethostid", (*Machine).getHostID)
        mod.add(7, "getsockopt", (*Machine).getSocketOption)
        mod.add(8, "ioctl", (*Machine).socketIOCtl)
        mod.add(9, "listen", (*Machine).denyInbound)
        mod.add(10, "recv", (*Machine).socketReceive)
        mod.add(13, "send", (*Machine).socketSend)
        mod.add(15, "setsockopt", (*Machine).setSocketOption)
        mod.add(16, "socket", (*Machine).openSocket)
        mod.add(17, "soclose", (*Machine).closeSocket)
        mod.add(20, "sock_errno", (*Machine).socketErrno)
        mod.add(25, "shutdown", (*Machine).shutdownSocket)
        mod.add(26, "sock_init", (*Machine).socketInit)
        mod.add(27, "addsockettolist", (*Machine).addSocketToList)
        mod.add(28, "removesocketfromlist", (*Machine).removeSocketFromList)
        mod.add(30, "psock_errno", (*Machine).printSocketError)
    }

    tcp.add(105, "inet_addr", (*Machine).inetAddr, fullWordResult)
    tcp.add(110, "inet_ntoa", (*Machine).inetNtoa)
    tcp.add(111, "gethostbyname", (*Machine).getHostByName)
    tcp.add(112, "gethostbyaddr", (*Machine).getHostByAddr)
    tcp.add(113, "getnetbyname", (*Machine).getNetByName)
    tcp.add(114, "getnetbyaddr", (*Machine).getNetByAddr)
    tcp.add(121, "getprotobyname", (*Machine).getProtoByName)
    tcp.add(122, "getprotobynumber", (*Machine).getProtoByNumber)
    tcp.add(123, "getservbyport", (*Machine).getServByPort)
    tcp.add(124, "getservbyname", (*Machine).getServByName)
    tcp.add(144, "gethostname", (*Machine).getHostName)
    tcp.add(151, "tcp_h_errno1", (*Machine).hostErrno)
    tcp.add(203, "htonl", (*Machine).swapNetworkLong, fullWordResult)
    tcp.add(204, "ntohl", (*Machine).swapNetworkLong, fullWordResult)
    tcp.add(205, "htons", (*Machine).swapNetworkShort)
    tcp.add(206, "ntohs", (*Machine).swapNetworkShort)

    db.add(3, "lswap", (*Machine).swapNetworkLong, fullWordResult)
    db.add(4, "bswap", (*Machine).swapNetworkShort)
    db.add(5, "inet_addr", (*Machine).inetAddr, fullWordResult)
    db.add(10, "inet_ntoa", (*Machine).inetNtoa)
    db.add(11, "gethostbyname", (*Machine).getHostByName)
    db.add(12, "gethostbyaddr", (*Machine).getHostByAddr)
    db.add(13, "getnetbyname", (*Machine).getNetByName)
    db.add(14, "getnetbyaddr", (*Machine).getNetByAddr)
    db.add(21, "getprotobyname", (*Machine).getProtoByName)
    db.add(22, "getprotobynumber", (*Machine).getProtoByNumber)
    db.add(23, "getservbyport", (*Machine).getServByPort)
    db.add(24, "getservbyname", (*Machine).getServByName)
    db.add(42, "h_errno", (*Machine).hostErrnoAddress, exportedData)
    db.add(44, "gethostname", (*Machine).getHostName)
    db.add(51, "tcp_h_errno", (*Machine).hostErrno)
}

// connect decodes the TCPIP32 sin_len and sin_family bytes.
func (m *Machine) connect(p params) int {
    return m.connectSocket(p, false)
}

// legacyConnect selects the SO32DLL USHORT address family.
func (m *Machine) legacyConnect(p params) int {
    return m.connectSocket(p, true)
}

// sendto reads the optional TCPIP32 destination.
func (m *Machine) sendto(p params) int {
    return m.socketSendTo(p, false)
}

// legacySendTo reads the optional SO32DLL destination.
func (m *Machine) legacySendTo(p params) int {
    return m.socketSendTo(p, true)
}

// recvfrom returns the TCPIP32 source address if requested.
func (m *Machine) recvfrom(p params) int {
    return m.socketReceiveFrom(p, false)
}

// legacyRecvFrom returns the SO32DLL source address if requested.
func (m *Machine) legacyRecvFrom(p params) int {
    return m.socketReceiveFrom(p, true)
}

// socketIPv4 identifies the OS/2 sockaddr_in family. A network-order port
// and address precede eight reserved bytes. The newer stack splits the
// family word into sin_len and sin_family. IBM clients can omit sin_len.
const (
    socketIPv4       = 2  // AF_INET
    socketStream     = 1  // SOCK_STREAM
    socketDatagram   = 2  // SOCK_DGRAM
    socketDefault    = 0  // Choose the transport from the socket type.
    socketTCP        = 6  // IPPROTO_TCP
    socketUDP        = 17 // IPPROTO_UDP
    socketAddrBytes  = 16
    socketFamilyByte = 1
    socketPortOffset = wordBytes
    socketIPOffset   = socketPortOffset + wordBytes
    socketIPBytes    = dwordBytes
    socketNoPort     = 0 // No remote service.
)

// swapNetworkShort reverses a guest USHORT, ignoring argument padding.
func (m *Machine) swapNetworkShort(p params) int {
    return int(bits.ReverseBytes16(uint16(p[0])))
}

// swapNetworkLong reverses a guest ULONG in either direction.
func (m *Machine) swapNetworkLong(p params) int {
    return int(bits.ReverseBytes32(uint32(p[0])))
}

// readSocketAddress checks the full caller-supplied IPv4 record before
// decoding its port and address. It returns an OS/2 socket error on failure.
func (m *Machine) readSocketAddress(address, size int, legacy bool) (netip.AddrPort, int) {
    if int32(size) < socketAddrBytes {
        return netip.AddrPort{}, soceInvalid
    }

    if !m.guestBuffer(address, socketAddrBytes, readAccess) {
        return netip.AddrPort{}, soceFault
    }

    data := m.read(address, socketAddrBytes)
    family := int(data[socketFamilyByte])

    if legacy {
        family = int(le.Uint16(data))
    }

    if family != socketIPv4 {
        return netip.AddrPort{}, soceFamily
    }

    port := binary.BigEndian.Uint16(data[socketPortOffset:])
    addr := netip.AddrFrom4([socketIPBytes]byte(data[socketIPOffset:]))

    return netip.AddrPortFrom(addr, port), rcOK
}

// socketAddress builds an IPv4 result using the caller's version of
// sockaddr_in. Padding bytes are zero even for short guest buffers.
func socketAddress(peer netip.AddrPort, legacy bool) []byte {
    data := make([]byte, socketAddrBytes)

    if legacy {
        le.PutUint16(data, socketIPv4)
    } else {
        data[0], data[socketFamilyByte] = socketAddrBytes, socketIPv4
    }

    binary.BigEndian.PutUint16(data[socketPortOffset:], peer.Port())
    copy(data[socketIPOffset:], peer.Addr().AsSlice())

    return data
}
