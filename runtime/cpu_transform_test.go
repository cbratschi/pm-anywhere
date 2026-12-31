package pm

import (
    "math"
    "runtime"
    "testing"
    "time"
)

// The transform fixture uses separate RX code and RW data pages. A quarter
// turn in XY and a Z reflection repeat every four steps. Stop after the third
// step so neither alternating output can still contain the initial vector.
const (
    transformOrder  = 4
    transformSteps  = 16384 + 3
    transformMatrix = rasterPage + page
    transformInput  = transformMatrix + transformOrder * transformOrder * dwordBytes
    transformOutput = transformInput + transformOrder * dwordBytes
)

// transformCode emits two scalar x86 loops with the same instruction count.
// ESI points to a row-major matrix. EDI and EBX alternate as input and output.
// Each row uses four loads, four multiplies, three additions and a store.
func transformCode(x87 bool) []byte {
    const breakpoint = 0xcc // INT3 terminates the test at a known EIP.

    var code []byte

    for row := range transformOrder {
        for column := range transformOrder {
            element := byte(dwordBytes * (row * transformOrder + column))
            source := byte(dwordBytes * column)

            if x87 {
                //FLD [ESI+element], FMUL [EDI+source], then accumulate with FADDP
                code = append(code, 0xd9, 0x46, element, 0xd8, 0x4f, source)

                if column > 0 {
                    code = append(code, 0xde, 0xc1)
                }
            } else if column == 0 {
                //MOV EAX,[ESI+element], IMUL EAX,[EDI+source]
                code = append(code, 0x8b, 0x46, element, 0x0f, 0xaf, 0x47, source)
            } else {
                //MOV EDX,[ESI+element], IMUL EDX,[EDI+source], ADD EAX,EDX
                code = append(code, 0x8b, 0x56, element, 0x0f, 0xaf, 0x57, source, 0x01, 0xd0)
            }
        }

        //FSTP or MOV stores one result and leaves no live x87 registers
        destination := byte(dwordBytes * row)

        if x87 {
            code = append(code, 0xd9, 0x5b, destination)
        } else {
            code = append(code, 0x89, 0x43, destination)
        }
    }

    //XCHG EDI,EBX, DEC ECX and JNZ with a signed displacement from the next EIP
    code = append(code, 0x87, 0xfb, 0x49, 0x0f, 0x85)
    code = le.AppendUint32(code, uint32(-len(code) - dwordBytes))

    return append(code, breakpoint)
}

// transformWord converts the same exactly representable fixture data into
// signed integer or single-precision x87 input and output words.
func transformWord(n int, x87 bool) int {
    if x87 {
        return int(math.Float32bits(float32(n)))
    }

    return int(uint32(n))
}

// transformMachine maps a private RX loop and a separate RW matrix page.
// Each caller owns the CPU so counted and timed runs never share translations.
func transformMachine(t testing.TB, code []byte) *Machine {
    t.Helper()
    useTestEngine(t)

    text := make([]byte, page)

    copy(text, code)

    image := &Image{
        entry: rasterPage,
        stack: transformMatrix + page,
        objects: []object{
            {addr: rasterPage, data: text, flags: trapPermissions},
            {addr: transformMatrix, data: make([]byte, page), flags: dataPermissions},
        },
    }
    m := &Machine{Image: image}

    m.setup(image, "TRANSFORM.EXE", "")

    return m
}

// TestX87TransformPrecision exercises cancellation and halfway cases that
// the exactly representable timing matrix cannot distinguish. FNINIT selects
// extended intermediates and round-to-nearest-even. Only FSTP rounds to REAL4.
func TestX87TransformPrecision(t *testing.T) {
    const (
        large     = 0x1p60  // Adding one survives a 64-bit significand but not a 53-bit one.
        half      = 0x1p-24 // Half the spacing above 1 in binary32.
        extra     = 0x1p-54 // Break a single-precision tie below binary64 resolution.
        unit      = 1       // Multiplication by an all-ones vector leaves every term unchanged.
        single    = 1       // One pass through all four rows.
        exhausted = 0       // DEC has consumed the only vector.
    )

    code := append([]byte{0xdb, 0xe3}, transformCode(true)...) // FNINIT
    m := transformMachine(t, code)

    defer m.cpu.Close()

    matrix := [...]float32{
        large, unit, -large, 0,
        unit, half, extra, 0,
        unit, half, 0, 0,
        unit, 3 * half, 0, 0,
    }

    for i, value := range matrix {
        m.words(transformMatrix + i * dwordBytes, int(math.Float32bits(value)))
    }

    for i := range transformOrder {
        m.words(transformInput + i * dwordBytes, transformWord(unit, true))
    }

    m.set(si, transformMatrix)
    m.set(di, transformInput)
    m.set(bx, transformOutput)
    m.set(cx, single)

    //the web CPU charges whole blocks, so use a normal bounded callback
    micros, count := cpuSlice(interactiveInstructions, false)
    rc := m.emulate(rasterPage, micros, count)

    if rc != ucException || m.reg(ip) != rasterPage + len(code) || m.reg(cx) != exhausted ||
        m.reg(di) != transformOutput || m.reg(bx) != transformInput {
        t.Fatalf("x87 precision stop %d at %#x, ECX=%d", rc, m.reg(ip), m.reg(cx))
    }

    //the two exact ties round to the adjacent even significands
    expected := [...]float32{unit, unit + 2 * half, unit, unit + 4 * half}

    for row, value := range expected {
        got := uint32(m.word(transformOutput + row * dwordBytes))

        if want := math.Float32bits(value); got != want {
            t.Errorf("x87 transform row %d stored %#08x, want %#08x", row, got, want)
        }
    }
}

