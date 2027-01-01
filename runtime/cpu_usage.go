package pm

import "time"

// cpuUsage accounts for one virtual processor. Busy time includes emulated
// instructions and the runtime calls they make. Waiting for virtual media
// or another host request is idle. No host CPU counters are sampled.
type cpuUsage struct {
    origin  time.Time
    entered time.Time
    active  time.Duration
}

// begin starts a new request, retaining accumulated time across UI yields.
func (u *cpuUsage) begin(now time.Time) {
    if u.origin.IsZero() {
        u.origin = now
    }

    u.entered = now
}

// end closes the current interval when execution returns to the host.
func (u *cpuUsage) end() {
    u.active += time.Since(u.entered)
    u.entered = time.Time{}
}

// counters returns cumulative time, idle, busy and interrupt microseconds
// in the order expected by CPUUTIL. Rounding preserves the total.
func (u *cpuUsage) counters(now time.Time) [4]int64 {
    if u.origin.IsZero() {
        return [4]int64{}
    }

    active := u.active

    if !u.entered.IsZero() {
        active += now.Sub(u.entered)
    }

    total := max(0, now.Sub(u.origin).Microseconds())
    busy := max(0, min(total, active.Microseconds()))

    return [4]int64{total, total - busy, busy, 0}
}

// cpuCounterBytes is the OS/2 CPUUTIL layout of four consecutive 64-bit
// microsecond counters per virtual processor.
const (
    cpuValueBytes   = 2 * dwordBytes
    cpuCounterBytes = 4 * cpuValueBytes
)

// writeCounters appends one CPUUTIL record to its assigned portion of the
// caller's buffer. All processors share one clock and sampling instant.
func (u cpuUsage) writeCounters(record []byte, now time.Time) {
    for i, value := range u.counters(now) {
        le.PutUint64(record[i * cpuValueBytes:], uint64(value))
    }
}

// cpuCounters enables or reads the virtual CPU counters for DosPerfSysCall.
// Each processor contributes one CPUUTIL record. A child samples its parent.
// Invalid commands return ERROR_INVALID_PARAMETER. An inaccessible
// destination returns ERROR_INVALID_ADDRESS without a partial record.
func (m *Machine) cpuCounters(p params) int {
    const (
        enable = 0x60 // Enable CPU accounting for the calling session.
        read   = 0x63 // Read CPU utilization records for the calling session.
    )

    if p[2] != 0 || p[3] != 0 {
        return rcInvalidParameter
    }

    if p[0] == enable && p[1] == nullPointer {
        //accounting already runs for the entire session, including its children
        return rcOK
    }

    if p[0] != read || p[1] == nullPointer {
        return rcInvalidParameter
    }

    owner := m

    if m.parent != nil {
        owner = m.parent
    }

    size := owner.Processors() * cpuCounterBytes

    if !m.guestBuffer(p[1], size, writeAccess) {
        return rcInvalidAddress
    }

    now := time.Now()
    data := make([]byte, size)

    owner.usage.writeCounters(data, now)

    if owner.parallel != nil {
        for index, usage := range owner.parallel.extra {
            usage.origin = owner.usage.origin

            usage.writeCounters(data[(index + 1) * cpuCounterBytes:], now)
        }
    }

    m.write(p[1], data)

    return rcOK
}
