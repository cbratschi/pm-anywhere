package pm

import (
    "testing"
    "time"
)

// TestPMThreadInput checks per-HMQ message routing, cursor samples,
// inspection state and code pages when two guest threads share a frame.
func TestPMThreadInput(t *testing.T) {
    const (
        thread      = pmThreadID + 1
        infoBytes   = 5 * dwordBytes // MQINFO in PMWIN.H.
        threadField = rasterPage + 2 * dwordBytes
        countField  = threadField + dwordBytes
    )

    m := newAPIMachine(t)
    peer := m.next()
    m.parents[peer] = m.clientHWND
    m.workerID = thread
    queue := m.winCreateMsgQueue(params{pmAnchor})

    m.bindWindowQueue(peer)

    if queue == pmQueue || queue == nullHandle || m.winQueryWindowPtr(params{peer, qwlHMQ}) != queue ||
        m.winQueryWindowULong(params{m.clientHWND, qwlHMQ}) != pmQueue ||
        m.winSetCp(params{hmqCurrent, pcCodePage}) != pmTrue {
        t.Fatal("secondary HMQ was not assigned to the creating thread")
    }

    m.workerID = mainThreadID
    m.pointer = pair{11, 22}

    m.winPostMsg(params{peer, queueTagA})
    m.winPostQueueMsg(params{queue, queueTagB})

    if m.winQueryQueueInfo(params{queue, rasterPage, infoBytes}) != pmTrue ||
        m.word(threadField) != thread || m.word(countField) != 2 {
        t.Fatal("wrong thread or message count in MQINFO")
    }

    m.pointer = pair{33, 44}

    m.winPostMsg(params{m.clientHWND, queueTagB})

    if m.winGetMsg(params{pmAnchor, queueQMSG}) != pmTrue || m.word(queueID) != queueTagB ||
        m.word(queueQMSG) != m.clientHWND || m.winQueryCp(params{hmqCurrent}) != guestCodePage ||
        m.winQueryCp(params{queue}) != pcCodePage {
        t.Fatal("primary queue received secondary input or encoding")
    }

    m.workerID = thread

    if m.winWaitMsg(params{pmAnchor}) != pmTrue ||
        m.winPeekMsg(params{pmAnchor, queueQMSG, nullHandle, queueAny, queueAny, pmRemove}) != pmTrue ||
        m.word(queueID) != queueTagA || m.word(queueQMSG) != peer ||
        m.winGetMsg(params{pmAnchor, queueQMSG}) != pmTrue ||
        m.word(queueID) != queueTagB || m.word(queueQMSG) != nullHandle {
        t.Fatal("worker lost a window or thread post")
    }

    m.workerID = mainThreadID

    if m.winQueryMsgPos(params{pmAnchor, rasterPage}) != pmTrue ||
        m.word(rasterPage) != m.pointer[0] || m.word(rasterPage + dwordBytes) != m.pointer[1] {
        t.Fatal("secondary input replaced the primary QMSG position")
    }
}

// TestPMQueueRetirement verifies that closing an HMQ never forwards its
// pending posts or timers to the initial thread or a later queue.
func TestPMQueueRetirement(t *testing.T) {
    const thread = pmThreadID + 1

    m := newAPIMachine(t)
    m.workerID = thread
    queue := m.winCreateMsgQueue(params{pmAnchor})
    timer := m.winStartTimer(params{pmAnchor, nullHandle, noTimerID, int(time.Second / time.Millisecond)})

    m.winPostQueueMsg(params{queue, quit})
    m.winPostQueueMsg(params{pmQueue, queueTagA})

    m.workerID = mainThreadID

    if m.winDestroyMsgQueue(params{queue}) != pmFalse ||
        m.winStopTimer(params{pmAnchor, nullHandle, timer}) != pmFalse {
        t.Fatal("a different thread destroyed the queue or its timer")
    }

    m.workerID = thread

    if m.winDestroyMsgQueue(params{queue}) != pmTrue || m.winPostQueueMsg(params{queue, queueTagB}) != pmFalse ||
        len(m.windowTimers) != 0 {
        t.Fatal("destroyed HMQ retained an active timer or accepted new input")
    }

    m.workerID = mainThreadID

    if m.winGetMsg(params{pmAnchor, queueQMSG}) != pmTrue || m.word(queueID) != queueTagA ||
        len(m.queue) != 0 {
        t.Fatal("retired queue redirected WM_QUIT to the primary queue")
    }

    m.workerID = thread

    if m.winCreateMsgQueue(params{pmAnchor}) == queue {
        t.Fatal("stale queue handle was reused")
    }
}

