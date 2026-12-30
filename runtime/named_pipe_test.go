package pm

import (
    "bytes"
    "testing"
    "time"
)

// The guest scratch page contains two alternate spellings, independent
// handle and result fields, and a payload large enough for a packed PIPEINFO.
const (
    pipeTestName      = rasterPage
    pipeTestNameBytes = 64
    pipeTestAlternate = pipeTestName + pipeTestNameBytes
    pipeTestServer    = pipeTestAlternate + pipeTestNameBytes
    pipeTestClient    = pipeTestServer + dwordBytes
    pipeTestAction    = pipeTestClient + dwordBytes
    pipeTestCount     = pipeTestAction + dwordBytes
    pipeTestAvailable = pipeTestCount + dwordBytes
    pipeTestState     = pipeTestAvailable + dwordBytes
    pipeTestData      = pipeTestState + dwordBytes
    pipeTestBytes     = 128
    pipeTestDuplex    = 0x4002 // NP_NOWRITEBEHIND and NP_ACCESS_DUPLEX.
    pipeTestMode      = pipeNoWait | testPipeInstances
    pipeTestOpen      = openAccessReadWrite | openShareDenyNone
    pipeTestOutput    = 11 // Different buffer sizes expose transposed PIPEINFO fields.
    pipeTestInput     = 17
    pipeTestTimeout   = 250 // Guest milliseconds.
)

// newPipeMachine prepares a process without a prelinked tool or host pipe.
func newPipeMachine(t testing.TB) *Machine {
    t.Helper()

    m := newAPIMachine(t)

    m.putText(pipeTestName, "/pipe/exchange", pipeTestNameBytes)
    m.putText(pipeTestAlternate, "\\PIPE\\EXCHANGE", pipeTestNameBytes)

    return m
}

// newTestServer creates a private duplex server with the indicated state.
func newTestServer(t *testing.T, m *Machine, mode int) int {
    t.Helper()

    rc := callOrdinal(t, m, "DOSCALLS.243", pipeTestName, pipeTestServer, pipeTestDuplex,
        mode, pipeTestOutput, pipeTestInput, pipeTestTimeout)

    if rc != rcOK {
        t.Fatalf("DosCreateNPipe returned %d", rc)
    }

    return m.word(pipeTestServer)
}

// openTestPipe opens an existing endpoint with no creation or replacement.
func openTestPipe(m *Machine, name, access int) int {
    return m.dosOpen(params{name, pipeTestClient, pipeTestAction, 0, 0, openActionOpenIfExists, access})
}

// connectTestPipe accepts one client after a nonblocking connect probe.
func connectTestPipe(t *testing.T, m *Machine, server int) int {
    t.Helper()

    if m.dosConnectNPipe(params{server}) != rcPipeNotConnected ||
        openTestPipe(m, pipeTestAlternate, pipeTestOpen) != rcOK ||
        m.word(pipeTestAction) != fileExisted ||
        m.dosConnectNPipe(params{server}) != rcOK {
        t.Fatal("could not establish private pipe")
    }

    return m.word(pipeTestClient)
}

// checkTestPipeState peeks without consuming data. The OS/2 AVAILDATA
// record packs the overall and current message lengths into separate words.
func checkTestPipeState(t *testing.T, m *Machine, handle, state, available, message int) {
    t.Helper()

    rc := callOrdinal(t, m, "DOSCALLS.244", handle, pipeTestData, pipeTestBytes, pipeTestCount,
        pipeTestAvailable, pipeTestState)

    if rc != rcOK || m.word(pipeTestState) != state ||
        m.word(pipeTestAvailable) != available | message << wordBits {
        t.Fatalf("DosPeekNPipe returned %d, state %d, available %#x", rc,
            m.word(pipeTestState), m.word(pipeTestAvailable))
    }
}

