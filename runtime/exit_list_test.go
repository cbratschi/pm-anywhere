package pm

import (
    "strings"
    "testing"
    "time"
)

// exitTestMachine starts a tiny LX-style main procedure with two real
// import traps. Give the caller a nonzero process status to distinguish
// it from the TC_EXIT reason passed to each routine.
func exitTestMachine(t *testing.T, status byte) *Machine {
    t.Helper()

    const (
        exitProcess = 1 // EXIT_PROCESS, unlike EXIT_THREAD.
        exitSlot    = 1 // Second import in the fixture.
    )

    //push the return code and action, call DosExit and trap if it returns
    body := []byte{0x6a, status, 0x6a, exitProcess, 0xb8}
    body = le.AppendUint32(body, uint32(trapAddress(exitSlot)))
    body = append(body, 0xff, 0xd0, 0x0f, 0x0b)
    m := newCallbackMachine(t, body)

    m.bindImports([]string{"DOSCALLS.296", "DOSCALLS.234"})
    m.set(ip, rasterPage)

    return m
}

// exitMarker emits a fixture that shifts one identifying byte into a
// shared ULONG, saves the callback reason and transfers via EXLST_EXIT.
// The trailing UD2 checks that the original guest never resumes there.
func exitMarker(history, reason int, tag byte) []byte {
    const listSlot = 0 // First import in exitTestMachine.

    //mov eax,[esp+4] followed by mov [reason],eax
    code := []byte{0x8b, 0x44, 0x24, dwordBytes, 0xa3}
    code = le.AppendUint32(code, uint32(reason))

    //shift history one byte and put the tag in the new low byte
    code = append(code, 0xa1)
    code = le.AppendUint32(code, uint32(history))
    code = append(code, 0xc1, 0xe0, byteBits, 0xb0, tag, 0xa3)
    code = le.AppendUint32(code, uint32(history))

    //push a null pointer and EXLST_EXIT, then call the OS/2 function
    code = append(code, 0x6a, nullPointer, 0x6a, exlstExit, 0xb8)
    code = le.AppendUint32(code, uint32(trapAddress(listSlot)))

    return append(code, 0xff, 0xd0, 0x0f, 0x0b)
}

