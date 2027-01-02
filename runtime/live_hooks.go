package pm

import "slices"

// HK_SENDMSG uses a five-DWORD SMHSTRUCT in 32-bit PMWIN.H. The two
// MPARAMs precede the message and HWND in reverse argument order.
const (
    hkSendMsg = 0
    pmModel2X = 1
    smhBytes  = 5 * dwordBytes
)

// desktopHook identifies a DLL entry registered by a PM process for
// events on its own virtual desktop. Only the installing process calls it.
type desktopHook struct {
    proc, module int
}

// frameNotice holds an observation at send time. A terminating process
// may already be gone when another guest's PM thread gets its turn.
type frameNotice struct {
    window, message, task int
    hooks                 []*desktopHook
}

// desktopObserver owns one program's top-level windows and subscriptions.
// Queue entries contain virtual handles only, never foreign guest pointers.
type desktopObserver struct {
    frames  []int
    hooks   []*desktopHook
    pending []frameNotice
    current *frameNotice
    wake    bool // Wake an idle queue once for each batch of incoming events.
}

// exportedHook accepts a flat executable entry of a linked guest DLL.
// Validate the mapping again before delivery in case the module changed.
func (m *Machine) exportedHook(h desktopHook) bool {
    if h.module < firstDLLHandle || h.proc == nullPointer || m.Image == nil ||
        !m.guestBuffer(h.proc, entryProbeBytes, executeAccess) {
        return false
    }

    lib := m.Image.moduleImage(h.module)

    if lib == nil {
        return false
    }

    for i, entry := range lib.entries {
        if entry.object != nullHandle && !entry.gate && lib.export(i + 1) == h.proc {
            return true
        }
    }

    return false
}

// desktopSendHook installs or releases a send observer on this system.
// PM callbacks run on the registrant's original main queue, newest first.
// Private processes and other queue or hook types cannot join this list.
func (m *Machine) desktopSendHook(p params, install bool) int {
    if m.desktop == nil || p[0] != pmAnchor || p[1] != nullHandle ||
        p[2] != hkSendMsg || m.currentQueue() != pmQueue {
        return pmFalse
    }

    h := desktopHook{proc: p[3], module: p[4]}
    hooks := m.observer.hooks

    for i, existing := range hooks {
        if *existing == h {
            if install {
                return pmFalse
            }

            m.observer.hooks = slices.Delete(hooks, i, i + 1)

            return pmTrue
        }
    }

    if !install || len(hooks) >= maxQueuedMessages || !m.exportedHook(h) {
        return pmFalse
    }

    m.observer.hooks = slices.Insert(hooks, 0, &h)

    return pmTrue
}

// observeFrame publishes a top-level frame transition to the other
// members of this desktop. A missing WM_DESTROY on process exit is
// supplied by desktop teardown. Duplicate destruction is harmless.
func (m *Machine) observeFrame(hwnd, message int) {
    if m.desktop == nil {
        return
    }

    frames := m.observer.frames
    index := slices.Index(frames, hwnd)

    if message == create {
        if index >= 0 {
            return
        }

        m.observer.frames = append(frames, hwnd)
    } else if index < 0 {
        return
    } else if message == destroy {
        m.observer.frames = slices.Delete(frames, index, index + 1)
    }

    //read the sender's own entries even if its last PM call already exited
    task := nullHandle

    for id, record := range m.services.switches {
        if int(le.Uint32(record)) == hwnd && (task == nullHandle || id < task) {
            task = id
        }
    }

    for _, peer := range m.desktop.members {
        observer := &peer.observer

        if peer == m || peer.Stopped() || len(observer.hooks) == 0 ||
            len(observer.pending) >= maxQueuedMessages {
            continue
        }

        observer.wake = true
        observer.pending = append(observer.pending, frameNotice{
            window:  peer.desktopHandle(m, hwnd),
            message: message,
            task:    peer.desktopHandle(m, task),
            hooks:   slices.Clone(observer.hooks),
        })
    }
}

// DesktopWakePending reports new work from another guest. A modal window
// or a running CPU slice keeps control until its main PM queue can resume.
func (m *Machine) DesktopWakePending() bool {
    return m.observer.wake && !m.Stopped() && !m.Busy() && !m.Modal()
}

// dispatchFrameNotices delivers queued lifecycle notifications at the
// next safe main-queue boundary using the receiver's CPU and call budget.
// Only frame identity and message kind cross the process boundary.
func (m *Machine) dispatchFrameNotices() {
    observer := &m.observer

    if observer.current != nil || m.currentQueue() != pmQueue {
        return
    }

    stack := m.reg(sp)
    address := stack - smhBytes

    if !m.guestBuffer(address, smhBytes, writeAccess) {
        return
    }

    pending := observer.pending
    observer.pending = nil

    m.set(sp, address)

    defer func() {
        observer.current = nil

        m.set(sp, stack)
    }()

    for _, notice := range pending {
        observer.current = &notice

        for _, h := range notice.hooks {
            if slices.Contains(observer.hooks, h) && m.exportedHook(*h) {
                m.words(address, unusedParam, unusedParam, notice.message, notice.window, pmModel2X)
                m.invoke(h.proc, pmAnchor, address, pmTrue)
            }
        }
    }
}
