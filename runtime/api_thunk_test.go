package pm

import (
    "bytes"
    "image/color"
    "io"
    "runtime"
    "testing"
)

// setupAPIThunkTest binds an independent synthetic program to generated
// guest entries while keeping the reference trap addresses available.
func setupAPIThunkTest(t *testing.T, keys []string) *Machine {
    t.Helper()

    if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
        t.Skip("Native Apple silicon thunk experiment")
    }

    t.Setenv("PMANYWHERE_GL_FAST", "0")

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.kind = windowAPI
    m.Image.thunkMode = "1"
    m.Image.Imports = keys

    m.bindImports(keys)

    for i := range m.imports {
        m.installAPIThunk(i)
    }

    return m
}

// thunkTestCall emits the same cdecl frame as the original fixture but
// calls the linked guest procedure, including generated entry addresses.
func thunkTestCall(m *Machine, code []byte, slot int, args ...int) []byte {
    start := len(code)
    code = glTestAppendFastCall(code, slot, args...)
    // PUSH imm32 per argument, then MOV EAX,imm32.
    offset := start + len(args) * (1 + dwordBytes) + 1

    le.PutUint32(code[offset:], uint32(m.boundEntryAddress(slot, m.imports[slot].flatExport)))

    return code
}

// runThunkTest executes the synthetic x86 body with an explicit call budget.
func runThunkTest(m *Machine, code []byte, budget int) bool {
    m.write(rasterPage, append(code, nearReturn))
    m.set(ip, rasterPage)
    m.words(m.reg(sp), traps)

    m.budget = budget

    return m.execute()
}

// TestAPIThunkCaller compares a four-call program using only the stack
// space required by its arguments and return addresses. A nonflat DS is
// legal because these flat imports load no arguments from the data segment.
func TestAPIThunkCaller(t *testing.T) {
    const (
        lowerSlot     = 0 // The only import is UniTolower.
        calls         = 4
        returnStops   = 1              // The final INT3 sentinel consumes one guest call.
        stackBytes    = 2 * dwordBytes // PUSH argument and CALL return address.
        originalCX    = 0x2468ace0
        originalDX    = 0x13579bdf
        traceSlice    = 8  // Between the generated entry guard and the reference INT3.
        fallbackSlice = 16 // Inside the non-Latin fallback sequence.
        commandSlice  = 64 // Ends during a subsequent buffered operation.
        initialBudget = calls + returnStops
    )

    for _, test := range []struct {
        name        string
        input, want int
        trace       bool
        count       uintptr
    }{{
        name:  "compact-stack",
        input: 'A',
        want:  'a',
        count: commandSlice,
    }, {
        name:  "traced",
        input: 'A',
        want:  'a',
        trace: true,
        count: traceSlice,
    }, {
        name:  "fallback",
        input: 'Α',
        want:  'α',
        count: fallbackSlice,
    }} {
        t.Run(test.name, func(t *testing.T) {
            m := setupAPIThunkTest(t, []string{"LIBUNI.UniTolower"})
            stack := heap + stackBytes

            uc(memMap(m.handle, heap, page, dataPermissions))
            m.set(sp, stack)
            m.set(ds, threadInfoSelector)
            m.set(cx, originalCX)
            m.set(dx, originalDX)

            m.Image.stack = heap + page
            m.instructions = test.count

            if test.trace {
                m.Trace = io.Discard
            }

            var code []byte

            for range calls {
                code = thunkTestCall(m, code, lowerSlot, test.input)
            }

            returned := runThunkTest(m, code, initialBudget)

            if !returned || m.Calls != calls || m.budget != 0 || m.reg(ax) != test.want ||
                m.reg(sp) != stack + dwordBytes || m.reg(cx) != originalCX || m.reg(dx) != originalDX ||
                m.reg(ds) != threadInfoSelector {
                t.Fatalf("caller state changed: calls=%d, remaining=%d, EAX=%x, SP=%x, CX=%x, DX=%x, DS=%x",
                    m.Calls, m.budget, m.reg(ax), m.reg(sp), m.reg(cx), m.reg(dx), m.reg(ds))
            }

            if test.trace && m.apiThunk.calls != 0 {
                t.Fatal("tracing must preserve ordinary import boundaries")
            }
        })
    }
}