// TestNamedPipeValidation rejects invalid modes, nonlocal names, output
// addresses and pre-listen clients before allocating or attaching handles.
func TestNamedPipeValidation(t *testing.T) {
    const (
        noInstances  = 0                     // Reserved ICount on the first instance.
        reservedOpen = 0x8000                // High bit of the open word must be clear.
        reservedMode = 0x0200                // Undefined read mode.
        impossible   = rasterPage + page - 1 // Second byte is unmapped.
    )

    m := newPipeMachine(t)
    invalid := []params{
        {pipeTestName, pipeTestServer, pipeTestDuplex, noInstances},
        {pipeTestName, pipeTestServer, pipeTestDuplex, pipeTestMode | pipeReadMessage},
        {pipeTestName, pipeTestServer, pipeTestDuplex, pipeTestMode | reservedMode},
        {pipeTestName, pipeTestServer, pipeTestDuplex | reservedOpen, pipeTestMode},
    }

    for _, p := range invalid {
        if rc := m.dosCreateNPipe(p); rc != rcInvalidParameter {
            t.Fatalf("invalid pipe mode %#x/%#x returned %d", p[2], p[3], rc)
        }
    }

    names := []string{
        "", "child", "/pipe/", "/pipe/./test", "\\PIPE\\..\\C",
        "/pipe/C:drive", "//remote/PIPE/name", "\\\\REMOTE\\PIPE\\NAME",
    }

    for _, name := range names {
        m.putText(pipeTestAlternate, name, pipeTestNameBytes)

        if m.dosCreateNPipe(params{pipeTestAlternate, pipeTestServer, pipeTestDuplex, pipeTestMode}) != rcPathNotFound ||
            m.dosWaitNPipe(params{pipeTestAlternate, semIndefinite}) != rcBadPipe ||
            len(m.pipes) != 0 {
            t.Fatalf("accepted invalid or nonlocal name %q", name)
        }
    }

    if m.dosCreateNPipe(params{pipeTestName, impossible, pipeTestDuplex, pipeTestMode}) != rcInvalidAddress ||
        len(m.pipes) != 0 {
        t.Fatal("creation allocated an unreachable handle")
    }

    server := newTestServer(t, m, pipeTestMode)
    other := newPipeMachine(t)

    if openTestPipe(other, pipeTestName, pipeTestOpen) != rcFileNotFound ||
        other.dosWaitNPipe(params{pipeTestName, semIndefinite}) != rcFileNotFound ||
        openTestPipe(m, pipeTestName, pipeTestOpen) != rcPipeBusy ||
        m.dosCreateNPipe(params{pipeTestName, pipeTestServer, pipeTestDuplex, pipeTestMode}) != rcPipeBusy {
        t.Fatal("cross-process access, premature connection or instance overflow")
    }

    checkTestPipeState(t, m, server, pipeDisconnected, 0, 0)

    if m.dosConnectNPipe(params{server}) != rcPipeNotConnected ||
        m.dosOpen(params{pipeTestName, impossible, pipeTestAction, 0, 0, openActionOpenIfExists, pipeTestOpen}) != rcInvalidAddress {
        t.Fatal("bad output claimed a connection")
    }

    checkTestPipeState(t, m, server, pipeListening, 0, 0)
}

// TestNamedPipeInfo checks exact packed sizes, partial buffers, metadata,
// instance counts, and independent mode changes through the Toolkit ordinals.
func TestNamedPipeInfo(t *testing.T) {
    const (
        multiple  = 2    // Two server instances.
        info      = 1    // PIPEINFO
        clientID  = 2    // Local peer ID is a zero ULONG.
        invalid   = 3    // First unsupported information level.
        localPipe = 2    // HANDTYPE_PIPE
        shortSize = 5    // Two USHORTs and only the first BYTE fit.
        guard     = 0xcc // Detect a write beyond the requested prefix.
    )

    m := newPipeMachine(t)
    server := newTestServer(t, m, pipeNoWait | multiple)
    other := newTestServer(t, m, pipeTestMode)
    client := connectTestPipe(t, m, server)
    name := []byte("\\PIPE\\EXCHANGE")
    expected := append([]byte{pipeTestOutput, 0, pipeTestInput, 0, multiple, multiple, byte(len(name))}, name...)
    expected = append(expected, stringTerminator)

    for _, handle := range []int{server, client, other} {
        m.write(pipeTestData, bytes.Repeat([]byte{guard}, pipeTestBytes))

        if callOrdinal(t, m, "DOSCALLS.248", handle, info, pipeTestData, shortSize) != rcBufferOverflow ||
            !bytes.Equal(m.read(pipeTestData, shortSize), expected[:shortSize]) ||
            m.read(pipeTestData + shortSize, 1)[0] != guard {
            t.Fatal("short PIPEINFO overwrote its boundary")
        }

        if callOrdinal(t, m, "DOSCALLS.248", handle, info, pipeTestData, len(expected)) != rcOK ||
            !bytes.Equal(m.read(pipeTestData, len(expected)), expected) ||
            m.read(pipeTestData + len(expected), 1)[0] != guard {
            t.Fatalf("PIPEINFO bytes %x", m.read(pipeTestData, len(expected)))
        }

        if callOrdinal(t, m, "DOSCALLS.248", handle, clientID, pipeTestData, dwordBytes) != rcOK ||
            m.word(pipeTestData) != nullHandle ||
            callOrdinal(t, m, "DOSCALLS.248", handle, invalid, pipeTestData, dwordBytes) != rcInvalidLevel ||
            callOrdinal(t, m, "DOSCALLS.224", handle, pipeTestState, pipeTestAvailable) != rcOK ||
            m.word(pipeTestState) != localPipe || m.word(pipeTestAvailable) != 0 {
            t.Fatal("bad local handle classification")
        }
    }

    if callOrdinal(t, m, "DOSCALLS.250", client, pipeReadMessage) != rcInvalidParameter ||
        callOrdinal(t, m, "DOSCALLS.250", client, pipeServer) != rcInvalidParameter ||
        callOrdinal(t, m, "DOSCALLS.250", client, pipeNoWait) != rcOK ||
        m.dosQueryNPHState(params{client, pipeTestState}) != rcOK ||
        m.word(pipeTestState) != pipeNoWait | multiple {
        t.Fatal("invalid client read or blocking mode")
    }

    if m.dosClose(params{other}) != rcOK ||
        m.dosQueryNPipeInfo(params{other, info, pipeTestData, pipeTestBytes}) != rcBadPipe ||
        m.dosSetNPHState(params{other, pipeNoWait}) != rcBadPipe {
        t.Fatal("stale named pipe handle")
    }
}

