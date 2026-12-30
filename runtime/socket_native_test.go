//go:build !js

package pm

import (
    "context"
    "errors"
    "net"
    "net/netip"
    "os"
    "testing"
    "time"
)

// TestPublicIPv4 checks special-purpose ranges and directly attached
// networks without sending a packet. The public example is synthetic.
func TestPublicIPv4(t *testing.T) {
    const (
        ipv4Bits = 32
        lanBits  = 24 // The attached interface shares its first three octets.
    )

    local := []net.Addr{
        &net.IPNet{IP: net.ParseIP("93.184.216.34"), Mask: net.CIDRMask(lanBits, ipv4Bits)},
        &net.IPAddr{IP: net.ParseIP("93.184.215.1")},
    }
    blocked := []string{
        "0.0.0.0", "0.2.3.4", "10.0.0.1", "100.64.0.1", "100.127.255.255",
        "127.0.0.1", "127.12.0.99", "168.63.129.16", "169.254.169.254", "172.16.0.1",
        "172.31.255.255", "192.0.0.9", "192.0.2.1", "192.31.196.1", "192.52.193.1",
        "192.88.99.1", "192.168.1.1", "192.175.48.1", "198.19.255.254", "198.51.100.1",
        "203.0.113.1", "224.0.0.1", "239.255.255.250", "240.0.0.1", "255.255.255.255",
        "::1", "::ffff:127.0.0.1", "93.184.216.34", "93.184.216.12", "93.184.215.1",
    }

    for _, s := range blocked {
        if publicIPv4(netip.MustParseAddr(s), local) {
            t.Errorf("allowed %s", s)
        }
    }

    if !publicIPv4(netip.MustParseAddr("93.184.217.34"), local) {
        t.Fatal("unrelated public destination denied")
    }
}

// TestInternetNames rejects local search, multicast and non-hostname
// syntax before the resolver is consulted.
func TestInternetNames(t *testing.T) {
    for _, name := range []string{
        "", "printer", "x.local", "Printer.LOCAL.", "a.localhost", "home.arpa.", "a.home.arpa",
        "a.internal", "example.com..", ".a.example", "user@host.test", "user:password@host.test",
        "host.test:80", "-host.test", "a-.test", "a b.test", "a\r\nb.test", "a/test.example",
    } {
        if _, ok := internetName(name); ok {
            t.Errorf("accepted invalid lookup %q", name)
        }
    }

    for _, name := range []string{"Example.COM", "example.com."} {
        if query, ok := internetName(name); !ok || query != "example.com." {
            t.Errorf("lookup %q became %q, ok=%t", name, query, ok)
        }
    }
}

// TestInternetDeniesLocal verifies the native dial path denies both TCP
// and UDP even when a guest constructs a numeric address without using DNS.
func TestInternetDeniesLocal(t *testing.T) {
    m := newAPIMachine(t)

    m.EnableInternet()

    defer m.network.close()

    for _, network := range []string{"tcp4", "udp4"} {
        endpoint := netip.MustParseAddrPort("127.0.0.1:80")
        conn, err := m.network.transport.dial(context.Background(), network, endpoint)

        if conn != nil {
            conn.Close()
            t.Fatal("loopback connection succeeded")
        }

        if !errors.Is(err, os.ErrPermission) {
            t.Fatalf("loopback %s: %v", network, err)
        }
    }
}

// datagramPeer accepts just one test-only UDP endpoint. The production
// transport rejects this loopback destination even with Internet enabled.
type datagramPeer struct {
    endpoint netip.AddrPort
}

// lookup denies every name. The test supplies a numeric address.
func (p datagramPeer) lookup(context.Context, string) (netip.Addr, error) {
    return netip.Addr{}, os.ErrPermission
}

// dial opens a connection only to the ephemeral socket owned by this test.
func (p datagramPeer) dial(ctx context.Context, network string, peer netip.AddrPort) (net.Conn, error) {
    if network != "udp4" || !peer.Addr().IsLoopback() || peer != p.endpoint {
        return nil, os.ErrPermission
    }

    dialer := net.Dialer{Timeout: socketTestTimeout}

    return dialer.DialContext(ctx, network, peer.String())
}

// TestSocketNativeDatagrams queues separate replies before reading them.
// A zero-length packet is a real datagram in both directions, not EOF.
func TestSocketNativeDatagrams(t *testing.T) {
    const (
        target   = rasterPage
        buffer   = target + socketAddrBytes
        capacity = 64 // Larger than the combined payloads to expose accidental concatenation.
        source   = buffer + capacity
        length   = source + socketAddrBytes
    )

    server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})

    if err != nil {
        t.Fatal(err)
    }

    defer server.Close()

    if err := server.SetDeadline(time.Now().Add(socketTestTimeout)); err != nil {
        t.Fatal(err)
    }

    endpoint := server.LocalAddr().(*net.UDPAddr).AddrPort()
    m := newAPIMachine(t)
    m.network.transport = datagramPeer{endpoint: endpoint}

    defer m.network.close()

    m.write(target, socketAddress(endpoint, false))

    fd := callOrdinal(t, m, "TCPIP32.16", socketIPv4, socketDatagram, socketUDP)
    packets := []string{"", "one", "next packet"}

    for _, payload := range packets {
        m.write(buffer, []byte(payload))

        sent := socketOrdinal(t, m, "TCPIP32.14", fd, buffer, len(payload), socketNoFlags, target, socketAddrBytes)

        if sent != len(payload) {
            t.Fatalf("sendto returned %d, error %d", sent, m.socketErrno(params{}))
        }

        var data [capacity]byte

        n, client, err := server.ReadFromUDPAddrPort(data[:])

        if err != nil || string(data[:n]) != payload || !client.Addr().IsLoopback() {
            t.Fatalf("received %q from %v: %v", data[:n], client, err)
        }

        if _, err := server.WriteToUDPAddrPort(data[:n], client); err != nil {
            t.Fatal(err)
        }
    }

    for _, payload := range packets {
        m.words(length, socketAddrBytes)

        n := socketOrdinal(t, m, "TCPIP32.11", fd, buffer, capacity, socketNoFlags, source, length)
        peer, code := m.readSocketAddress(source, m.word(length), false)

        if n != len(payload) || string(m.read(buffer, n)) != payload || code != rcOK || peer != endpoint {
            t.Fatalf("expected %q from %v, received %d bytes from %v (error %d)", payload, endpoint, n, peer, code)
        }
    }
}