// TestAPIThunkUnicode verifies actual guest-code results, fallback for the
// higher Unicode range, accounting and stable dynamic addresses.
func TestAPIThunkUnicode(t *testing.T) {
    const (
        lowerSlot = iota
        digitSlot
    )
    const (
        output        = rasterPage + 512
        nonLatin      = 0x391 // Greek capital alpha.
        budget        = 32
        expectedCalls = 3
        expectedFast  = 2
    )

    for _, mode := range []string{"normal", "audit", "trace"} {
        m := setupAPIThunkTest(t, []string{"LIBUNI.UniTolower", "LIBUNI.UniQueryDigit"})

        if m.procedureAddress(exports.resolve("LIBUNI.59")) != m.boundEntryAddress(lowerSlot, m.imports[lowerSlot].flatExport) {
            t.Fatal("static/dynamic procedure identity changed")
        }

        var trace bytes.Buffer

        if mode == "audit" {
            m.ObserveImports()
        } else if mode == "trace" {
            m.Trace = &trace
        }

        var code []byte

        appendResult := func(slot, addr int, args ...int) {
            code = thunkTestCall(m, code, slot, args...)
            code = append(code, 0xa3) // MOV [imm32],EAX.
            code = le.AppendUint32(code, uint32(addr))
        }

        appendResult(lowerSlot, output, 'A')
        appendResult(lowerSlot, output + dwordBytes, nonLatin)
        appendResult(digitSlot, output + 2 * dwordBytes, 0, '7')

        if !runThunkTest(m, code, budget) || m.Calls != expectedCalls || m.budget != budget - expectedCalls - 1 {
            t.Fatalf("unexpected calls or budget: %d/%d", m.Calls, m.budget)
        }

        if m.word(output) != 'a' || m.word(output + dwordBytes) != 0x3b1 || m.word(output + 2 * dwordBytes) != pmTrue {
            t.Fatal("generated Unicode result differs from reference")
        }

        want := expectedFast

        if mode != "normal" {
            want = 0
        }

        if mode == "trace" && bytes.Count(trace.Bytes(), []byte("UniTolower")) != 2 {
            t.Fatal("trace lost ordinary import boundaries")
        }

        if m.apiThunk.calls != want {
            t.Fatalf("mode=%s: fast calls %d, want %d", mode, m.apiThunk.calls, want)
        }
    }
}

// TestAPIThunkMutex checks recursive acquisition, invalid release fallback,
// and observed ownership after a synchronous query.
func TestAPIThunkMutex(t *testing.T) {
    const (
        requestSlot = iota
        releaseSlot
        querySlot
    )
    const (
        handle        = 0x123
        output        = rasterPage + 512
        budget        = 32
        expectedCalls = 6
        expectedFast  = 3
    )

    m := setupAPIThunkTest(t, []string{"DOSCALLS.DosRequestMutExSem", "DOSCALLS.DosReleaseMutExSem", "DOSCALLS.DosQueryMutexSem"})
    m.mutex = map[int]*mutexSemaphore{handle: {}}

    var code []byte

    code = thunkTestCall(m, code, requestSlot, handle, semImmediate)
    code = thunkTestCall(m, code, requestSlot, handle, semImmediate)
    code = thunkTestCall(m, code, releaseSlot, handle)
    code = thunkTestCall(m, code, querySlot, handle, output, output + dwordBytes, output + 2 * dwordBytes)
    code = thunkTestCall(m, code, releaseSlot, handle)
    code = thunkTestCall(m, code, releaseSlot, handle)

    if !runThunkTest(m, code, budget) || m.Calls != expectedCalls || m.budget != budget - expectedCalls - 1 {
        t.Fatalf("unexpected calls/budget: %d/%d", m.Calls, m.budget)
    }

    if m.word(output + dwordBytes) != pmThreadID || m.word(output + 2 * dwordBytes) != 1 ||
        m.reg(ax) != rcNotOwner || m.mutex[handle].depth != 0 || m.apiThunk.calls != expectedFast {
        t.Fatalf("mutex result mismatch: tid=%d depth=%d code=%d fast=%d", m.word(output + dwordBytes), m.word(output + 2 * dwordBytes), m.reg(ax), m.apiThunk.calls)
    }
}

