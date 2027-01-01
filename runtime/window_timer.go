package pm

import (
    "math"
    "time"
)

// PMWIN.H reserves timer IDs above TID_USERMAX for the system. The
// virtual Warp clock tick also sets QSV_TIMER_INTERVAL. A zero interval
// requests the fastest periodic rate that this clock can provide.
const (
    tidUserMax    = 0x7fff
    pmClockTick   = 16 * time.Millisecond
    pmTickUnits   = int(pmClockTick / clockUnit)
    clockUnit     = 100 * time.Microsecond // QSV_TIMER_INTERVAL uses tenths of a millisecond.
    noTimerID     = 0                      // WinStartTimer failure or request for a unique ID.
    noTimerSerial = 0                      // No live callback in the host view.
    timerMessage  = -2                     // Virtual WM_TIMER result, distinct from noMessage.
)

// windowTimer is the PM queue's recurring deadline for one HWND and
// USHORT identifier. A nonremoving WinPeekMsg leaves the timer pending.
type windowTimer struct {
    hmq      int // Creating queue for a timer with no target window.
    next     time.Time
    interval time.Duration
    serial   int  // Changes after a delivery or a restart.
    seen     bool // WinWaitMsg ignores a pending timer already inspected.
}

// timerQueue follows the target window or the creating HMQ for a timer
// posted directly to a queue.
func (p *Presentation) timerQueue(key pair, timer windowTimer) int {
    if timer.hmq != nullHandle {
        return timer.hmq
    }

    return p.windowQueue(key[0])
}

// nextTimer selects the oldest timer matching the current queue filter.
// A program-built modal frame shares its owner's presentation. Its private
// loop may dispatch timers on the active subtree while the owner sleeps.
func (p *Presentation) nextTimer(filter messageFilter) (pair, windowTimer) {
    var selected pair
    var due windowTimer

    if p == nil || !filter.includes(wmTimer) {
        return selected, due
    }

    for key, timer := range p.windowTimers {
        h := key[0]

        if filter.hmq != nullHandle && p.timerQueue(key, timer) != filter.hmq {
            continue
        }

        if filter.unseen && timer.seen || p.destroying[h] ||
            !p.matchesMessage(filter, h, wmTimer) {
            continue
        }

        if p.modal != nil && p.modal.frame != nullHandle && h != nullHandle &&
            h != p.modal.frame && !p.isDescendant(h, p.modal.frame) {
            continue
        }

        if due.next.IsZero() || timer.next.Before(due.next) ||
            timer.next.Equal(due.next) && (h < selected[0] || h == selected[0] && key[1] < selected[1]) {
            selected, due = key, timer
        }
    }

    return selected, due
}

// timerReady tests a deadline without consuming it or changing queue order.
func (p *Presentation) timerReady(filter messageFilter) bool {
    _, timer := p.nextTimer(filter)

    return !timer.next.IsZero() && !timer.next.After(time.Now())
}

// selectTimer keeps the chosen ID for readTimer without enqueuing a
// synthetic post. WinStartTimer and WinStopTimer can thus change a timer
// even after PM_NOREMOVE or WinWaitMsg has observed its expiration.
func (p *Presentation) selectTimer(filter messageFilter) bool {
    key, timer := p.nextTimer(filter)

    if timer.next.IsZero() || timer.next.After(time.Now()) {
        return false
    }

    p.selectedTimer = key

    return true
}

// nextDeadline advances by complete intervals. Its caller has already
// established that now reached the current deadline.
func (t windowTimer) nextDeadline(now time.Time) time.Time {
    return now.Add(t.interval - now.Sub(t.next) % t.interval)
}

// readTimer samples time and desktop position at retrieval. Removing the
// message skips missed periods without changing the original clock phase.
func (m *Machine) readTimer(remove bool) event {
    key := m.selectedTimer
    timer := m.windowTimers[key]
    now := time.Now()
    timer.seen = !remove
    m.callerInput().lastMessage = messageSample{time: m.uptimeMS(now), at: m.pointer}

    if remove {
        m.timerSerial++

        timer.serial = m.timerSerial
        timer.next = timer.nextDeadline(now)
    }

    m.windowTimers[key] = timer

    return event{key[0], wmTimer, key[1]}
}

// timerDetails exposes the first requested interval for legacy hover
// snapshots. A host delay must fit both a Tcl timer and a browser timer.
func (p *Presentation) timerDetails(h int) (int, int) {
    if h == nullHandle || p.destroying[h] {
        return noWake, noTimerSerial
    }

    var first windowTimer

    for key, timer := range p.windowTimers {
        if key[0] == h && (first.next.IsZero() || timer.next.Before(first.next)) {
            first = timer
        }
    }

    return int(min(math.MaxInt32, first.interval.Milliseconds())), first.serial
}

// timeout supports older hosts without allowing a callback to invent an
// early WM_TIMER. All currently due work still follows PM queue ordering.
func (m *Machine) timeout(h, serial int) error {
    if h == nullHandle || serial == noTimerSerial || m.Busy() || m.stopped {
        return nil
    }

    for key, timer := range m.windowTimers {
        if key[0] == h && timer.serial == serial && !timer.next.After(time.Now()) {
            return m.Run()
        }
    }

    return nil
}

// winStartTimer starts or resets the given window and timer ID. A
// NULLHANDLE request ignores the supplied ID and creates a queue timer.
// Warp accepts the full unsigned ULONG interval, even on 32-bit hosts.
func (m *Machine) winStartTimer(p params) int {
    h, id := p[1], p[2] & wordMask
    owner := m.messageFrame(h)

    if h != nullHandle && !owner.liveWindow(h) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if h == nullHandle || id == noTimerID {
        id = owner.freeTimerID(h)
    }

    key := pair{h, id}

    if _, running := owner.windowTimers[key]; !running && len(owner.windowTimers) >= maxQueuedMessages {
        return noTimerID
    }

    if owner.windowTimers == nil {
        owner.windowTimers = make(map[pair]windowTimer)
    }

    interval := max(pmClockTick, time.Duration(uint32(p[3])) * time.Millisecond)
    hmq := nullHandle

    if h == nullHandle {
        hmq = m.currentQueue()
    }

    m.timerSerial++

    owner.windowTimers[key] = windowTimer{
        hmq:      hmq,
        next:     time.Now().Add(interval),
        interval: interval,
        serial:   m.timerSerial,
    }

    return id
}

// freeTimerID finds a free application ID. Even a full queue holds fewer
// timers than TID_USERMAX, so inspecting one extra ID guarantees a choice.
func (p *Presentation) freeTimerID(h int) int {
    for id := noTimerID + 1; id < tidUserMax; id++ {
        if _, used := p.windowTimers[pair{h, id}]; !used {
            return id
        }
    }

    return noTimerID
}

// winStopTimer cancels only the named timer and reports FALSE if there
// was no matching request. A window may stop timers during WM_DESTROY.
func (m *Machine) winStopTimer(p params) int {
    h := p[1]
    owner := m.messageFrame(h)

    if h != nullHandle && !owner.ownsWindow(h) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    key := pair{h, p[2] & wordMask}

    timer, running := owner.windowTimers[key]

    if !running || h == nullHandle && owner.timerQueue(key, timer) != m.currentQueue() {
        return pmFalse
    }

    delete(owner.windowTimers, key)

    m.timerSerial++

    return pmTrue
}
