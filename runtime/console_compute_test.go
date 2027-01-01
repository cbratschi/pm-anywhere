package pm

import (
    "strings"
    "testing"
)

// consoleBudgetCase selects a console mode and the expected stopping condition.
type consoleBudgetCase struct {
    name     string
    terminal bool
    pm       bool
    runaway  bool
    finish   bool
}

// checkConsoleBudget runs a finite or runaway guest and verifies its exit.
func checkConsoleBudget(t *testing.T, test consoleBudgetCase, loop []byte) {
    t.Helper()

    code := loop

    if test.runaway {
        code = []byte{0xeb, 0xfe} // JMP to itself.
    }

    m := newCallbackMachine(t, code)

    if test.pm {
        m.Image.kind = windowAPI
    }

    if test.terminal {
        if err := m.EnableTerminal(); err != nil {
            t.Fatal(err)
        }
    } else {
        m.consoleDevice()
    }

    m.set(ip, rasterPage)
    m.words(m.reg(sp), traps)

    err := m.Run()

    if test.finish {
        if err != nil || !m.stopped || m.reg(cx) != 0 {
            t.Fatalf("console calculation did not finish: %v", err)
        }

        return
    }

    if err == nil || !strings.Contains(err.Error(), "instruction budget") || !m.stopped {
        t.Fatalf("expected a bounded stop, got %v", err)
    }
}

// TestConsoleMainBudget checks the same finite calculation with a VIO screen,
// redirected output and a PM guest that also imports console services. A
// runaway text program must still exhaust its instruction allowance.
func TestConsoleMainBudget(t *testing.T) {
    const (
        loopInstructions = 2                                            // DEC ECX followed by JNZ.
        iterations       = interactiveInstructions / loopInstructions + 1 // Exceed one PM callback.
    )

    //MOV ECX, iterations followed by DEC ECX, JNZ back to DEC and RET
    loop := le.AppendUint32([]byte{0xb9}, iterations)

    loop = append(loop, 0x49, 0x75, 0xfd, nearReturn)

    cases := []consoleBudgetCase{{
        name:   "redirected",
        finish: true,
    }, {
        name:     "terminal",
        terminal: true,
        finish:   true,
    }, {
        name: "pm",
        pm:   true,
    }, {
        name:    "runaway",
        runaway: true,
    }}

    for _, test := range cases {
        t.Run(test.name, func(t *testing.T) {
            checkConsoleBudget(t, test, loop)
        })
    }
}

// TestCommandBatchSlices runs a calculation longer than a single CPU
// slice. An endless command still exhausts the original dispatch budget.
func TestCommandBatchSlices(t *testing.T) {
    const (
        loopInstructions = 2 // DEC ECX followed by JNZ.
        iterations       = batchInstructions / loopInstructions + 1
        singleTurn       = 1 // Force exhaustion at the first continuation.
    )

    //MOV ECX, iterations, then DEC ECX and JNZ until the counter reaches zero
    loop := le.AppendUint32([]byte{0xb9}, iterations)

    loop = append(loop, 0x49, 0x75, 0xfd, nearReturn)

    start := func(code []byte) *Machine {
        t.Helper()

        m := newCallbackMachine(t, code)

        if err := m.EnableTerminal(); err != nil {
            t.Fatal(err)
        }

        if err := m.EnableCommandSession(); err != nil {
            t.Fatal(err)
        }

        m.set(ip, rasterPage)
        m.words(m.reg(sp), traps)

        return m
    }

    command := start(loop)

    if err := command.TerminalKey(noQueuedKey); err != nil || !command.Stopped() || command.reg(cx) != 0 {
        t.Fatalf("long command did not finish: %v", err)
    }

    //JMP to itself never reaches an API or a return instruction
    runaway := start([]byte{0xeb, 0xfe})
    err := runaway.run(batchLimits(), singleTurn, batchInstructions)

    if err == nil || !strings.Contains(err.Error(), "execution budget exceeded") || !runaway.Stopped() {
        t.Fatalf("CPU continuation reset the dispatch allowance: %v", err)
    }
}

// TestWindowedCommandResume checks that a busy VIO session requests
// another timer turn, preserves its state and accepts type-ahead while
// an unrelated command finishes.
func TestWindowedCommandResume(t *testing.T) {
    const (
        flag  = rasterPage + page / 2 // Between the test program and its stack.
        ready = 1                   // Nonzero releases the spin loop.
        key   = 'Q'
        peer  = 17 // Independent process exit code.
    )

    //MOV EAX,[flag], TEST EAX,EAX, JZ back to the load and RET
    code := le.AppendUint32([]byte{0xa1}, flag)

    code = append(code, 0x85, 0xc0, 0x74, 0xf7, nearReturn)
    m := newCallbackMachine(t, code)

    if err := m.EnableWindowedTerminal(); err != nil {
        t.Fatal(err)
    }

    m.EnableInteractiveScheduling()
    m.set(ip, rasterPage)
    m.words(m.reg(sp), traps)

    if err := m.TerminalKey(noQueuedKey); err != nil || !m.Busy() || m.TerminalWakeDelay() != nextTurn {
        t.Fatalf("busy VIO session did not request a continuation: %v", err)
    }

    other := exitTestMachine(t, peer)

    if err := other.Run(); err != nil || !other.Stopped() || other.ExitCode != peer {
        t.Fatalf("independent session blocked: %v", err)
    }

    m.words(flag, ready)

    if err := m.TerminalKey(key); err != nil || !m.Stopped() || m.term.key != key ||
        m.TerminalWakeDelay() != noWake || m.reg(ax) != ready {
        t.Fatalf("terminal lost the calculation or key on resume: %v", err)
    }
}