// writeTestPipe writes data using a real guest buffer and checks the count.
func writeTestPipe(t *testing.T, m *Machine, handle int, text string, want int) {
    t.Helper()

    m.write(pipeTestData, []byte(text))

    rc := callOrdinal(t, m, "DOSCALLS.282", handle, pipeTestData, len(text), pipeTestCount)

    if rc != rcOK || m.word(pipeTestCount) != want {
        t.Fatalf("pipe write %q returned %d, %d bytes", text, rc, m.word(pipeTestCount))
    }
}

// readTestPipe checks both the guest result and exactly the bytes transferred.
func readTestPipe(t *testing.T, m *Machine, handle, capacity, code int, want string) {
    t.Helper()

    rc := callOrdinal(t, m, "DOSCALLS.281", handle, pipeTestData, capacity, pipeTestCount)
    got := m.word(pipeTestCount)

    if rc != code || got != len(want) || string(m.read(pipeTestData, got)) != want {
        t.Fatalf("pipe read returned %d, %d bytes, expected %d and %q", rc, got, code, want)
    }
}

// TestNamedPipeDuplex verifies that each side reads only its peer's data.
// The last close leaves the opposite endpoint readable until it drains.
func TestNamedPipeDuplex(t *testing.T) {
    const (
        request   = "request"
        response  = "reply"
        duplicate = 0xffffffff // Allocate an unused handle.
    )

    m := newPipeMachine(t)
    server := newTestServer(t, m, pipeTestMode)
    client := connectTestPipe(t, m, server)

    if m.dosConnectNPipe(params{client}) != rcBadPipe ||
        m.dosDisconnectNPipe(params{client}) != rcBadPipe ||
        m.dosSetNPHState(params{client, pipeNoWait}) != rcOK {
        t.Fatal("client state change exposed server privileges")
    }

    writeTestPipe(t, m, client, request, len(request))
    readTestPipe(t, m, client, pipeTestBytes, rcNoData, "")
    checkTestPipeState(t, m, server, pipeConnected, len(request), 0)
    readTestPipe(t, m, server, pipeTestBytes, rcOK, request)
    writeTestPipe(t, m, server, response, len(response))
    readTestPipe(t, m, server, pipeTestBytes, rcNoData, "")
    readTestPipe(t, m, client, pipeTestBytes, rcOK, response)

    m.words(pipeTestClient, duplicate)

    if m.dosDupHandle(params{client, pipeTestClient}) != rcOK || m.dosClose(params{client}) != rcOK {
        t.Fatal("failed to duplicate the client")
    }

    alias := m.word(pipeTestClient)

    writeTestPipe(t, m, alias, request, len(request))

    if m.dosClose(params{alias}) != rcOK ||
        m.dosConnectNPipe(params{server}) != rcBrokenPipe ||
        m.dosWrite(params{server, pipeTestData, len(response), pipeTestCount}) != rcBrokenPipe {
        t.Fatal("server did not observe last client close")
    }

    checkTestPipeState(t, m, server, pipeClosing, len(request), 0)
    readTestPipe(t, m, server, pipeTestBytes, rcOK, request)
    readTestPipe(t, m, server, pipeTestBytes, rcOK, "")

    if m.dosDisconnectNPipe(params{server}) != rcOK {
        t.Fatal("could not acknowledge client close")
    }

    client = connectTestPipe(t, m, server)

    if m.dosDisconnectNPipe(params{server}) != rcOK ||
        m.dosQueryNPHState(params{client, pipeTestState}) != rcBadPipe ||
        m.dosClose(params{client}) != rcOK || m.dosClose(params{client}) != rcInvalidHandle ||
        m.dosClose(params{server}) != rcOK || len(m.pipes) != 0 {
        t.Fatal("forced disconnect did not leave exactly one close for the client")
    }
}