// TestPMQueueWaiters keeps a blocked WinGetMsg filter local to its
// caller, even when a second queue checks a different message range.
func TestPMQueueWaiters(t *testing.T) {
    const thread = pmThreadID + 1

    m := newAPIMachine(t)
    m.workerID = thread
    queue := m.winCreateMsgQueue(params{pmAnchor})
    m.workerID = mainThreadID

    if m.winGetMsg(params{pmAnchor, queueQMSG, nullHandle, queueTagA, queueTagA}) != wait {
        t.Fatal("initial caller did not block")
    }

    pending := m.queueWait
    m.workerID = thread

    if m.winGetMsg(params{pmAnchor, queueQMSG, nullHandle, queueTagB, queueTagB}) != wait ||
        m.queueWait != pending {
        t.Fatal("a worker changed the initial caller's filter")
    }

    m.winPostQueueMsg(params{queue, queueTagA})

    if m.queueReady() {
        t.Fatal("post to peer woke the initial thread")
    }

    m.winPostQueueMsg(params{pmQueue, queueTagA})

    if !m.queueReady() {
        t.Fatal("matching post did not wake the initial thread")
    }
}

// TestPMMainEventWait models an initial thread waiting for a PM worker.
// The worker can post and reset the semaphore before the next host turn.
func TestPMMainEventWait(t *testing.T) {
    const (
        handle  = 35 // A synthetic HEV, distinct from a PM window or HMQ.
        reset   = 0  // Event starts unposted.
        timeout = 5 * time.Second
    )

    m := newAPIMachine(t)
    m.Image.kind = windowAPI
    m.events[handle] = reset

    if m.dosWaitEventSem(params{handle, semImmediate}) != rcTimeout ||
        m.dosWaitEventSem(params{handle, semIndefinite}) != wait || m.WakeDelay() != noWake {
        t.Fatal("indefinite wait should suspend without polling")
    }

    if m.dosPostEventSem(params{handle}) != rcOK || m.dosResetEventSem(params{handle, rasterPage}) != rcOK ||
        m.WakeDelay() != nextTurn || m.dosWaitEventSem(params{handle, semIndefinite}) != rcOK ||
        m.mainEvent != nil {
        t.Fatal("post was lost across reset")
    }

    timed := params{handle, int(timeout / time.Millisecond)}

    if m.dosWaitEventSem(timed) != wait || m.WakeDelay() <= noWake || m.ConsoleIOWaiting() {
        t.Fatal("timed PM wait did not yield to the host UI")
    }

    until := m.mainEvent.until

    if m.dosWaitEventSem(timed) != wait || m.mainEvent.until != until {
        t.Fatal("resuming a wait restarted its timeout")
    }

    m.mainEvent.until = time.Now().Add(-time.Millisecond)

    if m.dosWaitEventSem(timed) != rcTimeout || m.mainEvent != nil {
        t.Fatal("expired event wait remained blocked")
    }
}

// TestDialogQueueOwner opens a modeless dialog while its creating thread
// has an outstanding WinGetMsg on the previous frame. A DOS queue reader
// and another PM worker must stay blocked when the dialog receives input.
func TestDialogQueueOwner(t *testing.T) {
    const (
        peer        = mainThreadID + 1
        creator     = peer + 1
        oneReceiver = 1
    )

    m, args := templateMachine(t, untouchedReply)
    previous := m.Presentation
    m.workerID = peer
    other := m.winCreateMsgQueue(params{pmAnchor})
    m.workerID = creator
    queue := m.winCreateMsgQueue(params{pmAnchor})

    root := m.winCreateDlg(args)
    child := m.winWindowFromID(params{root, autoFieldID})

    if root == nullHandle || child == nullHandle || m.Presentation == previous ||
        m.windowQueue(m.frameHWND) != queue || m.windowQueue(root) != queue || m.windowQueue(child) != queue {
        t.Fatal("a modeless dialog and its controls must inherit the creating HMQ")
    }

    m.workerID = mainThreadID
    m.mainReadQueue = &dosQueue{owner: m}
    m.blocked = []worker{{
        id:     peer,
        queue:  previous,
        filter: messageFilter{hmq: other},
    }, {
        id:     creator,
        queue:  previous,
        filter: messageFilter{hmq: queue, first: queueTagA, last: queueTagA},
    }}

    m.winPostMsg(params{child, queueTagB})

    if !m.waitingForMessage() || len(m.workers) != 0 {
        t.Fatal("an unrelated message woke a filtered or DOS queue reader")
    }

    m.winPostMsg(params{child, queueTagA})

    if m.WakeDelay() != nextTurn || !m.waitingForMessage() || len(m.workers) != oneReceiver ||
        m.workers[0].id != creator || len(m.blocked) != oneReceiver || m.blocked[0].id != peer ||
        m.mainReadQueue.readable() {
        t.Fatal("input did not wake exactly the dialog's PM worker")
    }
}
