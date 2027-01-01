package pm

import (
    "image/color"
    "runtime"
    "testing"
)

// glTestAppendFastCall emits a cdecl call to an existing flat trap slot.
func glTestAppendFastCall(code []byte, slot int, args ...int) []byte {
    for i := len(args) - 1; i >= 0; i-- {
        code = append(code, 0x68) // PUSH imm32.
        code = le.AppendUint32(code, uint32(args[i]))
    }

    code = append(code, 0xb8) // MOV EAX, imm32.
    code = le.AppendUint32(code, uint32(trapAddress(slot)))
    code = append(code, 0xff, 0xd0) // CALL EAX.

    if len(args) != 0 {
        code = append(code, 0x83, 0xc4, byte(len(args) * dwordBytes)) // ADD ESP, imm8.
    }

    return code
}

// glTestFastProgram produces a small independent x86 caller that submits the
// same vertex index twice, modifying its guest array bytes between calls.
// A query after the primitive must observe all earlier GL state.
func glTestFastProgram(vertex int, malformed bool) []byte {
    const (
        beginSlot = iota
        elementSlot
        endSlot
        errorSlot
    )

    var code []byte

    call := func(slot int, args ...int) {
        code = glTestAppendFastCall(code, slot, args...)
    }

    call(beginSlot, glPoints)
    call(elementSlot, 0)

    code = append(code, 0xc7, 0x05) // MOV DWORD PTR [imm32], imm32.
    code = le.AppendUint32(code, uint32(vertex))
    code = le.AppendUint32(code, uint32(glTestFloat(0.5)))

    if malformed {
        call(elementSlot, -1)
    } else {
        call(elementSlot, 0)
    }

    call(endSlot)
    call(errorSlot)

    code = append(code, nearReturn)

    return code
}

// TestOpenGLFastCallSnapshots compares native hook execution against
// ordinary interrupt dispatch. An intervening guest memory write must not
// be replaced by the final array value, and a query must see the same error.
func TestOpenGLFastCallSnapshots(t *testing.T) {
    if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
        t.Skip("Apple silicon native interrupt hook only")
    }

    t.Setenv("PMANYWHERE_GL_GPU", "cpu")

    const (
        vertex         = rasterPage + 512
        expectedCalls  = 5 // Begin, two array elements, End, GetError.
        extent         = 64
        expectedBudget = 26 // Initial 32, five API calls and return sentinel.
    )

    for _, malformed := range []bool{false, true} {
        for _, mode := range []string{"0", "1"} {
            t.Setenv("PMANYWHERE_GL_FAST", mode)

            m := newCallbackMachine(t, glTestFastProgram(vertex, malformed))
            m.Image.kind = windowAPI
            m.sizes[m.clientHWND] = pair{extent, extent}

            m.bindImports([]string{"OPENGL.glBegin", "OPENGL.glArrayElement", "OPENGL.glEnd", "OPENGL.glGetError"})
            glTestContext(t, m)
            glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
            glTestCall(t, m, "glColor3f", glTestFloat(1), 0, 0)
            m.words(vertex, glTestFloat(-0.5), 0, 0)
            glTestCall(t, m, "glVertexPointer", 3, glFloatType, 0, vertex)
            glTestCall(t, m, "glEnableClientState", glVertexArray)
            m.write(rasterPage, glTestFastProgram(vertex, malformed))

            m.budget = 32

            m.set(ip, rasterPage)
            m.words(m.reg(sp), traps)

            if !m.execute() || m.Calls != expectedCalls || m.budget != expectedBudget {
                t.Fatalf("mode %s: unexpected import or budget accounting: calls %d, budget %d", mode, m.Calls, m.budget)
            }

            g := m.glCurrent()
            want := color.NRGBA{R: 255, A: 255}
            first := g.buffer.NRGBAAt(extent / 4, extent / 2)
            second := g.buffer.NRGBAAt(3 * extent / 4, extent / 2)

            if first != want {
                t.Fatalf("mode %s: first call-time vertex was lost: %v", mode, first)
            }

            if malformed {
                if second == want || m.reg(ax) != glInvalidValue {
                    t.Fatalf("mode %s: invalid index was not retained", mode)
                }
            } else if second != want || m.reg(ax) != glNoError {
                t.Fatalf("mode %s: later guest array write or query was lost: %v", mode, second)
            }

            if mode == "1" && m.glFast.batches == 0 {
                t.Fatal("native hook did not collect the synthetic GL calls")
            }
        }
    }
}

