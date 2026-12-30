package pm

import (
    "net/netip"
    "strings"
)

// virtualHost identifies the local machine without exposing the host name.
// Network and protocol records follow the fixed inet_ntoa buffer,
// rounded up to an ULONG boundary. OS/2 netdb.h uses separate, reusable
// storage for each database and a null-terminated alias vector.
const (
    virtualHost     = "localhost"
    loopbackNetwork = 127 // Class A loopback network number in host order.
    networkEntry    = (addressText + ipv4TextBytes + dwordBytes - 1) &^ (dwordBytes - 1)
    networkAliases  = 4 * dwordBytes
    networkName     = networkAliases + dwordBytes
    protocolEntry   = networkEntry + networkName + len("loopback") + dwordBytes
    protocolAliases = 3 * dwordBytes
    protocolName    = protocolAliases + dwordBytes
    protocolICMP    = 1 // IPPROTO_ICMP
    protocolIP      = 0 // IPPROTO_IP
    hostMissing     = 1 // HOST_NOT_FOUND
    hostTemporary   = 2 // TRY_AGAIN
    hostUnavailable = 3 // NO_RECOVERY
)

// getHostName returns only the virtual machine name, never the host name.
func (m *Machine) getHostName(p params) int {
    const length = len(virtualHost) + 1 // Include the ASCIIZ terminator.

    if int(int32(p[1])) < length {
        return m.socketFailure(soceInvalid)
    }

    if !m.guestBuffer(p[0], length, writeAccess) {
        return m.socketFailure(soceFault)
    }

    m.putText(p[0], virtualHost, length)

    return rcOK
}

// getHostID returns the guest loopback address as a network-order ULONG.
func (m *Machine) getHostID(_ params) int {
    return int(le.Uint32(netip.MustParseAddr("127.0.0.1").AsSlice()))
}

// hostErrnoAddress allocates the original writable TCP32DLL data export.
func (m *Machine) hostErrnoAddress(_ params) int {
    if m.network.hostError == nullPointer {
        m.network.hostError = m.allocatePMBlock(page)
    }

    return m.network.hostError
}

// hostErrno returns the reentrant resolver error for the calling thread.
func (m *Machine) hostErrno(_ params) int {
    return m.socketThread().hostErrno
}

// setHostError updates the per-thread value and the legacy shared cell
// when it has been requested and is still writable.
func (m *Machine) setHostError(code int) {
    m.socketThread().hostErrno = code

    if addr := m.network.hostError; addr != nullPointer && m.guestBuffer(addr, dwordBytes, writeAccess) {
        m.words(addr, code)
    }
}

// getHostByAddr resolves the local hosts entry. The outbound DNS
// capability does not authorize arbitrary reverse lookups.
func (m *Machine) getHostByAddr(p params) int {
    if p[1] != socketIPBytes || p[2] != socketIPv4 || !m.guestBuffer(p[0], socketIPBytes, readAccess) {
        m.setHostError(hostUnavailable)

        return nullPointer
    }

    addr := netip.AddrFrom4([socketIPBytes]byte(m.read(p[0], socketIPBytes)))

    if addr != netip.MustParseAddr("127.0.0.1") {
        m.setHostError(hostMissing)

        return nullPointer
    }

    return m.hostEntry(virtualHost, addr)
}

// getNetByName looks up the virtual networks file by name.
func (m *Machine) getNetByName(p params) int {
    name, ok := m.socketText(p[0])

    if !ok || !strings.EqualFold(name, "loopback") {
        return nullPointer
    }

    return m.getNetByAddr(params{loopbackNetwork, socketIPv4})
}

// getNetByAddr packs a netent with a host-order network number.
func (m *Machine) getNetByAddr(p params) int {
    const name = "loopback"

    if p[0] != loopbackNetwork || p[1] != socketIPv4 {
        return nullPointer
    }

    base := m.socketRecords()

    if base == nullPointer {
        return nullPointer
    }

    entry := base + networkEntry

    m.words(entry, entry + networkName, entry + networkAliases, socketIPv4, loopbackNetwork, nullPointer)
    m.putText(entry + networkName, name, len(name) + 1)

    return entry
}

// getProtoByName accepts case-insensitive names in the virtual protocols file.
func (m *Machine) getProtoByName(p params) int {
    name, ok := m.socketText(p[0])

    if !ok {
        return nullPointer
    }

    for number, canonical := range socketProtocols {
        if strings.EqualFold(name, canonical) {
            return m.getProtoByNumber(params{number})
        }
    }

    return nullPointer
}

// socketProtocols translates the IANA IP protocol numbers used by the guest.
var socketProtocols = map[int]string{
    protocolIP:   "ip",
    protocolICMP: "icmp",
    socketTCP:    "tcp",
    socketUDP:    "udp",
}

// getProtoByNumber packs a protoent without consulting the host database.
func (m *Machine) getProtoByNumber(p params) int {
    name, ok := socketProtocols[p[0]]

    if !ok {
        return nullPointer
    }

    base := m.socketRecords()

    if base == nullPointer {
        return nullPointer
    }

    entry := base + protocolEntry

    m.words(entry, entry + protocolName, entry + protocolAliases, p[0], nullPointer)
    m.putText(entry + protocolName, name, len(name) + 1)

    return entry
}
