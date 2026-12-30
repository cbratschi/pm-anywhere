package pm

import "testing"

// testMux creates a muxwait from two application-provided SEMRECORDs.
// Keep its output and the user key separate from the live pipe buffers.
func testMux(t *testing.T, m *Machine, mode int, records ...int) int {
    t.Helper()

    const (
        address     = pipeTestData + pipeTestBytes
        out         = address + muxLimit * muxRecordBytes
        recordWords = 2 // HSEM and ulUser.
    )

    m.words(address, records...)

    rc := callOrdinal(t, m, "DOSCALLS.337", nullPointer, out, len(records) / recordWords, address, mode)

    if rc != rcOK {
        t.Fatal("DosCreateMuxWaitSem", rc)
    }

    return m.word(out)
}

// TestMuxPipeEvents exercises the EMX pattern of waiting for both a
// keyboard event and a pipe. Resetting an event must preserve latched
// wakeups, queued bytes and the state of the other member.
func TestMuxPipeEvents(t *testing.T) {
    const (
        keyboardKey  = 0x4321 // Distinct opaque SEMRECORD keys.
        pipeKey      = 0x8765
        tag          = 0x1234 // Independent PIPESEMSTATE key.
        key          = pipeTestAvailable
        packet       = "read"
        oneRecord    = 6             // Two UCHARs and two USHORTs in PIPESEMSTATE.
        dataAndSpace = 3 * oneRecord // RDATA, WSPACE and EOI.
    )

    m := newPipeMachine(t)
    server := newTestServer(t, m, pipeTestMode)
    client := connectTestPipe(t, m, server)

    if m.dosCreateEventSem(params{nullPointer, pipeTestState}) != rcOK ||
        m.dosCreateEventSem(params{nullPointer, pipeTestCount}) != rcOK {
        t.Fatal("failed to create event semaphores")
    }

    keyboard, event := m.word(pipeTestState), m.word(pipeTestCount)
    mux := testMux(t, m, muxAny, keyboard, keyboardKey, event, pipeKey)
    request := params{mux, semIndefinite, key}

    if callOrdinal(t, m, "DOSCALLS.251", server, event, tag) != rcOK ||
        m.dosWaitMuxWaitSem(request) != rcOK || m.word(key) != pipeKey ||
        m.dosResetEventSem(params{event, pipeTestState}) != rcOK {
        t.Fatal("writable endpoint did not signal the set")
    }

    if m.dosWaitMuxWaitSem(request) != wait || m.dosCloseMuxWaitSem(params{mux}) != rcSemBusy {
        t.Fatal("a waiter lost ownership of its muxwait")
    }

    writeTestPipe(t, m, client, packet, len(packet))

    if m.dosResetEventSem(params{event, pipeTestState}) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.340", mux, semIndefinite, key) != rcOK || m.word(key) != pipeKey {
        t.Fatal("lost the pipe data notification during reset")
    }

    if callOrdinal(t, m, "DOSCALLS.249", event, pipeTestData, dataAndSpace - 1) != rcBufferOverflow ||
        callOrdinal(t, m, "DOSCALLS.249", event, pipeTestData, dataAndSpace) != rcOK {
        t.Fatal("wrong PIPESEMSTATE capacity check")
    }

    state := m.read(pipeTestData, dataAndSpace)

    if state[0] != pipeReadReady || le.Uint16(state[pipeKeyOffset:]) != tag ||
        int(le.Uint16(state[pipeAmountOffset:])) != len(packet) ||
        state[oneRecord] != pipeWriteReady || state[2 * oneRecord] != pipeEndOfInfo {
        t.Fatalf("wrong pipe state records %x", state)
    }

    readTestPipe(t, m, server, len(packet), rcOK, packet)

    if m.dosPostEventSem(params{keyboard}) != rcOK ||
        m.dosWaitMuxWaitSem(request) != rcOK || m.word(key) != keyboardKey ||
        callOrdinal(t, m, "DOSCALLS.339", mux) != rcOK ||
        m.dosWaitMuxWaitSem(request) != rcInvalidHandle || m.events[keyboard] == 0 {
        t.Fatal("second event or its independent reference was lost")
    }
}

// TestMuxMutexes checks all-or-nothing acquisition when a peer holds
// the second mutex. A failed poll cannot recursively acquire the first.
func TestMuxMutexes(t *testing.T) {
    const (
        peer      = 2 // First worker TID.
        firstKey  = 11
        secondKey = 22
    )

    m := newAPIMachine(t)

    if m.dosCreateMutExSem(params{nullPointer, pipeTestServer}) != rcOK ||
        m.dosCreateMutExSem(params{nullPointer, pipeTestClient}) != rcOK {
        t.Fatal("mutex creation failed")
    }

    a, b := m.word(pipeTestServer), m.word(pipeTestClient)
    mux := testMux(t, m, muxAll, a, firstKey, b, secondKey)
    poll := params{mux, semImmediate, pipeTestState}

    m.workerID = peer

    if m.dosRequestMutExSem(params{b, semImmediate}) != rcOK {
        t.Fatal("worker failed to acquire the second mutex")
    }

    m.workerID = mainThreadID

    if m.dosWaitMuxWaitSem(poll) != rcTimeout || m.mutex[a].owned() {
        t.Fatal("failed set acquisition changed ownership")
    }

    m.workerID = peer

    if m.dosReleaseMutExSem(params{b}) != rcOK {
        t.Fatal("worker could not release the second mutex")
    }

    m.workerID = mainThreadID

    if m.dosWaitMuxWaitSem(poll) != rcOK || m.mutex[a].tid != pmThreadID || m.mutex[b].tid != pmThreadID {
        t.Fatal("did not acquire both mutexes on thread one")
    }
}
