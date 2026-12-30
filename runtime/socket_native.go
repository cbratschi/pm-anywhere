//go:build !js

package pm

import (
    "context"
    "net"
    "net/netip"
    "os"
    "strings"
)

// EnableInternet grants one native process outgoing TCP and UDP access to
// public IPv4 addresses. Call it before Run. The grant is neither saved in
// the workspace nor inherited by newly created guest machines.
func (m *Machine) EnableInternet() {
    m.network.transport = publicInternet{}
}

// publicInternet uses the host resolver and numeric sockets. Neither the
// guest nor a proxy setting can change the selected address after validation.
type publicInternet struct{}

// restrictedIPv4 supplements IsGlobalUnicast and IsPrivate. Deny the entire
// IANA special-purpose blocks, including their anycast exceptions, and the
// platform service address reachable from Azure virtual machines.
var restrictedIPv4 = []netip.Prefix{
    netip.MustParsePrefix("0.0.0.0/8"),        // This network.
    netip.MustParsePrefix("100.64.0.0/10"),    // Shared address space.
    netip.MustParsePrefix("168.63.129.16/32"), // Azure platform.
    netip.MustParsePrefix("192.0.0.0/24"),     // Protocol assignments.
    netip.MustParsePrefix("192.0.2.0/24"),     // TEST-NET-1.
    netip.MustParsePrefix("192.31.196.0/24"),  // AS112.
    netip.MustParsePrefix("192.52.193.0/24"),  // AMT.
    netip.MustParsePrefix("192.88.99.0/24"),   // Former 6to4 relay.
    netip.MustParsePrefix("192.175.48.0/24"),  // AS112 direct delegation.
    netip.MustParsePrefix("198.18.0.0/15"),    // Benchmarking.
    netip.MustParsePrefix("198.51.100.0/24"),  // TEST-NET-2.
    netip.MustParsePrefix("203.0.113.0/24"),   // TEST-NET-3.
    netip.MustParsePrefix("240.0.0.0/4"),      // Reserved, including limited broadcast.
}

// publicIPv4 also excludes the host and attached IPv4 subnets even if
// those interfaces have globally routable addresses.
func publicIPv4(addr netip.Addr, local []net.Addr) bool {
    if !addr.Is4() || !addr.IsGlobalUnicast() || addr.IsPrivate() {
        return false
    }

    for _, prefix := range restrictedIPv4 {
        if prefix.Contains(addr) {
            return false
        }
    }

    for _, entry := range local {
        switch ip := entry.(type) {
            case *net.IPNet:
                if ip.Contains(addr.AsSlice()) {
                    return false
                }

            case *net.IPAddr:
                if ip.IP.Equal(addr.AsSlice()) {
                    return false
                }

            default:
                return false
        }
    }

    return true
}

// internetName validates an ASCII DNS hostname. An absolute query avoids
// the host's suffix search. Reject local and multicast name services.
func internetName(name string) (string, bool) {
    const (
        maxName  = 253 // DNS wire limit excluding the root and label length overhead.
        maxLabel = 63  // Six length bits per DNS label.
    )

    name = strings.ToLower(strings.TrimSuffix(name, "."))

    if len(name) > maxName || !strings.Contains(name, ".") {
        return "", false
    }

    for _, suffix := range []string{"local", "localhost", "localdomain", "internal", "home.arpa", "onion"} {
        if name == suffix || strings.HasSuffix(name, "." + suffix) {
            return "", false
        }
    }

    for _, label := range strings.Split(name, ".") {
        if label == "" || len(label) > maxLabel || label[0] == '-' || label[len(label) - 1] == '-' {
            return "", false
        }

        for _, c := range label {
            if c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
                return "", false
            }
        }
    }

    return name + ".", true
}

// lookup returns the first permitted IPv4 record. Resolution never
// authorizes a later connect. Raw guest addresses receive the same checks.
func (publicInternet) lookup(ctx context.Context, name string) (netip.Addr, error) {
    query, ok := internetName(name)

    if !ok {
        return netip.Addr{}, os.ErrPermission
    }

    ctx, cancel := context.WithTimeout(ctx, socketTimeout)

    defer cancel()

    addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", query)

    if err != nil {
        return netip.Addr{}, err
    }

    local, err := net.InterfaceAddrs()

    if err != nil {
        return netip.Addr{}, os.ErrPermission
    }

    for _, addr := range addresses {
        if publicIPv4(addr.Unmap(), local) {
            return addr.Unmap(), nil
        }
    }

    return netip.Addr{}, os.ErrPermission
}

// dial checks attached networks again at the point of use, then dials
// only the numeric endpoint without another DNS lookup.
func (publicInternet) dial(ctx context.Context, network string, peer netip.AddrPort) (net.Conn, error) {
    local, err := net.InterfaceAddrs()

    if err != nil || !publicIPv4(peer.Addr(), local) {
        return nil, os.ErrPermission
    }

    dialer := net.Dialer{Timeout: socketTimeout}

    return dialer.DialContext(ctx, network, peer.String())
}
