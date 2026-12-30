package pm

import (
    "bytes"
    "context"
    "math/bits"
    "net/netip"
    "strings"
)

// hostEntryBytes covers the five ULONGs of a hostent in the OS/2 Toolkit's
// 32-bit netdb.h. A servent has four. Each thread gets one guest page for
// independent host, service and inet_ntoa results.
const (
    hostEntryBytes  = 5 * dwordBytes
    hostAliases     = hostEntryBytes
    hostList        = hostAliases + dwordBytes // Empty, NULL-terminated alias list.
    hostAddress     = hostList + 2 * dwordBytes  // One address pointer and a NULL.
    hostName        = hostAddress + socketIPBytes
    serviceEntry    = hostName + maxGuestText
    serviceAliases  = serviceEntry + 4 * dwordBytes
    serviceName     = serviceAliases + dwordBytes
    serviceProtocol = serviceName + maxGuestText
    addressText     = serviceProtocol + maxGuestText
    ipv4TextBytes   = len("255.255.255.255") + 1 // Include the ASCIIZ terminator.
    inetNone        = -1                         // INADDR_NONE in the signed API return slot.
)

// socketText reads an ASCIIZ argument one mapped page at a time. Unlike
// the general LX string reader, a bad pointer reports a socket error.
func (m *Machine) socketText(address int) (string, bool) {
    var data []byte

    for len(data) < maxGuestText {
        n := min(page - address % page, maxGuestText - len(data))

        if !m.guestBuffer(address, n, readAccess) {
            break
        }

        chunk := m.read(address, n)

        if end := bytes.IndexByte(chunk, stringTerminator); end >= 0 {
            return decode(append(data, chunk[:end]...)), true
        }

        data = append(data, chunk...)
        address += n
    }

    m.socketFailure(soceFault)

    return "", false
}

// socketRecords returns writable OS/2 library storage or a null pointer
// if a previous allocation lost write access or the heap is exhausted.
func (m *Machine) socketRecords() int {
    thread := m.socketThread()

    if thread.records == nullPointer {
        thread.records = m.allocatePMBlock(page)

        if thread.records == nullPointer {
            m.socketFailure(soceNoBuffers)

            return nullPointer
        }
    }

    if !m.guestBuffer(thread.records, page, writeAccess) {
        m.socketFailure(soceFault)

        return nullPointer
    }

    return thread.records
}

// inetAddr returns dotted IPv4 bytes exactly as they appear in an in_addr.
func (m *Machine) inetAddr(p params) int {
    name, ok := m.socketText(p[0])

    if !ok {
        return inetNone
    }

    addr, err := netip.ParseAddr(name)

    if err != nil || !addr.Is4() {
        return inetNone
    }

    return int(le.Uint32(addr.AsSlice()))
}

// inetNtoa converts an in_addr passed by value into a thread-local string.
func (m *Machine) inetNtoa(p params) int {
    base := m.socketRecords()

    if base == nullPointer {
        return nullPointer
    }

    var data [socketIPBytes]byte

    le.PutUint32(data[:], uint32(p[0]))
    m.putText(base + addressText, netip.AddrFrom4(data).String(), ipv4TextBytes)

    return base + addressText
}

