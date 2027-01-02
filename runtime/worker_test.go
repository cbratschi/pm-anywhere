package pm

import (
    "testing"
    "time"
)

// TestSleepingWorkers checks timer order, explicit suspension and simulated
// elapsed time without sleeping the Go test thread or posting UI messages.
func TestSleepingWorkers(t *testing.T) {
    const (
        first     = mainThreadID + 1
        second    = first + 1
        waiter    = second + 1
        semaphore = 8 // Unrelated event handle used by the waiter.
        early     = time.Minute
        late      = 2 * early
    )

    now := time.Now()
    m := &Machine{
        Presentation: newPresentation(),
        blocked: []worker{{
            id:   first,
            wake: now.Add(early),
        }, {
            id:   second,
            wake: now.Add(late),
        }, {
            id:    waiter,
            event: semaphore,
            until: now.Add(time.Second),
        }},
    }

    if delay := m.WakeDelay(); delay <= noWake || delay > int(early.Milliseconds()) {
        t.Fatal("unexpected first wake delay", delay)
    }

    if m.suspendWorker(first) != rcOK || m.resumeSleepers(now.Add(early)) || len(m.workers) != 0 {
        t.Fatal("sleep expiry overrode an explicit suspension")
    }

    if m.resumeWorker(first) != rcOK || len(m.workers) != 1 || m.workers[0].id != first {
        t.Fatal("suspended worker did not resume after its delay")
    }

    if !m.resumeSleepers(now.Add(late)) || len(m.workers) != 2 ||
        len(m.blocked) != 1 || m.blocked[0].event != semaphore || m.WakeDelay() != noWake {
        t.Fatal("worker delay incorrectly woke a semaphore waiter")
    }
}

// TestSleepStartsWorkers runs two ready threads during a main-window
// callback. Both must be able to initialize before the caller resumes.
func TestSleepStartsWorkers(t *testing.T) {
    const (
        delayMS  = 20     // Nonzero guest sleep in milliseconds.
        marker   = 0x7162 // The creator's EBX must survive both turns.
        first    = 2      // First secondary OS/2 thread ID.
        count    = 2      // A single dispatch leaves a second worker uninitialized.
        workerMS = 60000  // Keep each worker asleep for the rest of this test.
        callback = rootDepth + 1
    )

    m := newCallbackMachine(t, nil)

    m.bindImports([]string{"DOSCALLS.229"})
    m.set(bx, marker)

    m.depth = callback
    deadline := time.Now().Add(time.Hour)
    m.blocked = []worker{{id: first + count, wake: deadline}}

    for i := range count {
        m.workers = append(m.workers, worker{
            id:    first + i,
            entry: traps + flatStubBytes,
            stack: minWorkerStack,
            arg:   workerMS,
        })
    }

    rc := m.dosSleep(params{delayMS})

    if rc != rcOK || len(m.blocked) != count + 1 || len(m.workers) != 0 ||
        m.workerID != mainThreadID || m.reg(bx) != marker || m.depth != callback {
        t.Fatal("sleep did not hand off to ready workers and restore the callback", rc, m.Calls)
    }

    if m.blocked[0].wake != deadline {
        t.Fatal("sleep changed an unrelated thread's deadline")
    }
}

// TestShortWorkerDelay executes two real guest DosSleep traps. One thread
// needs only a scheduling turn. The longer wait belongs to the host.
func TestShortWorkerDelay(t *testing.T) {
    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true

    m.bindImports([]string{"DOSCALLS.229"})

    m.workers = []worker{{
        id:    2,
        entry: traps + 2,
        stack: 16384,
        arg:   1,
    }, {
        id:    3,
        entry: traps + 2,
        stack: 16384,
        arg:   10000,
    }}

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Calls != 2 || len(m.blocked) != 1 || m.blocked[0].id != 3 ||
        m.WakeDelay() == 0 || m.Busy() {
        t.Fatal("the short delay did not finish before returning to the UI")
    }

    m.resumeSleepers(time.Now().Add(time.Minute))

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Calls != 2 || m.threadSlots != 0 || m.WakeDelay() != 0 {
        t.Fatal("resuming a sleeping thread retried DosSleep or leaked its stack")
    }
}

// TestOwnerEventDuringWorkerSend exercises a PM owner waiting in a worker's
// synchronous send. A second thread must post the semaphore without overwriting
// the suspended sender or the register snapshot used to resume the owner.
func TestOwnerEventDuringWorkerSend(t *testing.T) {
    t.Run("wait for event", func(t *testing.T) {
        checkOwnerPeer(t, func(m *Machine, eventID int) int {
            return m.winWaitEventSem(params{eventID, semIndefinite})
        })
    })

    t.Run("yield owner", func(t *testing.T) {
        const yieldOnly = 0 // DosSleep(0) must give a ready peer a turn.

        checkOwnerPeer(t, func(m *Machine, _ int) int {
            return m.dosSleep(params{yieldOnly})
        })
    })
}

