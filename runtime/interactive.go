package pm

import "time"

// responseInterval is the delay before the host marks an occupied PM
// queue. It is a reporting threshold, independent of CPU speed and quotas.
const responseInterval = 3 * time.Second

// interactiveQueue tracks a single host-pumped session. A suspended guest
// retains its own iterator, CPU context, callback stack and message queue.
type interactiveQueue struct {
    enabled bool
    driving bool      // True only inside the host's call to the guest iterator.
    since   time.Time // Start of uninterrupted work away from a PM input wait.
    delayed bool
}

// EnableInteractiveScheduling lets a desktop that handles Busy and Close
// resume ordinary guest computations instead of treating a CPU slice as a
// fatal timeout. Headless jobs and helpers retain their fixed work limits.
func (m *Machine) EnableInteractiveScheduling() {
    m.interactive.enabled = true
}

// interactiveTurn excludes blocking tool calls, batch jobs and termination
// handlers. The host must be inside the owning iterator to suspend a callback.
func (m *Machine) interactiveTurn() bool {
    return m.interactive.driving && !m.process.exiting && m.toolUntil.IsZero() &&
        !m.Profile.TimedJobs && !m.manualFrame && m.parent == nil &&
        m.instructions == interactiveInstructions
}

// canRotateWorker permits a compute thread to give the owner its CPU
// between guest instructions. A synchronous send, a nested callback or
// a critical section must retain the current thread until it unwinds.
func (m *Machine) canRotateWorker() bool {
    return m.workerID != mainThreadID && m.atThreadRoot() && m.nestedWorkers == 0 &&
        m.process.critical.depth == 0 && m.process.mustComplete[m.workerID] == 0 &&
        m.interactiveTurn()
}

// checkReplayDeadline retains the fixed deadline of unattended work.
// Interactive execution completes the already bounded command batch before
// it can yield. The next CPU turn checks the deadline before entering guest code.
func (m *Machine) checkReplayDeadline() {
    check(m.interactiveTurn() || time.Now().Before(m.deadline), "execution budget exceeded")
}

// beginInteractiveTurn renews normal execution allowances only after an
// actual return to the host. No guest code can reset its own time slice.
func (m *Machine) beginInteractiveTurn(now time.Time, limits runLimits, calls int) {
    q := &m.interactive
    q.driving = q.enabled

    if !m.interactiveTurn() {
        return
    }

    if q.since.IsZero() {
        q.since = now
    }

    if m.computing {
        m.budget = max(m.budget, calls)
        m.sliceEnd = now.Add(hostSlice)

        if next := now.Add(limits.action); next.After(m.deadline) {
            m.deadline = next
        }
    }
}

// endInteractiveTurn retires the pending notice when the guest can process
// input again. Polling a software display between CPU slices does not by
// itself establish that the guest reached its next import.
func (m *Machine) endInteractiveTurn() {
    q := &m.interactive
    pending := m.computing || m.display.pending && m.display.uninterrupted != 0

    if !pending || m.stopped || !m.interactiveTurn() {
        q.since = time.Time{}
        q.delayed = false
    } else {
        q.delayed = time.Since(q.since) >= responseInterval
    }

    q.driving = false
}

// HostTitle returns the caption for the desktop. The guest's own title,
// including text returned by WinQueryWindowText, is never modified.
func (m *Machine) HostTitle() string {
    title := m.Title()

    if !m.interactive.delayed {
        return title
    }

    if m.SystemLanguage == "de" {
        return title + " [Keine Antwort]"
    }

    return title + " [Not responding]"
}