// getHostByName handles numeric IPv4 locally and delegates DNS to the
// selected transport. Lookup failures return NULL, never a descriptor error.
func (m *Machine) getHostByName(p params) int {
    if result, retry := m.resumeSocket(); retry {
        return result
    }

    name, ok := m.socketText(p[0])

    if !ok {
        return nullPointer
    }

    if strings.EqualFold(name, virtualHost) {
        return m.hostEntry(virtualHost, netip.MustParseAddr("127.0.0.1"))
    }

    if addr, err := netip.ParseAddr(name); err == nil && addr.Is4() {
        return m.hostEntry(name, addr)
    }

    transport := m.network.transport

    if transport == nil {
        m.setHostError(hostUnavailable)
        m.socketFailure(soceAccess)

        return nullPointer
    }

    if !m.atThreadRoot() {
        m.socketFailure(soceInterrupted)

        return nullPointer
    }

    lookup := func(ctx context.Context) socketResult {
        addr, err := transport.lookup(ctx, name)

        return socketResult{addr: addr, err: err}
    }
    finish := func(result socketResult) int {
        if result.err != nil {
            code := hostMissing

            if socketCode(result.err) == soceTimedOut {
                code = hostTemporary
            }

            m.setHostError(code)
            m.socketFailure(socketCode(result.err))

            return nullPointer
        }

        return m.hostEntry(name, result.addr)
    }

    return m.awaitSocket(nil, lookup, finish)
}

// hostEntry packs a flat hostent, its two pointer lists and an IPv4 address.
func (m *Machine) hostEntry(name string, addr netip.Addr) int {
    base := m.socketRecords()

    if base == nullPointer {
        return nullPointer
    }

    m.setHostError(rcOK)
    m.words(base, base + hostName, base + hostAliases, socketIPv4, socketIPBytes, base + hostList)
    m.words(base + hostAliases, nullPointer, base + hostAddress, nullPointer)
    m.write(base + hostAddress, addr.AsSlice())
    m.putText(base + hostName, name, maxGuestText)

    return base
}

// socketService is an entry in the guest service database. Ports are in
// host order until a lookup encodes the OS/2 servent.
type socketService struct {
    name     string
    port     uint16
    protocol string
}

// socketServices lists common IANA services without consulting host files.
// TCP comes first for names with both transports and no requested protocol.
var socketServices = []socketService{
    {"echo", 7, "tcp"},
    {"echo", 7, "udp"},
    {"daytime", 13, "tcp"},
    {"daytime", 13, "udp"},
    {"ftp", 21, "tcp"},
    {"telnet", 23, "tcp"},
    {"smtp", 25, "tcp"},
    {"time", 37, "tcp"},
    {"time", 37, "udp"},
    {"domain", 53, "tcp"},
    {"domain", 53, "udp"},
    {"http", 80, "tcp"},
    {"pop3", 110, "tcp"},
    {"nntp", 119, "tcp"},
    {"ntp", 123, "udp"},
    {"imap", 143, "tcp"},
    {"https", 443, "tcp"},
}

// getServByName looks up a service by its ASCIIZ name and optional protocol.
func (m *Machine) getServByName(p params) int {
    name, ok := m.socketText(p[0])

    if !ok || name == "" {
        return nullPointer
    }

    return m.serviceEntry(name, socketNoPort, p[1])
}

// getServByPort expects the caller's port in network order.
func (m *Machine) getServByPort(p params) int {
    return m.serviceEntry("", bits.ReverseBytes16(uint16(p[0])), p[1])
}

// serviceEntry packs a matching 32-bit servent or returns NULL.
func (m *Machine) serviceEntry(name string, port uint16, protocol int) int {
    var proto string

    if protocol != nullPointer {
        value, ok := m.socketText(protocol)

        if !ok {
            return nullPointer
        }

        proto = value
    }

    for _, service := range socketServices {
        if protocol != nullPointer && !strings.EqualFold(proto, service.protocol) {
            continue
        }

        if name != "" && !strings.EqualFold(name, service.name) ||
            name == "" && port != service.port {
            continue
        }

        base := m.socketRecords()

        if base == nullPointer {
            return nullPointer
        }

        m.words(
            base + serviceEntry,
            base + serviceName,
            base + serviceAliases,
            int(bits.ReverseBytes16(service.port)),
            base + serviceProtocol,
            nullPointer,
        )
        m.putText(base + serviceName, service.name, maxGuestText)
        m.putText(base + serviceProtocol, service.protocol, maxGuestText)

        return base + serviceEntry
    }

    return nullPointer
}
