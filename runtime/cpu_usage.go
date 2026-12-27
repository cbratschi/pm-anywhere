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

// cpuCounters enables or reads the virtual CPU counters for DosPerfSysCall.
// A child samples the same four 64-bit counters as its parent. Invalid
// arguments return ERROR_INVALID_PARAMETER without a write.
func (m *Machine) cpuCounters(p params) int {
    const (
        enable = 0x60
        read   = 0x63
    )

    if p[2] != 0 || p[3] != 0 {
        return rcInvalidParameter
    }

    if p[0] == enable && p[1] == 0 {
        //accounting already runs for the entire session, including its children
        return 0
    }

    if p[0] != read || p[1] == 0 {
        return rcInvalidParameter
    }

    var data [32]byte

    owner := m

    if m.parent != nil {
        owner = m.parent
    }

    for i, v := range owner.usage.counters(time.Now()) {
        le.PutUint64(data[i * 8:], uint64(v))
    }

    m.write(p[1], data[:])

    return 0
}
