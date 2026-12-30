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