// TestNamedPipeMessages checks byte and message reads on the same queue,
// partial messages, hidden header lengths and nonblocking backpressure.
func TestNamedPipeMessages(t *testing.T) {
    const (
        first     = "first"
        second    = "two"
        partial   = 2     // Split the first message after two bytes.
        headers   = 4     // Two USHORT message headers.
        remaining = "rst" // Unread first-message suffix.
    )

    m := newPipeMachine(t)
    server := newTestServer(t, m, pipeTestMode | pipeTypeMessage | pipeReadMessage)
    client := connectTestPipe(t, m, server)

    writeTestPipe(t, m, client, first, len(first))
    writeTestPipe(t, m, client, second, len(second))
    checkTestPipeState(t, m, server, pipeConnected, len(first) + len(second) + headers, len(first))

    if m.word(pipeTestCount) != len(first) || string(m.read(pipeTestData, len(first))) != first {
        t.Fatal("peek crossed a message boundary")
    }

    readTestPipe(t, m, server, partial, rcMoreData, first[:partial])
    checkTestPipeState(t, m, server, pipeConnected, len(remaining) + len(second) + headers, len(remaining))
    readTestPipe(t, m, server, pipeTestBytes, rcOK, remaining)
    readTestPipe(t, m, server, pipeTestBytes, rcOK, second)

    writeTestPipe(t, m, server, first, len(first))
    writeTestPipe(t, m, server, second, 0)
    readTestPipe(t, m, client, partial, rcOK, first[:partial])
    writeTestPipe(t, m, server, second, len(second))
    readTestPipe(t, m, client, pipeTestBytes, rcOK, remaining + second)

    if m.dosWrite(params{server, pipeTestData, 0, pipeTestCount}) != rcInvalidParameter {
        t.Fatal("zero-length message occupied the queue")
    }
}

// TestNamedPipeWaits checks the default deadline, timeout expiration,
// suspension and a blocked flush without polling a physical clock.
func TestNamedPipeWaits(t *testing.T) {
    const (
        waiter         = pmThreadID + 1
        serverWorker   = waiter + 1
        defaultTimeout = 0 // DosWaitNPipe uses the first server's timeout.
        payload        = "ready"
    )

    m := newPipeMachine(t)
    server := newTestServer(t, m, pipeTestMode)
    m.workerID = waiter
    before := time.Now()

    if m.dosWaitNPipe(params{pipeTestName, defaultTimeout}) != wait ||
        m.pendingPipe == nil ||
        m.pendingPipe.deadline.Before(before.Add(pipeTestTimeout * time.Millisecond)) {
        t.Fatal("default wait did not park with the instance deadline")
    }

    deadline := m.pendingPipe.deadline
    m.blocked = []worker{{id: waiter, pipe: m.pendingPipe, suspended: true}}
    m.workerID, m.pendingPipe = mainThreadID, nil

    m.expireSemaphoreWaits(deadline)

    if len(m.workers) != 0 || len(m.blocked) != 1 || m.blocked[0].waitCode != rcSemTimeout ||
        m.blocked[0].pipe != nil {
        t.Fatal("expired pipe wait lost suspension or completion status")
    }

    m.blocked = nil
    client := connectTestPipe(t, m, server)
    m.workerID = serverWorker

    writeTestPipe(t, m, server, payload, len(payload))

    if m.dosResetBuffer(params{server}) != wait || m.pendingPipe == nil {
        t.Fatal("pipe flush ignored unread data")
    }

    m.blocked = []worker{{id: serverWorker, pipe: m.pendingPipe}}
    m.workerID, m.pendingPipe = mainThreadID, nil

    readTestPipe(t, m, client, len(payload) - 1, rcOK, payload[:len(payload) - 1])

    if len(m.workers) != 0 || len(m.blocked) != 1 {
        t.Fatal("short read prematurely completed a flush")
    }

    readTestPipe(t, m, client, pipeTestBytes, rcOK, payload[len(payload) - 1:])

    if len(m.workers) != 1 || len(m.blocked) != 0 || m.workers[0].waitCode != rcOK ||
        m.dosResetBuffer(params{server}) != rcOK {
        t.Fatal("full read failed to complete the flush")
    }
}

