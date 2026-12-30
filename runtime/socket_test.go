package pm

import (
    "context"
    "io"
    "net"
    "net/netip"
    "os"
    "strings"
    "testing"
    "time"
)

// socketTestTimeout bounds a stalled guest or peer without contacting a
// real name server. The fixture address belongs to TEST-NET-1.
const (
    socketTestTimeout  = 5 * time.Second
    socketTestIP       = "192.0.2.19"
    socketTestHost     = "echo.test"
    echoPort           = 7 // RFC 862.
    peerResultCapacity = 1 // A peer can report its single result before the guest resumes.
)

// socketPeer provides one private in-memory connection per matching dial.
// The deadline also terminates a fixture if the guest exits prematurely.
type socketPeer struct {
    name    string
    network string
    port    uint16
    serve   func(net.Conn)
}

// lookup restricts a test to its explicit host name.
func (p socketPeer) lookup(_ context.Context, name string) (netip.Addr, error) {
    if name != p.name {
        return netip.Addr{}, os.ErrPermission
    }

    return netip.MustParseAddr(socketTestIP), nil
}

// dial connects only the expected protocol and endpoint to the fixture.
func (p socketPeer) dial(_ context.Context, network string, peer netip.AddrPort) (net.Conn, error) {
    if p.network != network || peer != netip.AddrPortFrom(netip.MustParseAddr(socketTestIP), p.port) {
        return nil, os.ErrPermission
    }

    client, server := net.Pipe()

    server.SetDeadline(time.Now().Add(socketTestTimeout))

    go func() {
        defer server.Close()

        p.serve(server)
    }()

    return client, nil
}

// socketOrdinal resumes one suspended 32-bit import at a time.
func socketOrdinal(t *testing.T, m *Machine, key string, args ...int) int {
    t.Helper()

    limit := time.Now().Add(socketTestTimeout)

    for {
        code := callOrdinal(t, m, key, args...)

        if code != wait {
            return code
        }

        if time.Now().After(limit) {
            t.Fatal("blocked in", key)
        }

        time.Sleep(socketPollInterval)
    }
}

// TestSocketDatabase verifies published guest layouts independently of
// the Go offsets, including reuse after a guest frees library storage.
func TestSocketDatabase(t *testing.T) {
    const (
        service         = rasterPage
        protocol        = service + len("http\x00")
        number          = protocol + dwordBytes
        httpNetworkPort = 0x5000     // Port 80 as a little-endian network-order USHORT.
        hostOrderIP     = 0xc0000213 // Dotted 192.0.2.19.
        networkOrderIP  = 0x130200c0
        typeOffset      = 2 * dwordBytes // After h_name and h_aliases in netdb.h.
        sizeOffset      = typeOffset + dwordBytes
        listOffset      = sizeOffset + dwordBytes
        portOffset      = 2 * dwordBytes // After s_name and s_aliases.
        protoOffset     = portOffset + dwordBytes
    )

    m := newAPIMachine(t)

    m.write(service, []byte("http\x00"))
    m.write(protocol, []byte("TCP\x00"))
    m.write(number, []byte(socketTestIP + "\x00"))

    const httpPort = 80 // Independent of the guest service catalog.

    if callOrdinal(t, m, "TCPIP32.105", number) != networkOrderIP ||
        uint32(callOrdinal(t, m, "TCP32DLL.3", networkOrderIP)) != hostOrderIP ||
        callOrdinal(t, m, "TCPIP32.206", httpNetworkPort) != httpPort {
        t.Fatal("incorrect IPv4 conversion")
    }

    host := callOrdinal(t, m, "TCP32DLL.11", number)
    entry := callOrdinal(t, m, "TCPIP32.124", service, protocol)
    text := callOrdinal(t, m, "TCPIP32.110", networkOrderIP)

    if host == nullPointer || entry == nullPointer || text == nullPointer ||
        m.text(m.word(host)) != socketTestIP || m.word(host + typeOffset) != socketIPv4 ||
        m.word(host + sizeOffset) != socketIPBytes || m.text(text) != socketTestIP {
        t.Fatal("incorrect hostent or inet_ntoa buffer")
    }

    list := m.word(host + listOffset)

    if m.word(m.word(list)) != networkOrderIP || m.word(list + dwordBytes) != nullPointer ||
        m.text(m.word(entry)) != "http" || m.word(entry + portOffset) != httpNetworkPort ||
        m.text(m.word(entry + protoOffset)) != "tcp" ||
        callOrdinal(t, m, "TCP32DLL.23", httpNetworkPort, nullPointer) != entry {
        t.Fatal("incorrect address list or servent")
    }

    if m.freePages(host) != rcOK || m.socketThread().records != nullPointer ||
        m.text(callOrdinal(t, m, "TCP32DLL.10", networkOrderIP)) != socketTestIP {
        t.Fatal("reused invalid library storage")
    }

    end := rasterPage + page - 1

    m.write(end, []byte{'x'})

    if callOrdinal(t, m, "TCPIP32.111", end) != nullPointer ||
        callOrdinal(t, m, "SO32DLL.20") != soceFault {
        t.Fatal("unterminated guest name accepted")
    }
}

