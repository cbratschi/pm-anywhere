package pm

import (
    "math"
    "testing"
)

// TestCriticalWorkerExit runs a guest thread that returns while nested
// inside DosEnterCritSec. An abandoned depth must not disable the pool.
func TestCriticalWorkerExit(t *testing.T) {
    const (
        enterSlot  = 0 // Only import used in this short worker.
        processors = 2 // Parallel dispatch needs a second processor.
        threadID   = rasterPage + page - dwordBytes
    )

    //call DosEnterCritSec twice before returning to the thread trampoline
    enter := le.AppendUint32([]byte{0xb8}, uint32(trapAddress(enterSlot)))
    enter = append(enter, 0xff, 0xd0)
    code := append(enter, enter...)
    m := newCallbackMachine(t, append(code, nearReturn))

    if err := m.SetProcessors(processors); err != nil {
        t.Fatal(err)
    }

    m.bindImports([]string{"DOSCALLS.232"})

    request := params{threadID, rasterPage, unusedParam, createStackCommitted, minWorkerStack}

    if rc := m.enqueueWorker(request); rc != rcOK {
        t.Fatal("worker setup", rc)
    }

    m.runWorker()

    if len(m.workers) != 0 || len(m.blocked) != 0 || !m.canShareCPU() {
        t.Fatal("terminated thread retained exclusive scheduling")
    }
}

// TestCriticalNesting exercises the published WORD count and both error
// codes at its limits without forcing thousands of CPU or host switches.
func TestCriticalNesting(t *testing.T) {
    const (
        overflow  = 484 // ERROR_CRITSEC_OVERFLOW.
        underflow = 485 // ERROR_CRITSEC_UNDERFLOW.
    )

    m := newAPIMachine(t)

    if rc := callOrdinal(t, m, "DOSCALLS.233"); rc != underflow {
        t.Fatalf("unmatched exit returned %d", rc)
    }

    for range math.MaxUint16 {
        if m.dosEnterCritSec(params{}) != rcOK {
            t.Fatal("critical section overflowed early")
        }
    }

    if rc := callOrdinal(t, m, "DOSCALLS.232"); rc != overflow {
        t.Fatalf("excess entry returned %d", rc)
    }

    for range math.MaxUint16 {
        if m.dosExitCritSec(params{}) != rcOK {
            t.Fatal("critical section underflowed early")
        }
    }

    if rc := callOrdinal(t, m, "DOSCALLS.233"); rc != underflow {
        t.Fatalf("overflow changed the guest count, final exit returned %d", rc)
    }
}