// TestNamedPipeReconnect ensures that an old request cannot send to or
// consume from a replacement client that arrived before worker dispatch.
func TestNamedPipeReconnect(t *testing.T) {
    const (
        blockingMode     = 0 // NP_WAIT and NP_READMODE_BYTE.
        readWorker       = pmThreadID + 1
        writeWorker      = readWorker + 1
        payload          = "replacement"
        blocked          = "old"
        waitingTransfers = 2 // The blocked reader and writer both wake.
    )

    m := newPipeMachine(t)
    server := newTestServer(t, m, pipeTestMode)

    connectTestPipe(t, m, server)

    if m.dosSetNPHState(params{server, blockingMode}) != rcOK {
        t.Fatal("failed to select blocking mode")
    }

    writeTestPipe(t, m, server, payload, len(payload))

    m.workerID = writeWorker

    m.write(pipeTestData, []byte(blocked))

    if m.dosWrite(params{server, pipeTestData, len(blocked), pipeTestCount}) != wait ||
        m.pendingPipe == nil {
        t.Fatal("full queue failed to block")
    }

    m.blocked = []worker{{id: writeWorker, pipe: m.pendingPipe}}
    m.pendingPipe = nil
    m.workerID = readWorker

    if m.dosRead(params{server, pipeTestData, pipeTestBytes, pipeTestCount}) != wait ||
        m.pendingPipe == nil {
        t.Fatal("empty queue failed to block")
    }

    m.blocked = append(m.blocked, worker{id: readWorker, pipe: m.pendingPipe})
    m.workerID, m.pendingPipe = mainThreadID, nil

    if m.dosSetNPHState(params{server, pipeNoWait}) != rcPipeBusy ||
        m.dosDisconnectNPipe(params{server}) != rcOK ||
        m.dosSetNPHState(params{server, pipeNoWait}) != rcOK ||
        len(m.workers) != waitingTransfers {
        t.Fatal("blocked transfers survived disconnect")
    }

    client := connectTestPipe(t, m, server)

    writeTestPipe(t, m, client, payload, len(payload))

    for _, w := range m.workers {
        if w.pipeRetry == nil {
            t.Fatal("lost original pipe identity")
        }

        code, done := m.interruptedPipeTransfer(w.pipeRetry)

        if !done || w.id == writeWorker && code != rcBrokenPipe ||
            w.id == readWorker && (code != rcOK || m.word(pipeTestCount) != 0) {
            t.Fatalf("stale transfer %d returned %d", w.id, code)
        }
    }

    readTestPipe(t, m, server, pipeTestBytes, rcOK, payload)
    checkTestPipeState(t, m, client, pipeConnected, 0, 0)
}

// TestNamedPipeDirections checks direction-specific access and verifies
// that failure does not claim the client slot or alter the buffered bytes.
func TestNamedPipeDirections(t *testing.T) {
    const (
        incompatible = openShareDenyNone | openAccessReadOnly
        payload      = "bytes"
        badBuffer    = rasterPage + page - 1 // First byte is valid, the rest are not.
    )

    m := newPipeMachine(t)

    if m.dosCreateNPipe(params{pipeTestName, pipeTestServer, testPipeInbound, pipeTestMode}) != rcOK {
        t.Fatal("inbound create failed")
    }

    server := m.word(pipeTestServer)

    if m.dosConnectNPipe(params{server}) != rcPipeNotConnected ||
        openTestPipe(m, pipeTestName, incompatible) != rcAccessDenied ||
        openTestPipe(m, pipeTestName, testPipeOpen) != rcOK {
        t.Fatal("bad inbound access")
    }

    client := m.word(pipeTestClient)

    if m.dosRead(params{client, pipeTestData, pipeTestBytes, pipeTestCount}) != rcAccessDenied ||
        m.dosWrite(params{server, pipeTestData, len(payload), pipeTestCount}) != rcAccessDenied ||
        m.dosPeekNPipe(params{client, pipeTestData, pipeTestBytes, pipeTestCount, pipeTestAvailable, pipeTestState}) != rcAccessDenied ||
        m.dosWrite(params{client, badBuffer, len(payload), pipeTestCount}) != rcInvalidAddress {
        t.Fatal("invalid transfer accepted")
    }

    writeTestPipe(t, m, client, payload, len(payload))

    if m.dosRead(params{server, badBuffer, len(payload), pipeTestCount}) != rcInvalidAddress {
        t.Fatal("bad output accepted")
    }

    readTestPipe(t, m, server, pipeTestBytes, rcOK, payload)
}