// benchmarkTransform measures only guest execution. Each mode owns a fresh
// engine so a cached translation cannot outlive a change of counting mode.
func benchmarkTransform(b *testing.B, x87, timed bool) {
    const (
        transformRowInstructions  = 12 // Four load/multiply pairs, three additions and one store.
        transformLoopInstructions = 3  // Exchange buffers, decrement and branch.
        stepsPerVector            = transformOrder * transformRowInstructions + transformLoopInstructions
        trapAllowance             = 1               // Execute INT3 after the last branch falls through.
        timeout                   = 2 * time.Second // Fail a stalled isolated loop well beyond its usual duration.
        exhausted                 = 0               // Final ECX after the last DEC.
    )

    code := transformCode(x87)
    m := transformMachine(b, code)

    defer m.cpu.Close()

    //the translation and reflection keep every intermediate exactly representable
    matrix := [...]int{
        0, -1, 0, 3,
        1, 0, 0, 2,
        0, 0, -1, 1,
        0, 0, 0, 1,
    }

    for i, value := range matrix {
        m.words(transformMatrix + i * dwordBytes, transformWord(value, x87))
    }

    var micros uint64
    var instructions uintptr

    if timed {
        micros = uint64(timeout.Microseconds())
    } else if runtime.GOOS == "js" {
        //a regular browser callback covers the full loop in whole CPU budget units
        micros, instructions = cpuSlice(interactiveInstructions, false)
    } else {
        instructions = transformSteps * stepsPerVector + trapAllowance
    }

    b.ResetTimer()
    b.StopTimer()

    //one untimed warmup populates the translator cache and validates the stop
    for run := range b.N + 1 {
        for i, value := range [...]int{5, 7, -3, 1} {
            m.words(transformInput + i * dwordBytes, transformWord(value, x87))
        }

        m.words(transformOutput, 0, 0, 0, 0)
        m.set(si, transformMatrix)
        m.set(di, transformInput)
        m.set(bx, transformOutput)
        m.set(cx, transformSteps)

        if run > 0 {
            b.StartTimer()
        }

        rc := m.emulate(rasterPage, micros, instructions)

        b.StopTimer()

        if rc != ucException || m.reg(ip) != rasterPage + len(code) || m.reg(cx) != exhausted ||
            m.reg(di) != transformOutput || m.reg(bx) != transformInput {
            b.Fatalf(
                "transform stop %d at %#x, ECX=%d EDI=%#x EBX=%#x",
                rc,
                m.reg(ip),
                m.reg(cx),
                m.reg(di),
                m.reg(bx),
            )
        }

        //both the penultimate and final transforms must match
        for i, value := range [...]int{-4, -2, -3, 1, 5, -2, 4, 1} {
            word := m.word(transformInput + i * dwordBytes)

            if want := transformWord(value, x87); uint32(word) != uint32(want) {
                b.Fatalf("component %d was %#x, want %#x", i, word, want)
            }
        }
    }

    b.ReportMetric(float64(b.Elapsed().Nanoseconds()) / float64(b.N * transformSteps), "ns/vector")
}

// BenchmarkGuestTransform compares legacy x87 with an equal-length integer
// kernel under each host's usual instruction counter. Only the native CPU
// can also run the control with an isolated timer in place of the counter.
func BenchmarkGuestTransform(b *testing.B) {
    cases := []struct {
        name       string
        x87, timed bool
    }{
        {"x87/counted", true, false},
        {"x87/timed", true, true},
        {"integer/counted", false, false},
        {"integer/timed", false, true},
    }

    for _, test := range cases {
        if test.timed && runtime.GOOS == "js" {
            continue
        }

        b.Run(test.name, func(b *testing.B) {
            benchmarkTransform(b, test.x87, test.timed)
        })
    }
}