// TestOpenGLFastProtectionChange verifies that a non-GL memory protection
// call ends the batch and invalidates the previous readable span cache.
func TestOpenGLFastProtectionChange(t *testing.T) {
    if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
        t.Skip("Apple silicon native interrupt hook only")
    }

    t.Setenv("PMANYWHERE_GL_FAST", "1")
    t.Setenv("PMANYWHERE_GL_GPU", "cpu")

    const (
        beginSlot = iota
        elementSlot
        endSlot
        protectionSlot
        errorSlot
    )

    const (
        extent        = 64
        out           = rasterPage + 512
        expectedCalls = 8
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.kind = windowAPI
    m.sizes[m.clientHWND] = pair{extent, extent}

    m.bindImports([]string{"OPENGL.glBegin", "OPENGL.glArrayElement", "OPENGL.glEnd", "DOSCALLS.DosSetMem", "OPENGL.glGetError"})

    if m.dosAllocMem(params{out, page, pagCommit | readAccess | writeAccess}) != rcOK {
        t.Fatal("could not allocate the guest client array")
    }

    vertex := m.word(out)

    glTestContext(t, m)
    glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
    glTestCall(t, m, "glVertexPointer", 3, glFloatType, 0, vertex)
    glTestCall(t, m, "glEnableClientState", glVertexArray)
    m.words(vertex, glTestFloat(-0.5), 0, 0)

    var code []byte

    code = glTestAppendFastCall(code, beginSlot, glPoints)
    code = glTestAppendFastCall(code, elementSlot, 0)
    code = glTestAppendFastCall(code, endSlot)

    //use a guard to invalidate the cached span because PAG_WRITE still allows reads on x86
    code = glTestAppendFastCall(code, protectionSlot, vertex, page, pagCommit | pagGuard | writeAccess)
    code = glTestAppendFastCall(code, beginSlot, glPoints)
    code = glTestAppendFastCall(code, elementSlot, 0)
    code = glTestAppendFastCall(code, endSlot)
    code = glTestAppendFastCall(code, errorSlot)
    code = append(code, nearReturn)

    m.write(rasterPage, code)

    m.budget = 64

    m.set(ip, rasterPage)
    m.words(m.reg(sp), traps)

    if !m.execute() || m.Calls != expectedCalls || m.reg(ax) != glInvalidValue || m.glFast.batches < 2 {
        t.Fatalf("native batches ignored the change in guest page permissions: calls=%d result=%x batches=%d", m.Calls, m.reg(ax), m.glFast.batches)
    }
}

// TestOpenGLFastCallBudget ensures that a native batch cannot defer more
// guest API calls than the enclosing Machine execution budget still permits.
func TestOpenGLFastCallBudget(t *testing.T) {
    if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
        t.Skip("Apple silicon native interrupt hook only")
    }

    t.Setenv("PMANYWHERE_GL_FAST", "1")
    t.Setenv("PMANYWHERE_GL_GPU", "cpu")

    const (
        vertex       = rasterPage + 512
        limitedCalls = 2
    )

    code := glTestFastProgram(vertex, false)
    m := newCallbackMachine(t, code)
    m.Image.kind = windowAPI
    m.sizes[m.clientHWND] = pair{64, 64}

    m.bindImports([]string{"OPENGL.glBegin", "OPENGL.glArrayElement", "OPENGL.glEnd", "OPENGL.glGetError"})
    glTestContext(t, m)
    m.words(vertex, glTestFloat(-0.5), 0, 0)
    glTestCall(t, m, "glVertexPointer", 3, glFloatType, 0, vertex)
    glTestCall(t, m, "glEnableClientState", glVertexArray)
    m.write(rasterPage, code)
    m.set(ip, rasterPage)
    m.words(m.reg(sp), traps)

    m.budget = limitedCalls

    defer func() {
        fault := recover()

        if fault == nil || m.Calls != limitedCalls || m.LastAPI != "glArrayElement" {
            t.Fatalf("native batching exceeded the call budget: fault=%v calls=%d last=%s", fault, m.Calls, m.LastAPI)
        }
    }()

    m.execute()
}
