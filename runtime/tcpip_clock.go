package pm

import "time"

// registerTCPIPClock exposes only the time service used by the original
// OGFViewer, TCPIP32.102 (GETTIMEOFDAY). No socket or network access is added.
func (c exportCatalog) registerTCPIPClock() {
    tcp := c.module("TCPIP32")

    tcp.add(102, "gettimeofday", (*Machine).gettimeofday)
}

// gettimeofday implements the 32-bit OS/2 timeval and optional timezone
// using the same wall clock as the guest's DOS date/time service. Validate
// both output ranges before writing any guest bytes.
func (m *Machine) gettimeofday(p params) int {
    const (
        timevalBytes          = 2 * dwordBytes
        timezoneBytes         = 2 * dwordBytes
        microsecondsPerSecond = 1_000_000
        failed                = -1
    )

    if !m.guestBuffer(p[0], timevalBytes, writeAccess) ||
        p[1] != nullPointer && !m.guestBuffer(p[1], timezoneBytes, writeAccess) {
        return failed
    }

    now := time.Now()

    m.words(p[0], int(now.Unix()), int(now.UnixMicro() % microsecondsPerSecond))

    if p[1] != nullPointer {
        _, offset := now.Zone()
        dst := 0

        if now.IsDST() {
            dst = 1
        }

        m.words(p[1], -offset / int(time.Minute / time.Second), dst)
    }

    return rcOK
}