// TestAPIThunkGLSnapshots checks that an intervening guest write retains
// both call-time vertices, and that an invalid signed index takes the
// ordinary validated API path. Pixel comparison is independent of thunks.
func TestAPIThunkGLSnapshots(t *testing.T) {
    const (
        vertex        = rasterPage + 512
        extent        = 64
        expectedCalls = 5
        budget        = 32
    )

    t.Setenv("PMANYWHERE_GL_GPU", "cpu")

    for _, malformed := range []bool{false, true} {
        m := setupAPIThunkTest(t, []string{"OPENGL.glBegin", "OPENGL.glArrayElement", "OPENGL.glEnd", "OPENGL.glGetError"})
        m.sizes[m.clientHWND] = pair{extent, extent}

        glTestContext(t, m)
        glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
        glTestCall(t, m, "glColor3f", glTestFloat(1), 0, 0)
        m.words(vertex, glTestFloat(-0.5), 0, 0)
        glTestCall(t, m, "glVertexPointer", 3, glFloatType, 0, vertex)
        glTestCall(t, m, "glEnableClientState", glVertexArray)

        code := glTestFastProgram(vertex, malformed)

        for i, slot := range m.imports {
            old := le.AppendUint32([]byte{0xb8}, uint32(trapAddress(i)))
            replacement := le.AppendUint32([]byte{0xb8}, uint32(m.boundEntryAddress(i, slot.flatExport)))
            code = bytes.ReplaceAll(code, old, replacement)
        }

        if !runThunkTest(m, code[:len(code) - 1], budget) || m.Calls != expectedCalls || m.budget != budget - expectedCalls - 1 {
            t.Fatalf("unexpected calls/budget: %d/%d", m.Calls, m.budget)
        }

        g := m.glCurrent()
        want := color.NRGBA{R: 255, A: 255}
        first := g.buffer.NRGBAAt(extent / 4, extent / 2)
        second := g.buffer.NRGBAAt(3 * extent / 4, extent / 2)

        if first != want || (malformed && (second == want || m.reg(ax) != glInvalidValue)) ||
            (!malformed && (second != want || m.reg(ax) != glNoError)) || m.apiThunk.calls == 0 {
            t.Fatalf("malformed=%v: bad vertex/error/accounting: %v %v %x %d", malformed, first, second, m.reg(ax), m.apiThunk.calls)
        }
    }
}

// TestAPIThunkGLProtectionChange verifies a guest protection change ends
// deferred drawing and invalidates the readable range before the next vertex.
func TestAPIThunkGLProtectionChange(t *testing.T) {
    const (
        beginSlot = iota
        elementSlot
        endSlot
        protectSlot
        errorSlot
    )
    const (
        extent        = 64
        output        = rasterPage + 512
        budget        = 64
        expectedCalls = 8
        expectedFast  = 5
    )

    t.Setenv("PMANYWHERE_GL_GPU", "cpu")

    m := setupAPIThunkTest(t, []string{"OPENGL.glBegin", "OPENGL.glArrayElement", "OPENGL.glEnd", "DOSCALLS.DosSetMem", "OPENGL.glGetError"})
    m.sizes[m.clientHWND] = pair{extent, extent}

    if m.dosAllocMem(params{output, page, pagCommit | readAccess | writeAccess}) != rcOK {
        t.Fatal("could not allocate guest array")
    }

    vertex := m.word(output)

    glTestContext(t, m)
    glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
    glTestCall(t, m, "glVertexPointer", 3, glFloatType, 0, vertex)
    glTestCall(t, m, "glEnableClientState", glVertexArray)
    m.words(vertex, glTestFloat(-0.5), 0, 0)

    var code []byte

    code = thunkTestCall(m, code, beginSlot, glPoints)
    code = thunkTestCall(m, code, elementSlot, 0)
    code = thunkTestCall(m, code, endSlot)

    //use a guard to invalidate the cached span because PAG_WRITE still allows reads on x86
    code = thunkTestCall(m, code, protectSlot, vertex, page, pagCommit | pagGuard | writeAccess)
    code = thunkTestCall(m, code, beginSlot, glPoints)
    code = thunkTestCall(m, code, elementSlot, 0)
    code = thunkTestCall(m, code, endSlot)
    code = thunkTestCall(m, code, errorSlot)

    if !runThunkTest(m, code, budget) || m.Calls != expectedCalls || m.reg(ax) != glInvalidValue || m.apiThunk.calls != expectedFast {
        t.Fatalf("protected array was not rejected: calls=%d result=%x fast=%d", m.Calls, m.reg(ax), m.apiThunk.calls)
    }
}

