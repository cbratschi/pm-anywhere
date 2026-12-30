package pm

import (
    "testing"
    "time"
)

// TestDialogWorkerStartup runs two short setup callbacks after the PM owner
// used the entire input slice. Neither kind of dialog may accept a close
// between allocating a worker's stack and executing its first instruction.
func TestDialogWorkerStartup(t *testing.T) {
    const (
        workers = 2                              // A second setup thread must still run after its sibling exits.
        result  = rasterPage + page - dwordBytes // Keep the thread ID outside the callback.
    )

    for _, manual := range []bool{false, true} {
        m := newCallbackMachine(t, []byte{nearReturn})
        m.manualFrame = manual
        m.pump = framePump{driving: true, work: activeFrame}
        m.sliceEnd = time.Now().Add(-hostSlice)
        m.yieldUI = func(error) bool {
            t.Fatal("setup yielded inside the callback")

            return false
        }

        for index := range workers {
            request := params{result, rasterPage, index, createStackCommitted, minWorkerStack}

            if rc := m.enqueueWorker(request); rc != rcOK {
                t.Fatalf("create worker %d: %d", index, rc)
            }
        }

        for index := range workers {
            if m.frameTurnDone() {
                t.Fatalf("manual=%v allowed input before worker %d ran", manual, index)
            }

            m.runFrameWorker()

            if len(m.workers) != workers - index - 1 {
                t.Fatalf("manual=%v did not execute worker %d", manual, index)
            }
        }
    }
}

// TestFrameWorkerTurn verifies that a pending PM message takes priority and
// exiting or suspending a guest cancels further background dispatch.
func TestFrameWorkerTurn(t *testing.T) {
    m := &Machine{
        Presentation: newPresentation(),
        workers:      []worker{{base: workerBase}},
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

// TestFrameWorkerDismissal simulates closing a preview while the worker still
// owns the final bitmap. An immediate Undo must wait for that worker.
func TestFrameWorkerDismissal(t *testing.T) {
    m := &Machine{
        Presentation: newPresentation(),
        workers:      []worker{{base: workerBase}},
        sliceEnd:     time.Now().Add(-hostSlice),
        pump:         framePump{work: activeFrame},
    }
    frame := m.next()
    m.yieldUI = func(error) bool {
        if !m.BackgroundReady() {
            t.Fatal("the open dialog should remain interactive")
        }

        m.pump.work = activeFrame
        m.modal.done = true

        return true
    }

    m.processFrame(frame, true)

    if m.pump.work != noFrameWork || m.frameTurnDone() || len(m.workers) == 0 {
        t.Fatal("the dismissed dialog allowed input during the pending commit")
    }
}