// checkOwnerPeer preserves the PM owner's state and that of its interrupted
// sender while a third OS/2 thread calls DosPostEventSem.
func checkOwnerPeer(t *testing.T, pause func(*Machine, int) int) {
    t.Helper()

    const (
        eventID       = 27         // Small enough for the push-immediate instruction below.
        signaled      = 1          // One successful DosPostEventSem call.
        senderSlot    = 1          // The first worker stack slot is occupied by the sender.
        postingThread = 3          // TID 1 is the owner and TID 2 is the sender.
        initialDepth  = 1          // The owner is inside the receiving window procedure.
        marker        = 0x12345678 // Distinguish the two saved register sets.
    )

    //load DosPostEventSem into EBX, push the event handle, call and return
    code := []byte{0xbb, 0, 0, 0, 0, 0x6a, eventID, 0xff, 0xd3, 0x83, 0xc4, 4, 0xc3}

    le.PutUint32(code[1:], traps + flatStubBytes)

    m := newCallbackMachine(t, code)

    m.bindImports([]string{"DOSCALLS.328"})
    m.set(bx, marker)
    uc(ctxAlloc(m.handle, &m.workerCtx))
    uc(ctxSave(m.handle, m.workerCtx))

    context := m.workerCtx
    originalSP := m.reg(sp)
    m.workerTIB = workerBase
    m.mainSP = originalSP
    m.process.activeStack = minWorkerStack + workerOverhead
    m.threadSlots = senderSlot
    m.depth = initialDepth
    m.pump.dispatch = true
    m.events = map[int]int{eventID: 0}
    m.workers = []worker{{
        id:    postingThread,
        entry: rasterPage,
        stack: minWorkerStack,
    }}

    m.set(bx, eventID)

    result := pause(m, eventID)

    if result != rcOK || m.events[eventID] != signaled || len(m.workers) != 0 {
        t.Fatalf("nested owner wait returned %d with %d workers", result, len(m.workers))
    }

    if m.workerCtx != context || m.workerTIB != workerBase || m.mainSP != originalSP ||
        m.threadSlots != senderSlot || m.nestedWorkers != 0 || !m.pump.dispatch ||
        m.process.activeStack != minWorkerStack + workerOverhead || m.reg(bx) != eventID {
        t.Fatal("the posting thread replaced the suspended sender")
    }

    uc(ctxRestore(m.handle, context))

    if m.reg(bx) != marker {
        t.Fatal("the owner's saved registers were overwritten")
    }
}

// TestConsecutiveWorkerSleeps runs a loader with two one-millisecond yields
// and a polling loop that must give control back while it is still running.
func TestConsecutiveWorkerSleeps(t *testing.T) {
    //load the DosSleep address into EBX, push the delay and clean up the argument
    code := []byte{0xbb, 0, 0, 0, 0}
    sleep := []byte{0x6a, 1, 0xff, 0xd3, 0x83, 0xc4, 4}

    le.PutUint32(code[1:], traps + 2)

    for _, loop := range []bool{false, true} {
        body := append(code, sleep...)

        if loop {
            body = append(body, 0xeb, 0xf7)
        } else {
            body = append(body, sleep...)
            body = append(body, 0xc3)
        }

        m := newCallbackMachine(t, body)
        m.process.mainSuspended = true

        m.bindImports([]string{"DOSCALLS.229"})

        m.workers = []worker{{
            id:    2,
            entry: rasterPage,
            stack: 16384,
        }}

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        if loop {
            if m.Calls < 2 || m.WakeDelay() == 0 || m.Busy() {
                t.Fatal("continuous polling failed to yield to the host", m.Calls)
            }
        } else if m.Calls != 2 || m.WakeDelay() != 0 || m.threadSlots != 0 {
            t.Fatal("returned before a short loader completed", m.Calls)
        }
    }
}

// TestFrameStartupBudget checks that a frame created during the initial
// run receives its interactive allowance without exceeding the job limit.
func TestFrameStartupBudget(t *testing.T) {
    limits := manualFrameLimits()
    start := time.Now()
    m := &Machine{
        Presentation: newPresentation(),
        budget:       12000,
        deadline:     start.Add(3 * time.Second),
        jobEnd:       start.Add(2 * limits.total),
    }

    m.attachFrame(20, 0)

    if m.readAllowance != limits.read ||
        m.outputWait != limits.progress ||
        m.budget != frameCalls ||
        m.deadline.Before(start.Add(limits.action)) ||
        m.deadline.After(time.Now().Add(limits.action)) ||
        m.jobEnd.Sub(m.deadline) != limits.total - limits.action {
        t.Fatalf("first frame received %d calls and %s", m.budget, m.deadline.Sub(start))
    }

    limited := &Machine{
        Presentation: newPresentation(),
        budget:       frameCalls + 1,
        deadline:     start.Add(time.Second),
        jobEnd:       start.Add(2 * time.Second),
    }

    limited.attachFrame(21, 0)

    if limited.deadline != limited.jobEnd || limited.budget != frameCalls + 1 {
        t.Fatal("frame startup escaped its job or shortened a larger call allowance")
    }
}

