package pm

import (
    "bytes"
    "testing"
    "time"
)

// TestProcessBoundaries checks thread-local nesting, virtual process IDs
// and transfers between two independent emulated address spaces.
func TestProcessBoundaries(t *testing.T) {
    m := newAPIMachine(t)
    child := newAPIMachine(t)
    child.parent = m
    m.toolsRunning[0] = child

    const out = rasterPage

    if callOrdinal(t, m, "DOSCALLS.380", out) != 0 ||
        callOrdinal(t, m, "DOSCALLS.380", out) != 0 || m.word(out) != 2 {
        t.Fatal("must-complete nesting")
    }

    m.workerID = 2

    if callOrdinal(t, m, "DOSCALLS.381", out) == 0 {
        t.Fatal("worker released the main thread's nesting")
    }

    m.workerID = 0

    if callOrdinal(t, m, "DOSCALLS.381", out) != 0 || m.word(out) != 1 {
        t.Fatal("main thread lost its nesting")
    }

    const sharedAccess = objGettable | pagCommit | dataPermissions

    if m.dosAllocSharedMem(params{out, nullPointer, page, sharedAccess}) != rcOK {
        t.Fatal("shared allocation failed")
    }

    base := m.word(out)

    m.words(base, 0xdecaf)

    if callOrdinal(t, child, "DOSCALLS.302", base, dataPermissions) != rcOK || child.word(base) != 0xdecaf ||
        callOrdinal(t, child, "DOSCALLS.302", base + page, 3) != 487 {
        t.Fatal("incorrect shared memory attachment")
    }

    child.words(base, 1)

    if m.word(base) != 0xdecaf || callOrdinal(t, m, "DOSCALLS.235", 1, 17) != 303 ||
        callOrdinal(t, m, "DOSCALLS.235", 1, 2) != 0 || !child.stopped || m.stopped {
        t.Fatal("child termination or VM boundary")
    }
}

// newCallbackMachine runs a small guest callback at rasterPage with a
// writable parameter page and an isolated, bounded execution budget.
func newCallbackMachine(t *testing.T, code []byte) *Machine {
    t.Helper()
    useTestEngine(t)

    const base = rasterPage

    pageData := make([]byte, page)

    copy(pageData, code)

    im := &Image{
        stack: base + page,
        objects: []object{{
            addr:  base,
            data:  pageData,
            flags: 7,
        }},
    }
    m := &Machine{
        alloc:        make(map[int]int),
        Image:        im,
        Presentation: newPresentation(),
        deadline:     time.Now().Add(5 * time.Second),
        budget:       32,
        instructions: 10000,
    }

    m.setup(im, "TEST.EXE", "")
    t.Cleanup(m.Close)

    return m
}

// TestGuestExceptions calls a real 32-bit handler from a software exception
// and unwinds only the registration records preceding the requested target.
func TestGuestExceptions(t *testing.T) {
    const (
        base   = rasterPage
        first  = base + 64
        second = base + 80
        report = base + 128
    )

    //the handler increments the counter at registration+8 and returns -1
    handler := []byte{
        0x8b, 0x44, 0x24, 0x08,
        0xff, 0x40, 0x08,
        0xb8, 0xff, 0xff, 0xff, 0xff,
        0xc3,
    }

    m := newCallbackMachine(t, handler)

    m.words(tib, first)
    m.words(first, second, base, 0)
    m.words(second, 0xffffffff, base, 0)
    m.words(report, 0xe0000123, 0, 0, 0, 0)

    if callOrdinal(t, m, "DOSCALLS.356", report) != 0 ||
        m.word(first + 8) != 1 ||
        m.word(second + 8) != 0 {
        t.Fatal("exception did not stop at the first handler")
    }

    if callOrdinal(t, m, "DOSCALLS.357", second, 0, report) != 0 ||
        m.word(first + 8) != 2 ||
        m.word(tib) != second ||
        m.word(report + 4) & 2 == 0 {
        t.Fatal("targeted unwind consumed the wrong registration")
    }

    if callOrdinal(t, m, "DOSCALLS.357", 0, 0, 0) != 0 ||
        m.word(second + 8) != 1 ||
        m.word(tib) != 0xffffffff {
        t.Fatal("exit unwind left a registration on the TIB")
    }
}

