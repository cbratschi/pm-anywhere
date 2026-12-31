package pm

import "time"

// glFrameClock tracks one rendering worker across pauses. A long frame
// already consumed its interval. An idle poll within the frame should
// give the owner time to respond without paying for a second full frame.
type glFrameClock struct {
    started time.Time
    backoff time.Duration // Consecutive polls without a new presentation.
}

// nextWake schedules the next turn after a swap or an idle poll. Repeated
// idle polls back off up to one frame. A completed swap resets the clock.
func (clock *glFrameClock) nextWake(now time.Time, idle bool) time.Time {
    const (
        minimumPause = time.Millisecond // Smallest wake interval in the host event loop.
        idleGrowth   = 2                // Double the delay while a toolkit polls without drawing.
    )

    if idle {
        clock.backoff = min(glWorkerFrameInterval, max(minimumPause, clock.backoff * idleGrowth))

        return now.Add(clock.backoff)
    }

    duration := glWorkerFrameInterval

    if !clock.started.IsZero() {
        duration = max(minimumPause, duration - now.Sub(clock.started))
    }

    *clock = glFrameClock{}

    return now.Add(duration)
}

// glIdlePollCalls bounds a rendered toolkit's busy poll of DosEnterCritSec
// and DosExitCritSec before offering the owner and UI another scheduling turn.
// Only an actual frame-producing GL worker is eligible for this idle pause.
const glIdlePollCalls = 512

// glPollWorker gives a polling animation worker a fair turn outside a critical section.
// The original IBM GLUT thread polls shared flags between frames; without an
// owner turn that polling can exhaust the entire execution budget.
func (m *Machine) glPollWorker() {
    previous, presented := m.opengl.workerPresented[m.workerID]

    if !presented || m.Calls - previous < glIdlePollCalls ||
        !m.atThreadRoot() || !m.toolUntil.IsZero() {
        return
    }

    if g := m.glCurrent(); g != nil && !g.primitiveOpen() && !g.compiling() {
        m.opengl.workerPresented[m.workerID] = m.Calls
        m.opengl.workerPause = true
        m.opengl.workerIdle = true
    }
}