// TestNamedPipeWakeBeforeRetry keeps a completed main-thread request
// independent of the next change to the same pipe before dispatch resumes.
func TestNamedPipeWakeBeforeRetry(t *testing.T) {
    const (
        helper      = pmThreadID + 1
        payload     = "drain"
        replacement = "another"
    )

    t.Run("flush", func(t *testing.T) {
        m := newPipeMachine(t)
        server := newTestServer(t, m, pipeTestMode)
        client := connectTestPipe(t, m, server)

        writeTestPipe(t, m, server, payload, len(payload))

        if m.dosResetBuffer(params{server}) != wait {
            t.Fatal("flush returned before the client read the data")
        }

        m.workerID = helper

        readTestPipe(t, m, client, pipeTestBytes, rcOK, payload)
        writeTestPipe(t, m, server, replacement, len(replacement))

        m.workerID = mainThreadID

        if rc := m.dosResetBuffer(params{server}); rc != rcOK {
            t.Fatalf("flush restarted after completion: %d", rc)
        }

        checkTestPipeState(t, m, client, pipeConnected, len(replacement), 0)
    })

    t.Run("listen", func(t *testing.T) {
        m := newPipeMachine(t)
        server := newTestServer(t, m, testPipeInstances)

        if m.dosConnectNPipe(params{server}) != wait {
            t.Fatal("connect failed to park")
        }

        m.workerID = helper

        if openTestPipe(m, pipeTestAlternate, pipeTestOpen) != rcOK ||
            m.dosClose(params{m.word(pipeTestClient)}) != rcOK {
            t.Fatal("failed to open and close the client")
        }

        m.workerID = mainThreadID

        if rc := m.dosConnectNPipe(params{server}); rc != rcOK {
            t.Fatalf("later close changed a completed connect: %d", rc)
        }
    })

    t.Run("availability", func(t *testing.T) {
        m := newPipeMachine(t)
        server := newTestServer(t, m, pipeTestMode)
        request := params{pipeTestName, semIndefinite}

        if m.dosWaitNPipe(request) != wait {
            t.Fatal("unexpected available listener")
        }

        m.workerID = helper

        connectTestPipe(t, m, server)

        m.workerID = mainThreadID

        if rc := m.dosWaitNPipe(request); rc != rcOK {
            t.Fatalf("availability was lost when the waiting client resumed: %d", rc)
        }

        if rc := m.dosWaitNPipe(request); rc != wait {
            t.Fatalf("a new wait reused the previous notification: %d", rc)
        }
    })
}

// TestNamedPipeMainWait covers a worker changing the mode while the initial
// thread is blocked on the same endpoint. Only its peer can change freely.
func TestNamedPipeMainWait(t *testing.T) {
    const (
        changer = pmThreadID + 1
        reply   = "ok"
    )

    m := newPipeMachine(t)
    server := newTestServer(t, m, pipeTestMode)
    client := connectTestPipe(t, m, server)

    if m.dosRead(params{client, pipeTestData, pipeTestBytes, pipeTestCount}) != wait ||
        m.mainPipe == nil {
        t.Fatal("initial read did not park")
    }

    m.workerID = changer

    if m.dosSetNPHState(params{client, pipeNoWait}) != rcPipeBusy ||
        m.dosSetNPHState(params{server, pipeNoWait}) != rcOK {
        t.Fatal("mode change ignored the initial thread or blocked its peer")
    }

    writeTestPipe(t, m, server, reply, len(reply))

    m.workerID = mainThreadID

    readTestPipe(t, m, client, pipeTestBytes, rcOK, reply)

    m.mainPipe = nil

    if m.dosSetNPHState(params{client, pipeNoWait}) != rcOK {
        t.Fatal("a completed read still blocked a mode change")
    }
}
