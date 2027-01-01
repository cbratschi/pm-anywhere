package pm

import "testing"

// The callback occupies the first half of rasterPage. REQUESTDATA has two
// ULONGs, followed here by separate output buffers for the other arguments.
const (
    queueTestHandle  = 7 // A synthetic process-local HQUEUE.
    queueTestRequest = rasterPage + page / 2
    queueTestEvent   = queueTestRequest + dwordBytes
    queueTestLength  = queueTestEvent + dwordBytes
    queueTestAddress = queueTestLength + dwordBytes
    queueTestElement = queueTestAddress + dwordBytes
    queueTestResult  = queueTestElement + dwordBytes
    queueTestThread  = queueTestResult + dwordBytes
    queueTestPending = 0xfeed // APIRET sentinel until execution passes the import.
    queueTestMessage = 0x1234 // Writer's application-defined request code.
)

// queueReader builds a tiny flat guest calling a blocking QUECALLS import,
// storing its APIRET in memory and returning to the thread's exit sentinel.
func queueReader(t *testing.T, peek bool) *Machine {
    t.Helper()

    const (
        slot        = 0    // The fixture has exactly one import.
        first       = 0    // DosReadQueue selects the head of the FIFO.
        storeResult = 0xa3 // MOV moffs32, EAX.
    )

    element := first
    name := "QUECALLS.9"

    if peek {
        element = queueTestElement
        name = "QUECALLS.13"
    }

    code := glTestAppendFastCall(
        nil, slot, queueTestHandle, queueTestRequest, queueTestLength,
        queueTestAddress, element, dcwwWait, nullPointer, nullHandle,
    )
    code = append(code, storeResult)
    code = le.AppendUint32(code, queueTestResult)
    m := newCallbackMachine(t, append(code, nearReturn))

    m.bindImports([]string{name})

    m.queues = queueTable{queueTestHandle: {owner: m}}

    m.words(queueTestResult, queueTestPending)

    return m
}

// TestQueueMainWait verifies a real read and peek, including a completely
// idle host turn. No output or instruction should change while blocked.
func TestQueueMainWait(t *testing.T) {
    const oneEntry = 1 // Peeking leaves the only message on the queue.

    for _, peek := range []bool{false, true} {
        m := queueReader(t, peek)

        m.set(ip, rasterPage)
        m.words(m.reg(sp), traps)

        if err := m.Run(); err != nil || m.Stopped() || m.mainReadQueue == nil {
            t.Fatal("did not block", err)
        }

        calls := m.Calls
        pc := m.reg(ip)

        if err := m.Run(); err != nil || m.Calls != calls || m.reg(ip) != pc ||
            m.word(queueTestResult) != queueTestPending || m.WakeDelay() != noWake {
            t.Fatal("polled an idle queue", err)
        }

        if rc := m.dosWriteQueue(params{queueTestHandle, queueTestMessage}); rc != rcOK ||
            m.WakeDelay() != nextTurn {
            t.Fatal("writer did not wake the queue", rc)
        }

        if err := m.Run(); err != nil || !m.Stopped() || m.word(queueTestResult) != rcOK ||
            m.word(queueTestEvent) != queueTestMessage || m.mainReadQueue != nil {
            t.Fatal("did not finish the pending import", err)
        }

        entries := m.queues[queueTestHandle].entries

        if peek {
            if len(entries) != oneEntry || m.word(queueTestElement) != entries[0].id {
                t.Fatal("peek removed the message or lost its element code")
            }
        } else if len(entries) != 0 {
            t.Fatal("read left a duplicate message")
        }
    }
}

// TestQueueWorkerWait checks both possible wakeups and verifies that a
// queue notification cannot cancel an independent DosSuspendThread.
func TestQueueWorkerWait(t *testing.T) {
    const (
        oneReader      = 1
        unusedArgument = 0 // The synthetic entry point ignores its argument.
    )

    for _, closeQueue := range []bool{false, true} {
        m := queueReader(t, false)
        m.process.mainSuspended = true
        request := params{queueTestThread, rasterPage, unusedArgument, createStackCommitted, minWorkerStack}

        if rc := m.enqueueWorker(request); rc != rcOK {
            t.Fatal("create worker", rc)
        }

        if err := m.Run(); err != nil || len(m.blocked) != oneReader || m.pendingReadQueue != nil {
            t.Fatal("worker did not park its queue call", err)
        }

        id := m.word(queueTestThread)

        if m.suspendWorker(id) != rcOK || m.resumeWorker(id) != rcOK ||
            len(m.workers) != 0 || m.suspendWorker(id) != rcOK {
            t.Fatal("resuming the thread also resumed an empty queue")
        }

        want := rcOK

        if closeQueue {
            if rc := m.dosCloseQueue(params{queueTestHandle}); rc != rcOK {
                t.Fatal("close queue", rc)
            }

            want = rcQueueInvalidHandle
        } else if rc := m.dosWriteQueue(params{queueTestHandle, queueTestMessage}); rc != rcOK {
            t.Fatal("write queue", rc)
        }

        if len(m.workers) != 0 || m.resumeWorker(id) != rcOK || len(m.workers) != oneReader {
            t.Fatal("suspended reader lost its wakeup")
        }

        if err := m.Run(); err != nil || m.word(queueTestResult) != want || m.hasWorker(id) {
            t.Fatal("worker did not return from its original call", m.word(queueTestResult), err)
        }
    }
}
