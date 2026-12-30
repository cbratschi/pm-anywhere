package pm

import (
    "strings"
    "testing"
)

// TestNamedPipeGuest runs both sides of a real duplex exchange. Without a
// physical sensor the original LM78 PM application chooses its client mode.
// The server and client are guest workers in the same private address space.
func TestNamedPipeGuest(t *testing.T) {
    const (
        archive   = "lm78.zip"
        member    = "LM78PM.EXE"
        cycles    = 3 // Include two timer-driven reconnections after startup.
        listeners = 1 // A single instance is created by the guest.
    )

    m := loadTest(t, archive, member, "")

    var trace strings.Builder

    m.Trace = &trace

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    for turn := 0; turn < cycles; turn++ {
        if turn != 0 {
            for key := range m.windowTimers {
                if err := advanceTimer(t, m, key[0]); err != nil {
                    t.Fatal(err)
                }

                break
            }
        }

        if len(m.pipes) != listeners || len(m.blocked) != listeners || len(m.workers) != 0 {
            t.Fatalf("turn %d left %d handles, %d waiting and %d runnable workers", turn,
                len(m.pipes), len(m.blocked), len(m.workers))
        }

        for _, s := range m.pipes {
            if !s.serverEnd() || s.named.state != pipeListening || s.named.peer != nil {
                t.Fatalf("server did not resume listening on turn %d", turn)
            }
        }
    }

    const (
        missingSensorMessage = 1  // Hardware is unavailable to the guest.
        valueLabels          = 10 // Three fan labels, temperature and six voltages.
    )

    calls := trace.String()

    if strings.Count(calls, "WinMessageBox [") != missingSensorMessage ||
        strings.Count(calls, "DosResetBuffer [") != cycles ||
        strings.Count(calls, "DosDisconnectNPipe [") != cycles ||
        strings.Count(calls, "WinSetWindowText [") != valueLabels * cycles {
        t.Fatal("incomplete guest exchanges", calls)
    }
}