// TestAPIThunkRingLimit uses real guest looping to fill the command ring,
// take one ordinary fallback, and continue with the same precise call count.
func TestAPIThunkRingLimit(t *testing.T) {
    const (
        calls  = apiThunkCapacity + 3
        budget = calls + 3
    )

    m := setupAPIThunkTest(t, []string{"LIBUNI.UniTolower"})
    m.instructions = 100_000                     // Allow the bounded synthetic loop to complete.
    code := le.AppendUint32([]byte{0xbb}, calls) // MOV EBX,loop count.
    loop := len(code)
    code = thunkTestCall(m, code, 0, 'A')
    code = append(code, 0x4b, 0x75, byte(int8(loop - len(code) - 3))) // DEC EBX; JNZ loop.

    if !runThunkTest(m, code, budget) || m.Calls != calls || m.budget != budget - calls - 1 ||
        m.apiThunk.calls != calls - 1 || m.apiThunk.batches != 2 || m.reg(ax) != 'a' {
        t.Fatalf("ring limit mismatch: calls=%d budget=%d fast=%d batches=%d", m.Calls, m.budget, m.apiThunk.calls, m.apiThunk.batches)
    }
}

// TestAPIThunkFlags compares all six arithmetic flags, including overflow,
// on both the ordinary and generated paths. Nonarithmetic flags are not
// modified by the generated arithmetic instructions.
func TestAPIThunkFlags(t *testing.T) {
    const (
        output         = rasterPage + 3072
        arithmeticMask = 0x8d5 // OF, SF, ZF, AF, PF and CF.
        reservedFlags  = 2     // Intel bit one is always set.
        fallbackChar   = 0x391
        flagsCount     = 64
    )

    for _, arg := range []int{'A', fallbackChar} {
        m := setupAPIThunkTest(t, []string{"LIBUNI.UniTolower"})

        var code []byte
        var expected [flagsCount]int

        for i := range expected {
            flags := 0
            source := i

            for bit := 1; bit <= arithmeticMask; bit <<= 1 {
                if arithmeticMask & bit != 0 {
                    if source & 1 != 0 {
                        flags |= bit
                    }

                    source >>= 1
                }
            }

            expected[i] = flags
            code = append(code, 0x68) // PUSH imm32.
            code = le.AppendUint32(code, uint32(flags | reservedFlags))
            code = append(code, 0x9d) // POPFD sets arbitrary arithmetic flag combinations.
            code = thunkTestCall(m, code, 0, arg)
            //Replace ADD ESP,4 with LEA ESP,[ESP+4], which preserves flags.
            code = append(code[:len(code) - 3], 0x8d, 0x64, 0x24, dwordBytes)
            code = append(code, 0x9c, 0x58, 0xa3) // PUSHFD; POP EAX; MOV [imm32],EAX.
            code = le.AppendUint32(code, uint32(output + i * dwordBytes))
        }

        m.instructions = 100_000

        if !runThunkTest(m, code, flagsCount + 2) {
            t.Fatal("guest flag test did not return")
        }

        for i, want := range expected {
            if got := m.word(output + i * dwordBytes) & arithmeticMask; got != want {
                t.Fatalf("arg %x flags %x, got %x", arg, want, got)
            }
        }
    }
}
