package pm

import (
    "testing"
    "time"
)

// TestFrameWorkerTurn verifies that a pending PM message takes priority and
// exiting or suspending a guest cancels further background dispatch.
func TestFrameWorkerTurn(t *testing.T) {
    m := &Machine{
        Presentation: newPresentation(),
        workers:      []worker{{}},
        sliceEnd:     time.Now().Add(-hostSlice),
        pump:         framePump{work: activeFrame},
    }

    if !m.frameTurnDone() || m.BackgroundReady() {
        t.Fatal("a running worker must return to the PM thread before a host wake")
    }

    m.post(event{m.clientHWND, paint})

    if m.frameTurnDone() {
        t.Fatal("a queued paint was skipped")
    }

    m.pump.work = waitingFrame

    if !m.BackgroundReady() || m.FramePending() {
        t.Fatal("the host could not wake an idle frame")
    }

    m.computing = true
    m.pump.incomplete = true

    if m.BackgroundReady() || !m.FramePending() {
        t.Fatal("a nested callback exposed a partial frame")
    }

    m.computing = false
    m.stopped = true

    if m.BackgroundReady() || m.FramePending() {
        t.Fatal("a closed program requested a wake")
    }
}

// TestFrameWorkerBudget ensures background turns keep the caller's original
// wall-clock deadline and remaining calls. A stale timer cannot invoke Run.
func TestFrameWorkerBudget(t *testing.T) {
    const remainingCalls = 17 // Deliberately smaller than a normal input budget.

    deadline := time.Now().Add(hostSlice)
    m := &Machine{
        Presentation: newPresentation(),
        budget:       remainingCalls,
        deadline:     deadline,
        canOpenModal: true,
        AsyncFrames:  true,
        pump:         framePump{work: waitingFrame},
    }
    turns := 0

    m.resume = func() (error, bool) {
        turns++

        m.pump.work = waitingFrame

        return nil, true
    }

    changed, err := m.WakeWorker()
    if err != nil {
        t.Fatal(err)
    }

    if changed || m.budget != remainingCalls || !m.deadline.Equal(deadline) {
        t.Fatal("an idle CPU turn repainted the frame or renewed the budget")
    }

    m.pump.work = noFrameWork

    if changed, err := m.WakeWorker(); err != nil || changed || turns != 1 {
        t.Fatal("a stale worker wake entered the guest")
    }
}