// TestSocketModules loads the virtual libraries dynamically. Each named
// export must reuse the ordinal trap without enabling the host transport.
func TestSocketModules(t *testing.T) {
    const (
        load          = "DOSCALLS.318" // DosLoadModule.
        query         = "DOSCALLS.321" // DosQueryProcAddr.
        noErrorBuffer = 0              // No module error text requested.
        name          = rasterPage
        nameBytes     = 32 // Space for a module or export name.
        handle        = name + nameBytes
        output        = handle + dwordBytes
    )

    m := newAPIMachine(t)
    cases := []struct {
        library string
        symbol  string
        ordinal int
    }{{
        library: "tcpip32.dll",
        symbol:  "gethostbyname",
        ordinal: 111,
    }, {
        library: "SO32DLL",
        symbol:  "socket",
        ordinal: 16,
    }, {
        library: "TCP32DLL",
        symbol:  "inet_addr",
        ordinal: 5,
    }}

    for _, test := range cases {
        m.putText(name, test.library, nameBytes)

        if callOrdinal(t, m, load, nullPointer, noErrorBuffer, name, handle) != rcOK {
            t.Fatal("could not load", test.library)
        }

        module := m.word(handle)

        m.putText(name, test.symbol, nameBytes)

        if callOrdinal(t, m, query, module, lookupByName, name, output) != rcOK {
            t.Fatal("could not resolve", test.symbol)
        }

        address := m.word(output)

        m.words(output, nullPointer)

        if callOrdinal(t, m, query, module, test.ordinal, nullPointer, output) != rcOK ||
            address == nullPointer || address != m.word(output) || m.network.transport != nil {
            t.Fatalf("unexpected binding for %s.%d", test.library, test.ordinal)
        }
    }
}

// TestSocketOffline verifies that even a correctly formed public request
// cannot resolve a name or start a connection without an explicit grant.
func TestSocketOffline(t *testing.T) {
    m := newAPIMachine(t)

    t.Cleanup(m.network.close)
    m.write(rasterPage, []byte("example.com\x00"))

    if callOrdinal(t, m, "TCPIP32.111", rasterPage) != nullPointer ||
        callOrdinal(t, m, "TCPIP32.20") != soceAccess {
        t.Fatal("offline lookup allowed")
    }

    fd := callOrdinal(t, m, "SO32DLL.16", socketIPv4, socketStream, socketDefault)

    m.write(rasterPage, socketAddress(netip.MustParseAddrPort("93.184.216.34:80"), true))

    if fd < firstSocket || callOrdinal(t, m, "SO32DLL.3", fd, rasterPage, socketAddrBytes) != socketError ||
        callOrdinal(t, m, "SO32DLL.20") != soceAccess || m.NetworkWaiting() {
        t.Fatal("offline connection allowed")
    }

    if callOrdinal(t, m, "TCPIP32.16", socketIPv4, socketRaw, socketDefault) != socketError ||
        callOrdinal(t, m, "TCPIP32.20") != soceAccess {
        t.Fatal("raw socket allowed")
    }

    if callOrdinal(t, m, "SO32DLL.17", fd) != rcOK ||
        callOrdinal(t, m, "SO32DLL.17", fd) != socketError || m.socketErrno(params{}) != soceNotSocket {
        t.Fatal("incorrect descriptor lifetime")
    }
}

// TestSocketEchoClient runs the two original IBM Toolkit clients. Their
// UDP paths exercise connected send/recv and unconnected sendto/recvfrom.
func TestSocketEchoClient(t *testing.T) {
    useTestEngine(t)

    t.Run("ECHOCLNT", func(t *testing.T) {
        testEchoClient(t, "ECHOCLNT.EXE", "PMANYWHERE_TEST_ECHOCLNT")
    })
    t.Run("ECHOC1ST", func(t *testing.T) {
        testEchoClient(t, "ECHOC1ST.EXE", "PMANYWHERE_TEST_ECHOC1ST")
    })
}

// testEchoClient supplies one line to each protocol and verifies both
// the peer's bytes and the output flushed by the guest C runtime at EOF.
func testEchoClient(t *testing.T, name, variable string) {
    t.Helper()

    path := os.Getenv(variable)

    if path == "" {
        t.Skipf("set %s to the IBM Toolkit %s", variable, name)
    }

    exe, err := os.ReadFile(path)

    if err != nil {
        t.Fatal(err)
    }

    for _, protocol := range []string{"tcp", "udp"} {
        t.Run(protocol, func(t *testing.T) {
            testEchoProtocol(t, name, exe, protocol)
        })
    }
}

// testEchoProtocol runs one original client over an isolated stream or
// datagram peer and checks its exit status and complete response.
func testEchoProtocol(t *testing.T, name string, exe []byte, protocol string) {
    t.Helper()

    const (
        input   = "PM Anywhere"
        stdin   = 0 // Redirected OS/2 standard input handle.
        eofExit = 1 // The toolkit sample treats any gets() EOF as failure.
    )

    m, err := New(name, exe, protocol + " " + socketTestHost)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    echoed := make(chan string, peerResultCapacity)
    serve := func(conn net.Conn) {
        data := make([]byte, len(input))

        if _, err := io.ReadFull(conn, data); err == nil {
            if _, err := conn.Write(data); err == nil {
                echoed <- string(data)
            }
        }
    }

    m.pipeTable()[stdin] = &pipe{name: "anonymous", data: []byte(input + "\r\n")}
    m.network.transport = socketPeer{
        name:    socketTestHost,
        network: protocol + "4",
        port:    echoPort,
        serve:   serve,
    }

    limit := time.Now().Add(socketTestTimeout)

    for !m.Stopped() && time.Now().Before(limit) {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        if m.NetworkWaiting() {
            time.Sleep(socketPollInterval)
        }
    }

    //the toolkit C library flushes its response at process exit
    if !m.Stopped() || m.ExitCode != eofExit ||
        !strings.Contains(m.Console(), input + "\n") ||
        !strings.Contains(m.Console(), "gets() returned NULL") {
        t.Fatalf("unexpected exit %d at %s: %q", m.ExitCode, m.LastAPI, m.Console())
    }

    select {
    case got := <-echoed:
        if got != input {
            t.Errorf("sent %q, want %q", got, input)
        }

    case <-time.After(socketTestTimeout):
        t.Fatal("no echo received")
    }
}