// TestExitListOrder checks removal, invocation order and LIFO ties using
// actual guest code. OS/2 supplies TC_EXIT independently of the exit status.
func TestExitListOrder(t *testing.T) {
    const (
        status  = 17 // Nonzero application-defined exit code.
        slot    = 64 // Keep the test procedures in separate guest byte ranges.
        first   = rasterPage + slot
        second  = first + slot
        removed = second + slot
        third   = removed + slot
        history = third + slot
        reason  = history + dwordBytes
        early   = 0x0001 // EXLST_ADD with priority zero.
        late    = 0xff01 // EXLST_ADD with the last priority.
        want    = 'C' << wordBits | 'A' << byteBits | 'B'
    )

    m := exitTestMachine(t, status)

    m.words(reason, status)
    m.write(first, exitMarker(history, reason, 'A'))
    m.write(second, exitMarker(history, reason, 'B'))
    m.write(removed, exitMarker(history, reason, 'X'))
    m.write(third, exitMarker(history, reason, 'C'))

    for _, entry := range []pair{{early, first}, {late, second}, {early, removed}, {early, third}, {exlstRemove, removed}} {
        if got := callOrdinal(t, m, "DOSCALLS.296", entry[0], entry[1]); got != rcOK {
            t.Fatalf("DosExitList(%#x, %#x) returned %d", entry[0], entry[1], got)
        }
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if !m.Stopped() || m.ExitCode != status || m.word(reason) != tcExit || m.word(history) != want {
        t.Fatalf("status %d, reason %d, history %#x", m.ExitCode, m.word(reason), m.word(history))
    }
}

// TestExitListWorker starts a process exit from a worker that owns a mutex.
// The cleanup callback runs after its CPU has unwound, on the main thread.
func TestExitListWorker(t *testing.T) {
    const (
        status    = 21 // Distinct from TC_EXIT and from the main thread ID.
        slot      = 64 // Space for each small procedure.
        handler   = rasterPage + slot
        history   = handler + slot
        reason    = history + dwordBytes
        tid       = reason + dwordBytes
        mutex     = tid + dwordBytes
        recursive = 2 // Preserve nested acquisitions on transfer.
        tag       = 'W'
    )

    m := exitTestMachine(t, status)

    m.write(handler, exitMarker(history, reason, tag))

    if m.dosCreateThread(params{tid, rasterPage, unusedParam, createStackCommitted, minWorkerStack}) != rcOK ||
        m.dosCreateMutExSem(params{nullPointer, mutex, unusedParam, pmFalse}) != rcOK ||
        m.dosExitList(params{exlstAdd, handler}) != rcOK {
        t.Fatal("worker setup failed")
    }

    sem := m.mutex[m.word(mutex)]
    sem.tid = m.word(tid)
    sem.depth = recursive
    m.process.mainSuspended = true

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if !m.Stopped() || m.ExitCode != status || m.word(history) != tag ||
        sem.abandoned || sem.tid != pmThreadID || sem.depth != recursive {
        t.Fatalf("incorrect worker exit %d, marker %#x, mutex %+v", m.ExitCode, m.word(history), sem)
    }
}

// TestExitListRepeatedRegistration ensures that a callback cannot reset
// the shared budget by adding itself back to the list on every invocation.
func TestExitListRepeatedRegistration(t *testing.T) {
    const (
        normalStatus = 0
        handler      = rasterPage + 64 // After the main procedure.
        listSlot     = 0               // DosExitList in the fixture.
        popBytes     = 2 * dwordBytes  // EXLST_ADD and the handler pointer.
    )

    m := exitTestMachine(t, normalStatus)

    //register this address again, drop the two arguments and return
    code := le.AppendUint32([]byte{0x68}, handler)
    code = append(code, 0x6a, exlstAdd, 0xb8)
    code = le.AppendUint32(code, uint32(trapAddress(listSlot)))
    code = append(code, 0xff, 0xd0, 0x83, 0xc4, popBytes, 0xc3)

    m.write(handler, code)

    if m.dosExitList(params{exlstAdd, handler}) != rcOK {
        t.Fatal("registration failed")
    }

    err := m.Run()

    if err == nil || !strings.Contains(err.Error(), "budget") || !m.Stopped() ||
        len(m.process.exits) > 1 {
        t.Fatalf("callback renewed its budget or grew the list: %v", err)
    }
}

// TestExitListLimits proves that an infinite CPU loop cannot take the
// application's full run budget. The host can also close without invoking
// a registered callback or entering the termination dispatcher.
func TestExitListLimits(t *testing.T) {
    t.Run("bounded", func(t *testing.T) {
        checkExitListLimits(t, false)
    })

    t.Run("interactive", func(t *testing.T) {
        checkExitListLimits(t, true)
    })
}

// checkExitListLimits runs the same hostile termination routine with and
// without resumable UI turns. Neither host can renew the cleanup deadline.
func checkExitListLimits(t *testing.T, interactive bool) {
    t.Helper()

    const (
        normalStatus = 0
        handler      = rasterPage + 64 // Beyond the main routine.
        wallLimit    = 3 * time.Second // Allow slow CI while catching an unbounded shutdown.
        invalidOrder = 0x0102          // EXLST_REMOVE cannot specify an invocation priority.
    )

    m := exitTestMachine(t, normalStatus)

    if interactive {
        m.EnableInteractiveScheduling()
    }

    m.write(handler, []byte{0xeb, 0xfe}) // JMP to the same instruction.

    if callOrdinal(t, m, "DOSCALLS.296", exlstAdd, nullPointer) != rcInvalidData ||
        callOrdinal(t, m, "DOSCALLS.296", exlstExit, nullPointer) != rcInvalidFunction ||
        callOrdinal(t, m, "DOSCALLS.296", invalidOrder, handler) != rcInvalidData ||
        callOrdinal(t, m, "DOSCALLS.296", exlstAdd, handler) != rcOK {
        t.Fatal("incorrect registration checks")
    }

    started := time.Now()
    err := m.Run()

    if err == nil || !strings.Contains(err.Error(), "budget") || !m.Stopped() || time.Since(started) > wallLimit {
        t.Fatalf("unbounded or silent shutdown failure after %v: %v", time.Since(started), err)
    }

    forced := exitTestMachine(t, normalStatus)

    if interactive {
        forced.EnableInteractiveScheduling()
    }

    if callOrdinal(t, forced, "DOSCALLS.296", exlstAdd, handler) != rcOK {
        t.Fatal("registration failed")
    }

    forced.Close()

    if forced.process.exiting {
        t.Fatal("forced close reentered the guest")
    }
}