// TestInputDeadline checks the single read allowance using real DosRead
// requests. Empty reads and expired jobs get no extra time.
func TestInputDeadline(t *testing.T) {
    const (
        buffer        = rasterPage
        actual        = rasterPage + 64
        chunkBytes    = dwordBytes // One guest ULONG of data per transfer.
        emptyTransfer = 0          // A zero-length request cannot extend the deadline.
    )

    m := newAPIMachine(t)
    status, handle, _ := m.Drive.openSized(`C:\IMAGE.BMP`, openActionCreateIfNew, openAccessReadWrite, 32)

    if status != rcOK {
        t.Fatalf("create input returned %d", status)
    }

    now := time.Now()
    first := now.Add(time.Minute)
    m.deadline = first
    m.jobEnd = now.Add(3 * time.Minute)
    m.readAllowance = time.Minute

    if m.dosRead(params{handle, buffer, emptyTransfer, actual}) != rcOK ||
        m.deadline != first || m.readAllowance != time.Minute {
        t.Fatal("an empty read consumed the input allowance")
    }

    for range 2 {
        if m.dosRead(params{handle, buffer, chunkBytes, actual}) != rcOK ||
            m.deadline != first.Add(time.Minute) || m.readAllowance != 0 {
            t.Fatal("a nonempty read failed to apply the allowance exactly once")
        }
    }

    m.deadline = first
    m.readAllowance = 5 * time.Minute

    m.useAllowance(now, &m.readAllowance)

    if m.deadline != m.jobEnd {
        t.Fatal("a read escaped the absolute job deadline")
    }

    m.deadline = now
    m.readAllowance = time.Minute

    m.useAllowance(first, &m.readAllowance)

    if m.deadline != now {
        t.Fatal("a late read restarted an expired job")
    }
}

