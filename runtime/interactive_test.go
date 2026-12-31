package pm

import (
    "strings"
    "testing"
    "time"
)

// waitingClient runs WinDispatchMsg from an x86 caller. The client checks
// a shared flag until the test signals completion. DosExit receives the
// procedure result, so a lost return address or register fails the test.
func waitingClient(t *testing.T) (*Machine, int) {
    t.Helper()

    const (
        dispatchSlot = 0 // WinDispatchMsg precedes DosExit in the fixture.
        exitSlot     = 1
        exitProcess  = 1  // EXIT_PROCESS
        stride       = 64 // Separate code and QMSG records within the mapped page.
        proc         = rasterPage + stride
        message      = proc + stride
        flag         = message + qmsgBytes
    )

    //push the QMSG and HAB, call WinDispatchMsg, then DosExit(EXIT_PROCESS, EAX)
    body := le.AppendUint32([]byte{0x68}, message)
    body = append(body, 0x6a, pmAnchor, 0xb8)
    body = le.AppendUint32(body, uint32(trapAddress(dispatchSlot)))
    body = append(body, 0xff, 0xd0, 0x50, 0x6a, exitProcess, 0xb8)
    body = le.AppendUint32(body, uint32(trapAddress(exitSlot)))
    body = append(body, 0xff, 0xd0, 0x0f, 0x0b)

    //mov eax,[flag], test eax,eax, jz back to the load, ret
    handler := le.AppendUint32([]byte{0xa1}, flag)
    handler = append(handler, 0x85, 0xc0, 0x74, 0xf7, 0xc3)
    m := newCallbackMachine(t, body)
    m.Image.kind = windowAPI
    m.procs[m.clientHWND] = proc

    m.bindImports([]string{"PMWIN.912", "DOSCALLS.234"})
    m.write(proc, handler)
    m.words(message, m.clientHWND, wmChar, kcChar, 'T')
    m.set(ip, rasterPage)

    return m, flag
}

// TestInteractiveResume checks that a busy callback keeps its CPU state,
// does not hold up an independent process and recovers after the notice.
func TestInteractiveResume(t *testing.T) {
    const (
        ready = 23 // Distinct nonzero result from the window procedure.
        peer  = 37 // Independent process exit status.
    )

    m, flag := waitingClient(t)
    title := m.Title()

    m.EnableInteractiveScheduling()

    if err := m.Run(); err != nil || !m.Busy() || m.Stopped() || m.depth == rootDepth {
        t.Fatalf("callback failed to yield: depth %d, error %v", m.depth, err)
    }

    other := exitTestMachine(t, peer)

    other.EnableInteractiveScheduling()

    if err := other.Run(); err != nil || !other.Stopped() || other.ExitCode != peer {
        t.Fatal("independent session blocked", err)
    }

    //simulate an overdue turn without making the test sleep
    m.interactive.since = time.Now().Add(-responseInterval)
    m.deadline = m.interactive.since

    if err := m.Run(); err != nil || !m.Busy() || m.HostTitle() == title || m.Title() != title {
        t.Fatal("missing host notice or modified guest title", m.HostTitle(), err)
    }

    m.words(flag, ready)

    if err := m.Run(); err != nil || !m.Stopped() || m.ExitCode != ready ||
        m.Busy() || m.depth != rootDepth || m.HostTitle() != title {
        t.Fatalf("callback did not resume exactly once: status %d, depth %d, error %v", m.ExitCode, m.depth, err)
    }
}

// TestInteractiveCancellation closes a spinning guest without executing the
// callback again. Unattended hosts must still enforce their original limit.
func TestInteractiveCancellation(t *testing.T) {
    m, _ := waitingClient(t)

    m.EnableInteractiveScheduling()

    if err := m.Run(); err != nil || !m.Busy() {
        t.Fatal("callback did not yield", err)
    }

    m.Close()

    if !m.Stopped() || m.Busy() || m.depth != rootDepth {
        t.Fatal("close did not unwind the interrupted callback")
    }

    batch, _ := waitingClient(t)

    if err := batch.Run(); err == nil || !strings.Contains(err.Error(), "budget") || !batch.Stopped() {
        t.Fatal("unattended execution lost its CPU limit", err)
    }
}

