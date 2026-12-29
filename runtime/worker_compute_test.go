//go:build !js

package pm

import (
    "strings"
    "testing"
    "time"
)

// TestPMWorkerCompute checks that a finite background calculation can outlast
// an input callback and that an infinite worker still stops at a hard limit.
func TestPMWorkerCompute(t *testing.T) {
    const (
        countOffset = 1                             // MOV ECX, imm32 embeds the loop count after its opcode.
        loopCount   = interactiveInstructions / 2 + 1 // DEC and JNZ each consume an instruction.
    )

    body := []byte{0xb9, 0, 0, 0, 0, 0x49, 0x75, 0xfd, nearReturn}

    le.PutUint32(body[countOffset:], loopCount)

    for _, processors := range []int{SingleProcessor, pairedCPUs} {
        m := workerPair(t, body)
        m.Image.kind = windowAPI
        m.AsyncStartup = true

        if err := m.SetProcessors(processors); err != nil {
            t.Fatal(err)
        }

        for {
            if err := m.Run(); err != nil {
                t.Fatal(err)
            }

            if !m.Busy() {
                break
            }
        }

        if len(m.workers) != 0 || m.stopped || m.budget != interactiveCallLimit - pairedCPUs {
            t.Fatalf("processor count %d, unfinished workers %d, budget %d", processors, len(m.workers), m.budget)
        }
    }

    //JMP to itself cannot request an endless series of additional turns
    m := workerPair(t, []byte{0xeb, 0xfe})
    m.Image.kind = windowAPI
    m.AsyncStartup = true

    if err := m.SetProcessors(SingleProcessor); err != nil {
        t.Fatal(err)
    }

    err := m.Run()
    deadline := m.deadline

    for err == nil && m.Busy() {
        err = m.Run()
    }

    if err == nil || !strings.Contains(err.Error(), "instruction budget") ||
        !m.stopped || !m.deadline.Equal(deadline) {
        t.Fatalf("unbounded worker turn ended with %v", err)
    }
}

// TestWorkerComputeYield expires the host slice in the middle of a finite
// turn. The second half uses the remaining count and the original deadline.
func TestWorkerComputeYield(t *testing.T) {
    const (
        instructions = 9 // Nine one-byte NOPs before the next guest instruction.
        quantum      = 4 // An uneven final slice reveals an off-by-one counter.
    )

    m := newCallbackMachine(t, []byte{0x90, 0x90, 0x90, 0x90, 0x90, 0x90, 0x90, 0x90, 0x90, nearReturn})
    deadline := m.deadline
    budget := m.budget
    yielded := false

    m.sliceEnd = time.Time{}
    m.yieldUI = func(err error) bool {
        yielded = true

        return err == nil && m.Busy() && m.reg(ip) == rasterPage + quantum
    }

    rc := m.emulateWorker(rasterPage, instructions, quantum)

    if rc != ucSuccess || !yielded || m.Busy() || m.reg(ip) != rasterPage + instructions ||
        !m.deadline.Equal(deadline) || m.budget != budget {
        t.Fatalf("worker returned %d at %#x after yield %v", rc, m.reg(ip), yielded)
    }
}