// TestUnwindTarget runs the import trap so the CPU loop must resume at
// the supplied target with the return address already removed.
func TestUnwindTarget(t *testing.T) {
    const (
        unwindSlot = 0               // DosUnwindException is the fixture's only import.
        target     = rasterPage + 64 // Keep the continuation separate from the caller.
        arguments  = 3 * dwordBytes  // Registration, target IP and report.
        marker     = 47              // Distinguish the continuation from the API's own return code.
    )

    //push a null report, the target and a null registration, then call the trap
    caller := le.AppendUint32([]byte{0x6a, nullPointer, 0x68}, target)
    caller = append(caller, 0x6a, nullPointer, 0xb8)
    caller = le.AppendUint32(caller, uint32(trapAddress(unwindSlot)))
    caller = append(caller, 0xff, 0xd0, 0x0f, 0x0b)
    m := newCallbackMachine(t, caller)

    m.bindImports([]string{"DOSCALLS.357"})

    //discard the three arguments, return the marker and resume the caller
    m.write(target, []byte{0x83, 0xc4, arguments, 0xb8, marker, 0, 0, 0, 0xc3})

    if got := m.invoke(rasterPage); got != marker {
        t.Fatalf("unwind returned %d, want %d", got, marker)
    }
}

// testPipeInbound and testPipeMode select one nonblocking, inbound pipe
// instance. Tests add NP_TYPE_MESSAGE separately to check the client's view.
const (
    testPipeInbound   = 0 // NP_ACCESS_INBOUND
    testPipeInstances = 1
    testPipeMode      = pipeNoWait | testPipeInstances
    testPipeOpen      = openShareDenyNone | openAccessWriteOnly
)

// TestFileAndPipeServices checks reuse of a disconnected virtual pipe,
// immediate write visibility and pagination of extended attribute names.
func TestFileAndPipeServices(t *testing.T) {
    m := newAPIMachine(t)
    m.Child = &ChildProgram{}

    const (
        name         = rasterPage
        out          = name + 64
        data         = name + 128
        clientHandle = out + dwordBytes
        action       = clientHandle + dwordBytes
        waitMS       = 1 // Shortest nonzero timeout for DosWaitNPipe.
    )

    m.putText(name, "\\PIPE\\LOCAL", 64)

    if m.dosCreateNPipe(params{name, out, testPipeInbound, testPipeMode}) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.241", m.word(out)) != rcPipeNotConnected ||
        callOrdinal(t, m, "DOSCALLS.253", name, waitMS) != rcOK {
        t.Fatal("private pipe missing")
    }

    server := m.word(out)

    if m.dosOpen(params{name, clientHandle, action, 0, 0, openActionOpenIfExists, testPipeOpen}) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.253", name, waitMS) != wait {
        t.Fatal("busy instance did not wait")
    }

    //expire the simulated owner wait without sleeping on the test host
    m.mainPipe.deadline = time.Now().Add(-time.Millisecond)

    if callOrdinal(t, m, "DOSCALLS.253", name, waitMS) != rcSemTimeout ||
        callOrdinal(t, m, "DOSCALLS.242", server) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.241", server) != rcPipeNotConnected ||
        callOrdinal(t, m, "DOSCALLS.253", name, waitMS) != rcOK ||
        m.pipes[m.word(clientHandle)] != nil {
        t.Fatal("disconnected pipe kept a client")
    }

    if callOrdinal(t, m, "DOSCALLS.254", 0xffffffff) != 0 ||
        callOrdinal(t, m, "DOSCALLS.254", 700) != 6 {
        t.Fatal("bad file flush handle")
    }

    key, err := m.Drive.Put("NOTES.TXT", nil)

    if err != nil {
        t.Fatal(err)
    }

    m.putText(name, key, 64)
    m.words(out, 10)

    list := []byte{
        28, 0, 0, 0,
        12, 0, 0, 0, 0, 1, 2, 0, 'A', 0, 3, 4,
        0, 0, 0, 0, 0, 1, 2, 0, 'B', 0, 5, 6,
    }
    m.Drive.ea = map[string][]byte{key: list}

    if callOrdinal(t, m, "DOSCALLS.372", 1, name, 1, data, 32, out, 1) != 0 ||
        m.word(out) != 2 || m.word(data) != 12 || m.word(data + 12) != 0 ||
        !bytes.Equal(m.read(data + 20, 2), []byte{'B', 0}) {
        t.Fatal("bad DENA2 chain")
    }

    m.words(out, 1)

    if callOrdinal(t, m, "DOSCALLS.372", 1, name, 2, data, 10, out, 1) != 0 ||
        m.word(out) != 1 || m.read(data + 8, 1)[0] != 'B' {
        t.Fatal("attribute enumeration did not resume at the requested entry")
    }
}