// TestInteractiveWorkerInput verifies that a busy compute thread does not
// take the owner's input queue with it, including on a single guest CPU.
func TestInteractiveWorkerInput(t *testing.T) {
    const (
        getSlot     = 0 // WinGetMsg and DosExit in the fixture's import table.
        exitSlot    = 1
        exitProcess = 1                   // EXIT_PROCESS
        workerCode  = rasterPage + page / 4 // Below the QMSG and above the main routine.
        threadID    = workerCode + dwordBytes
        accepted    = 43 // A distinct process exit code after an input message.
        maxResumes  = 16 // Allow intermediate CPU polling on slower hosts.
    )

    //wait for any message, then terminate with the chosen status
    body := []byte{0x6a, queueAny, 0x6a, queueAny, 0x6a, nullHandle, 0x68}
    body = le.AppendUint32(body, queueQMSG)
    body = append(body, 0x6a, pmAnchor, 0xb8)
    body = le.AppendUint32(body, uint32(trapAddress(getSlot)))
    body = append(body, 0xff, 0xd0, 0x6a, accepted, 0x6a, exitProcess, 0xb8)
    body = le.AppendUint32(body, uint32(trapAddress(exitSlot)))
    body = append(body, 0xff, 0xd0, 0x0f, 0x0b)

    for _, processors := range []int{SingleProcessor, DefaultProcessors()} {
        m := newCallbackMachine(t, body)
        m.Image.kind = windowAPI
        m.AsyncWorkers = true

        if err := m.SetProcessors(processors); err != nil {
            t.Fatal(err)
        }

        m.EnableInteractiveScheduling()
        m.bindImports([]string{queueGet, "DOSCALLS.234"})
        m.write(workerCode, []byte{0xeb, 0xfe}) // A worker that jumps to itself.
        m.set(ip, rasterPage)

        request := params{threadID, workerCode, unusedParam, createStackCommitted, minWorkerStack}

        if status := m.enqueueWorker(request); status != rcOK {
            t.Fatal("worker setup", status)
        }

        for range maxResumes {
            if err := m.Run(); err != nil {
                t.Fatal(err)
            }

            if !m.Busy() {
                break
            }
        }

        if !m.BackgroundReady() || m.WakeDelay() != nextTurn {
            t.Fatalf("%d processors: no idle input turn during worker execution", processors)
        }

        m.post(event{m.clientHWND, queueTagA})

        if err := m.Run(); err != nil || !m.Stopped() || m.ExitCode != accepted ||
            m.word(queueID) != queueTagA || m.BackgroundReady() {
            t.Fatalf("%d processors: input lost, exit %d, error %v", processors, m.ExitCode, err)
        }
    }
}

// TestInteractiveCallLimit uses only a single import per turn. The host can
// resume the callback after dispatch without repeating its original message.
func TestInteractiveCallLimit(t *testing.T) {
    const (
        dispatchCalls = 1  // Consume the entire first allowance in WinDispatchMsg.
        status        = 71 // Shared value returned by the fixture's client procedure.
    )

    m, flag := waitingClient(t)

    m.EnableInteractiveScheduling()
    m.words(flag, status)

    limits := runLimits{action: responseInterval}

    if err := m.run(limits, dispatchCalls, interactiveInstructions); err != nil ||
        !m.Busy() || m.Calls != dispatchCalls {
        t.Fatalf("lost call boundary at %d imports: %v", m.Calls, err)
    }

    if err := m.Run(); err != nil || !m.Stopped() || m.ExitCode != status || m.Busy() {
        t.Fatalf("resume returned %d: %v", m.ExitCode, err)
    }
}
