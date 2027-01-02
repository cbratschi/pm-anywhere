package pm

import "time"

// frameWork tracks runnable threads that share a PM frame or dialog.
// Short setup jobs run first. A long job can give up its CPU at a thread
// boundary, leaving the guest's own message loop available between turns.
type frameWork uint8

// noFrameWork is the initial state. The first idle WinGetMsg discovers
// a secondary frame. A preempted worker makes it interactive. The host
// can schedule a turn after saving registers and draining the PM queue.
const (
    noFrameWork frameWork = iota
    startingFrame
    activeFrame
    waitingFrame
)

// framePump separates cooperative background work from a suspended callback.
// Only a host driving the interactive iterator may yield its current stack.
type framePump struct {
    work          frameWork
    driving       bool // Inside an interactive host turn with frame polling enabled.
    dispatch      bool // Running a worker from a PM message wait.
    incomplete    bool // The CPU paused inside a synchronous call before the next stable frame.
    ranWorker     bool // At least one resident worker ran during this host turn.
    workerPending bool // An idle PM queue can process input before the next ready worker.
}

// FramePending reports whether a synchronous callback still owns the frame.
// Keep the last complete display until Run finishes the callback.
func (m *Machine) FramePending() bool {
    return m.computing && m.pump.incomplete
}

// BackgroundReady reports pending frame or compute worker turns. Hosts can
// deliver input first. Either path resumes the existing execution budget.
func (m *Machine) BackgroundReady() bool {
    return !m.stopped && !m.computing &&
        (m.pump.work == waitingFrame || m.pump.workerPending)
}

// WakeWorker runs a ready PM job or expired sleep. It reports whether the
// host needs a new snapshot, and returns the first guest error. Silent CPU
// turns keep the previous frame and any host-side editor selection.
func (m *Machine) WakeWorker() (bool, error) {
    pending := m.BackgroundReady()

    if !pending {
        if m.WakeDelay() == noWake {
            return false, nil
        }

        if m.Modal() {
            //WinProcessDlg suspends its caller, but other threads keep running
            now := time.Now()

            m.playElement(now)
            m.playMusic(now)
            m.pollTimers(now)
            m.resumeSleepers(now)

            if !m.timerReady(m.queueWait) && (m.workerTIB != nullPointer || len(m.workers) == 0) {
                return false, nil
            }
        }
    }

    owner := m.Presentation
    dialog := m.modal
    serial := m.paintSerial
    picture := m.Drawing

    if dialog != nil {
        picture = dialog.picture
    }

    //a blocked guest will see the pending events on its next PM call
    m.observer.wake = false

    if err := m.Run(); err != nil {
        return false, err
    }

    if !pending || !m.BackgroundReady() ||
        owner != m.Presentation || m.modal != dialog || serial != m.paintSerial {
        return true, nil
    }

    if dialog != nil {
        return picture != dialog.picture, nil
    }

    return picture != m.Drawing, nil
}

// discoverFrame gives short initialization jobs a chance to finish before
// entering the secondary message loop. The original host policy still applies
// outside a cooperative browser session.
func (m *Machine) discoverFrame() {
    if len(m.workers) != 0 && !m.pump.driving {
        return
    }

    hwnd := m.secondaryFrame()

    if hwnd == nullHandle {
        m.pump.work = noFrameWork

        return
    }

    if len(m.workers) != 0 && m.pump.work != activeFrame {
        m.pump.work = startingFrame

        return
    }

    if len(m.workers) == 0 {
        m.pump.work = noFrameWork
    }

    m.processFrame(hwnd, true)
}

// runFrameWorker saves the PM thread while the next worker runs and records
// progress before the next input check. Nested semaphore waits must complete
// inside the caller and cannot yield to input.
func (m *Machine) runFrameWorker() {
    m.pump.dispatch = m.pump.driving && m.pump.work != noFrameWork

    defer func() {
        m.pump.dispatch = false
    }()

    m.runWorker()

    m.pump.ranWorker = true
}

// frameTurnDone lets the open dialog handle input at its next message wait.
// Let each runnable setup thread enter the guest before a close can destroy
// its dialog. Longer work still yields at the next empty message queue.
func (m *Machine) frameTurnDone() bool {
    return m.pump.work == activeFrame && len(m.workers) > 0 &&
        len(m.queue) == 0 && time.Now().After(m.sliceEnd) && !m.hasUnstartedWorker()
}