// TestBatchOutput gives a long compiler pass time to grow its output file.
// Rewrites, preallocation and later interactive requests keep their own limits.
// A productive compiler can use up to six minutes on any host.
func TestBatchOutput(t *testing.T) {
    const (
        buffer          = rasterPage
        actual          = rasterPage + 64
        chunkBytes      = dwordBytes     // One guest ULONG of data per transfer.
        emptyTransfer   = 0              // A zero-length request cannot extend the deadline.
        allocationBytes = 2 * chunkBytes // Reserve room for one more write.
        firstByte       = 0              // Rewind to overwrite existing data.
    )

    m := newAPIMachine(t)
    m.canOpenModal = true
    m.resume = func() (error, bool) {
        return nil, true
    }

    status, handle, _ := m.Drive.open(`C:\UNITS.LIB`, openActionCreateIfNew, openAccessReadWrite)

    if status != rcOK {
        t.Fatalf("create output returned %d", status)
    }

    limits := batchLimits()
    start := time.Now()

    if err := m.RunBatch(); err != nil {
        t.Fatal(err)
    }

    if limits.total != 6 * time.Minute ||
        m.deadline.Before(start.Add(time.Minute)) ||
        m.deadline.After(time.Now().Add(time.Minute)) ||
        m.jobEnd.Sub(m.deadline) != limits.total - limits.action {
        t.Fatal("unexpected initial batch allowance")
    }

    now := time.Now()
    m.deadline = now.Add(time.Second)

    if m.dosWrite(params{handle, buffer, chunkBytes, actual}) != rcOK ||
        m.deadline.Before(now.Add(limits.progress)) ||
        m.deadline.After(time.Now().Add(limits.progress)) {
        t.Fatal("a growing batch output did not renew its allowance")
    }

    limit := now.Add(time.Second)
    m.deadline = limit

    if m.dosSetFilePtr(params{handle, firstByte, seekFromStart, actual}) != rcOK ||
        m.dosWrite(params{handle, buffer, chunkBytes, actual}) != rcOK ||
        m.dosSetFileSize(params{handle, allocationBytes}) != rcOK ||
        m.dosWrite(params{handle, buffer, emptyTransfer, actual}) != rcOK ||
        m.deadline != limit {
        t.Fatal("a rewrite or allocation extended the batch")
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    interactive := m.deadline

    if m.dosWrite(params{handle, buffer, allocationBytes, actual}) != rcOK || m.deadline != interactive {
        t.Fatal("an interactive write inherited the batch allowance")
    }
}

// TestOutputDeadline verifies that a write cannot restart a request or
// extend a running encoder beyond its original wall-clock and call limits.
func TestOutputDeadline(t *testing.T) {
    interval := manualFrameLimits().progress
    now := time.Now()
    m := &Machine{
        Presentation:  &Presentation{manualFrame: true},
        deadline:      now.Add(time.Second),
        jobEnd:        now.Add(interval + 10 * time.Second),
        readAllowance: time.Minute,
        outputWait:    interval,
        budget:        27,
    }

    m.extendOutputDeadline(now)

    if !m.deadline.Equal(now.Add(interval)) || m.readAllowance != 0 || m.budget != 27 {
        t.Fatal("progress did not preserve the call budget")
    }

    m.extendOutputDeadline(now.Add(20 * time.Second))

    if m.deadline != m.jobEnd {
        t.Fatal("output escaped the hard deadline")
    }

    m.deadline = now

    m.extendOutputDeadline(now.Add(time.Second))

    if m.deadline != now {
        t.Fatal("a late write restarted an expired request")
    }
}

// resumeTimedWaits follows the host timer for a yielded synchronous wait.
// A worker-only sleep must still return an idle PM frame to the caller.
func resumeTimedWaits(t *testing.T, m *Machine) {
    t.Helper()

    const budget = 2 * time.Second // Allow multiple short waits during initialization and resize.

    until := time.Now().Add(budget)

    for m.Busy() && !m.resumeAt.IsZero() {
        if m.resumeAt.After(until) || !time.Now().Before(until) {
            t.Fatal("guest did not complete its timed wait")
        }

        time.Sleep(time.Duration(m.ResumeDelay()) * time.Millisecond)

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }
}

// TestScopeRefresh runs the unmodified drawing thread through several
// sleep, paint and resize cycles. The emulated ADC supplies digital silence.
func TestScopeRefresh(t *testing.T) {
    m := loadTest(t, "mixom200.zip", "SCOPE.EXE", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    resumeTimedWaits(t, m)

    for i := range 3 {
        if delay := m.WakeDelay(); delay <= 0 || delay > 200 || m.Busy() || m.Title() != "Scope" {
            t.Fatalf("frame %d did not yield to the UI, delay %d", i, delay)
        }

        if len(m.blocked) != 1 || m.blocked[0].wake.IsZero() {
            t.Fatal("missing drawing worker")
        }

        before := m.paintSerial
        m.blocked[0].wake = time.Now().Add(-time.Second)

        if i == 1 {
            if err := m.Resize(1440, 600); err != nil {
                t.Fatal(err)
            }
        } else if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        resumeTimedWaits(t, m)

        if m.paintSerial <= before || len(m.blocked) != 1 || len(m.workers) != 0 {
            t.Fatal("worker did not repaint and return to sleep")
        }

        if i == 1 {
            marks := m.marks[m.clientHWND]

            if len(marks) != 2 || marks[1].W != 1440 || marks[1].H != 1 ||
                marks[1].Dotted || m.paintSerial - before > 1500 {
                t.Fatal("missing, truncated or duplicated scope trace", len(marks), m.paintSerial - before)
            }
        }
    }

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    resumeTimedWaits(t, m)

    if m.ExitCode != 0 || m.WakeDelay() != 0 {
        t.Fatal("timer survived exit")
    }
}

// TestLargeWorkerStackReservation accepts the original IBM GLUT stack size
// without increasing the previous process-wide reserved stack byte limit.
func TestLargeWorkerStackReservation(t *testing.T) {
    const (
        toolkitStack   = 8 << 20
        oversizedStack = toolkitStack + page
        regularStack   = 1 << 20
    )

    m := newAPIMachine(t)

    request := func(size int) int {
        return m.dosCreateThread(params{rasterPage, rasterPage, 0, createSuspended, size})
    }

    if request(oversizedStack) != rcMaxThreads || request(toolkitStack) != rcOK {
        t.Fatal("large stack bound or supported reservation failed")
    }

    first := m.word(rasterPage)

    if request(toolkitStack) != rcOK || request(regularStack) != rcMaxThreads {
        t.Fatal("aggregate stack reservation bound not enforced")
    }

    if m.killWorker(first) != rcOK || request(regularStack) != rcOK {
        t.Fatal("worker release did not return reserved capacity")
    }

    if workerBase + maxWorkerThreads * workerSlotBytes > virtualAddressLimit {
        t.Fatal("expanded worker slots cross the guest address space limit")
    }
}
