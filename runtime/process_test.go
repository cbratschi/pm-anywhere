package pm

import (
    "strings"
    "testing"
    "time"
)

// apiSurfaceExtent sets the square client size in guest pixels for API tests.
const apiSurfaceExtent = 64

// newAPIMachine maps the process information block and a small scratch stack
// for direct ordinal calls. It does not need a proprietary guest executable.
func newAPIMachine(t testing.TB) *Machine {
    t.Helper()

    m := newRasterMachine(t, apiSurfaceExtent, apiSurfaceExtent)
    m.Image = &Image{}
    m.Drive = NewDrive()
    m.alloc = make(map[int]int)
    m.shared = make(map[string]int)
    m.events = make(map[int]int)
    m.ExitCode = -1

    uc(memMap(m.handle, gdt, 0x9000, 3))
    m.set(sp, rasterPage + page)
    m.words(pib, 1, 0, 1)

    return m
}

// callOrdinal invokes the handler used by a real imported LX call. It fails
// on an unknown ordinal instead of silently accepting a default return value.
func callOrdinal(t *testing.T, m *Machine, key string, args ...int) int {
    t.Helper()

    var p params

    if copy(p[:], args) != len(args) {
        t.Fatal("too many guest arguments")
    }

    spec := exports.resolve(key)

    if spec == nil {
        t.Fatalf("missing import %s", key)
    }

    slot := boundImport{flatExport: spec}

    return slot.invoke(m, p)
}

// waitForSignal lets a one-argument guest thread wait indefinitely on its
// event. The OS/2 thread entry point receives only the event handle.
func waitForSignal(m *Machine, p params) int {
    p[1] = 0xffffffff

    return m.winWaitEventSem(p)
}

// TestNestedWorkerWait runs two guest threads while a PM callback waits.
// The first thread must block on its own event without preventing the second
// thread from waking the caller. A later post must resume the first thread.
func TestNestedWorkerWait(t *testing.T) {
    useTestEngine(t)

    im := &Image{
        stack: rasterPage + page,
        objects: []object{{
            addr:  rasterPage,
            data:  make([]byte, page),
            flags: 3,
        }},
    }

    m := &Machine{
        Image:        im,
        Presentation: newPresentation(),
        events: map[int]int{
            7: 0,
            8: 0,
        },
        workers: []worker{{
            id:    2,
            entry: traps + 2,
            stack: 16384,
            arg:   7,
        }, {
            id:    3,
            entry: traps + 4,
            stack: 16384,
            arg:   8,
        }},
        deadline:     time.Now().Add(5 * time.Second),
        budget:       32,
        instructions: 10000,
    }

    m.bindImports([]string{"PMWIN.978", "DOSCALLS.328"})

    //override only this worker's one-argument fixture
    waiter := *m.imports[0].flatExport
    waiter.call = waitForSignal
    m.imports[0].flatExport = &waiter

    m.setup(im, "TEST.EXE", "")
    t.Cleanup(m.Close)

    result := m.invoke(traps + 2, 8)

    if result != 0 || len(m.blocked) != 1 || m.blocked[0].event != 7 ||
        len(m.workers) != 0 || m.depth != 0 || m.workerDepth != 0 {
        t.Fatalf("callback result %d, blocked threads %+v", result, m.blocked)
    }

    if callOrdinal(t, m, "DOSCALLS.328", 7) != 0 || len(m.workers) != 1 {
        t.Fatal("the blocked worker did not receive its signal")
    }

    m.runWorker()

    if len(m.blocked) != 0 || len(m.workers) != 0 || m.threadSlots != 0 {
        t.Fatal("the resumed worker did not release its stack")
    }
}

// interactiveLoop places a counter loop in its own executable page. A zero
// counter selects an infinite loop. Both run without calling an OS/2 API.
func interactiveLoop(t *testing.T, count int) *Machine {
    t.Helper()

    const code = rasterPage + page

    m := newAPIMachine(t)
    m.manualFrame = true
    m.canOpenModal = true

    t.Cleanup(m.Close)
    uc(memMap(m.handle, code, page, 5))
    uc(memMap(m.handle, traps, page, 5))
    m.write(traps, []byte{0xcc})
    m.set(ip, code)

    if count == 0 {
        m.write(code, []byte{0xeb, 0xfe})
    } else {
        //decrement ECX until zero, then return through the process exit stub
        m.set(cx, count)
        m.set(sp, rasterPage + page - 4)
        m.words(m.reg(sp), traps)
        m.write(code, []byte{0x49, 0x75, 0xfd, 0xc3})
    }

    return m
}

// TestWindowAllowance checks an event that builds a new page of controls.
// The first child gets the remaining frame time. Later children share it,
// and the next batch request inherits none of it.
func TestWindowAllowance(t *testing.T) {
    const static = 0xffff0005

    m := newAPIMachine(t)
    m.Image.kind = 3
    m.initialized = true
    m.canOpenModal = true
    m.resume = func() (error, bool) {
        return nil, true
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    deadline := m.deadline.Add(7 * time.Second)
    budget := m.budget

    for id := 1; id <= 3; id++ {
        args := params{
            0:  m.clientHWND,
            1:  static,
            10: id,
        }

        handle := m.winCreateWindow(args)

        if handle == 0 || m.deadline != deadline || m.windowAllowance != 0 || m.budget != budget {
            t.Fatalf("control %d received a different time or call limit", id)
        }
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.windowAllowance == 0 || !m.deadline.Before(deadline) {
        t.Fatal("the next input did not start with its own allowance")
    }

    if err := m.RunBatch(); err != nil {
        t.Fatal(err)
    }

    if m.windowAllowance != 0 {
        t.Fatal("a batch inherited the previous event's window allowance")
    }
}

// TestPMStartupLimits checks the deadline on the first ordinary PM run.
// Later input, VIO programs and benchmark jobs keep their original limits.
// Even the extended startup consumes the same number of dispatch iterations.
func TestPMStartupLimits(t *testing.T) {
    const (
        windowProgram = 3                // LX application type requiring PM.
        textProgram   = 2                // LX application type compatible with PM.
        initialFrame  = 10 * time.Second // Total time for a new window hierarchy.
        inputLimit    = 3 * time.Second  // Ordinary PM event or a timed program launch.
        runCalls      = 1                // The synthetic process only dispatches its exit.
    )

    type startupCase struct {
        name        string
        kind        int
        initialized bool
        tools       map[string][]byte
        profile     LaunchProfile
        want        time.Duration
        window      time.Duration
    }

    cases := []startupCase{{
        name: "first PM frame",
        kind: windowProgram,
        want: initialFrame,
    }, {
        name:        "later input",
        kind:        windowProgram,
        initialized: true,
        want:        inputLimit,
        window:      initialFrame - inputLimit,
    }, {
        name: "text mode",
        kind: textProgram,
        want: inputLimit,
    }, {
        name:  "helper authorization alone",
        kind:  windowProgram,
        tools: map[string][]byte{"TOOL.EXE": nil},
        want:  initialFrame,
    }, {
        name:    "timed job without helpers",
        kind:    windowProgram,
        profile: LaunchProfile{TimedJobs: true},
        want:    inputLimit,
    }, {
        name:    "benchmark with helpers",
        kind:    windowProgram,
        tools:   map[string][]byte{"TOOL.EXE": nil},
        profile: BenchmarkProfile(),
        want:    inputLimit,
    }}

    for _, test := range cases {
        m := interactiveLoop(t, 1)
        m.manualFrame = false
        m.canOpenModal = false
        m.AsyncStartup = true
        m.Image.kind = test.kind
        m.initialized = test.initialized
        m.Tools = test.tools
        m.Profile = test.profile

        start := time.Now()

        if err := m.Run(); err != nil {
            t.Fatalf("%s: %v", test.name, err)
        }

        if m.deadline.Before(start.Add(test.want)) ||
            m.deadline.After(time.Now().Add(test.want)) ||
            m.windowAllowance != test.window ||
            m.budget != interactiveCallLimit - runCalls || m.resume != nil || m.Busy() {
            t.Fatalf(
                "%s: elapsed allowance %s, window reserve %s, remaining calls %d, busy %v",
                test.name,
                m.deadline.Sub(start),
                m.windowAllowance,
                m.budget,
                m.Busy(),
            )
        }
    }
}

// TestStartupSlice forces a host yield before the last permitted guest call.
// Standard and manual frames must preserve the deadline and return path.
func TestStartupSlice(t *testing.T) {
    checkStartupSlice(t, false)
    checkStartupSlice(t, true)
}

// checkStartupSlice resumes one startup after the host consumes its time slice.
// The yield itself must not consume a guest call.
func checkStartupSlice(t *testing.T, manual bool) {
    t.Helper()

    m := interactiveLoop(t, 1)
    m.manualFrame = manual
    deadline := time.Now().Add(time.Minute)
    yields := 0

    m.AsyncStartup = true
    m.deadline = deadline
    m.budget = 1
    m.yieldUI = func(err error) bool {
        if err != nil || !m.Busy() {
            t.Fatalf("startup yield returned %v, busy %v", err, m.Busy())
        }

        yields++

        return true
    }

    done := m.execute()

    if !done || yields != 1 || m.Busy() || m.deadline != deadline || m.budget != 0 {
        t.Fatalf("returned %v after %d yields with %d calls left", done, yields, m.budget)
    }
}

// TestInteractiveSlices runs a computation past the first CPU slice and
// verifies that resuming it preserves the register state and accounting.
func TestInteractiveSlices(t *testing.T) {
    m := interactiveLoop(t, 33000000)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    deadline := m.deadline

    for m.Busy() {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    if m.ExitCode != 0 || m.reg(cx) != 0 || m.budget > 79998 ||
        !deadline.Equal(m.deadline) {
        t.Fatalf("exit %d, remaining count %d, budget %d", m.ExitCode, m.reg(cx), m.budget)
    }
}

// TestInteractiveLimits proves that a loop without an import still obeys
// both the wall clock and the outer call limit, including after a UI yield.
func TestInteractiveLimits(t *testing.T) {
    for _, budget := range []int{1, 80000} {
        m := interactiveLoop(t, 0)
        err := m.run(runLimits{action: 120 * time.Millisecond}, budget, 3000000)

        for err == nil && m.Busy() {
            err = m.Run()
        }

        if err == nil || !strings.Contains(err.Error(), "execution budget exceeded") ||
            !m.stopped || m.Busy() {
            t.Fatalf("loop with budget %d did not terminate safely, error %v", budget, err)
        }
    }
}

// TestProcessCalls exercises thread identity, explicit suspension during
// an event wait, signal acknowledgment and type queries without loading a DLL.
func TestProcessCalls(t *testing.T) {
    m := newAPIMachine(t)
    m.workers = []worker{{id: 2}}
    m.blocked = []worker{{id: 3, event: 7}}
    m.process.pendingSignals = 1 << 4

    if callOrdinal(t, m, "DOSCALLS.460", 1, 2) != 0 ||
        callOrdinal(t, m, "DOSCALLS.460", 1, 4) != 309 ||
        callOrdinal(t, m, "DOSCALLS.460", 86, 1) != 303 {
        t.Fatal("guest PID or TID was not checked")
    }

    if callOrdinal(t, m, "DOSCALLS.238", 2) != 0 ||
        callOrdinal(t, m, "DOSCALLS.238", 3) != 0 {
        t.Fatal("could not suspend both workers")
    }

    m.signalWorkers(7)

    if len(m.workers) != 0 || m.resumeWorker(3) != 0 ||
        m.resumeWorker(2) != 0 || len(m.workers) != 2 {
        t.Fatal("an event bypassed suspension or a ready worker was lost")
    }

    if callOrdinal(t, m, "DOSCALLS.418", 2) != 209 ||
        callOrdinal(t, m, "DOSCALLS.418", 4) != 0 || m.process.pendingSignals != 0 {
        t.Fatal("signal acknowledgment did not validate and clear the flag")
    }

    if callOrdinal(t, m, "DOSCALLS.586", dosModule, 981, 0, rasterPage) != 0 ||
        m.word(rasterPage) != 1 || len(m.imports) != 0 ||
        callOrdinal(t, m, "DOSCALLS.586", dosModule, 65000, 0, rasterPage) != 127 {
        t.Fatal("procedure type query registered a stub or reported a missing export")
    }
}

// TestPrivateLibraryPath verifies path expansion without changing the host
// environment or the set of modules available to the guest.
func TestPrivateLibraryPath(t *testing.T) {
    m := newAPIMachine(t)

    m.putText(rasterPage, "C:\\LIB", 64)
    m.putText(rasterPage + 64, "%BEGINLIBPATH%;D:\\BIN", 64)

    if callOrdinal(t, m, "DOSCALLS.873", rasterPage, 1) != 0 ||
        callOrdinal(t, m, "DOSCALLS.873", rasterPage + 64, 2) != 0 ||
        callOrdinal(t, m, "DOSCALLS.874", rasterPage + 128, 2) != 0 ||
        m.text(rasterPage + 128) != "C:\\LIB;D:\\BIN" {
        t.Fatal("extended library path did not round-trip")
    }

    if callOrdinal(t, m, "DOSCALLS.874", rasterPage, 4) != 87 {
        t.Fatal("unknown library path was accepted")
    }
}

// TestMemoryQuery checks contiguous ranges before and after changing or
// freeing the middle page of a three-page guest allocation.
func TestMemoryQuery(t *testing.T) {
    const (
        count           = rasterPage + dwordBytes
        flags           = count + dwordBytes
        allocationBytes = 3 * page // A decommitted page between two accessible pages.
        committedAccess = pagCommit | dataPermissions
        probeLength     = 1 // One byte at the start of the missing page.
    )

    m := newAPIMachine(t)

    if rc := m.dosAllocMem(params{rasterPage, allocationBytes, committedAccess}); rc != rcOK {
        t.Fatalf("allocation returned %d", rc)
    }

    base := m.word(rasterPage)

    m.words(base + page, 999)

    if rc := m.dosSetMem(params{base + page, page, pagDecommit}); rc != rcOK {
        t.Fatalf("decommit returned %d", rc)
    }

    for _, c := range []struct {
        address int
        access  int
    }{{
        address: base,
        access:  pagBase | committedAccess,
    }, {
        address: base + page,
        access:  0,
    }, {
        address: base + 2 * page,
        access:  committedAccess,
    }} {
        m.words(count, 3 * page)

        if callOrdinal(t, m, "DOSCALLS.306", c.address, count, flags) != 0 ||
            m.word(count) != page || m.word(flags) != c.access {
            t.Fatalf("unexpected range at %#x", c.address)
        }
    }

    var probe byte

    if memRead(m.handle, uint64(base + page), &probe, probeLength) == ucSuccess ||
        m.dosSetMem(params{base + page, page, pagCommit | pagDefault}) != rcOK ||
        m.word(base + page) != 0 || m.dosFreeMem(params{base}) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.306", base, count, flags) != 0 ||
        m.word(flags) != pagFree {
        t.Fatal("released bytes or page attributes were retained")
    }
}

// TestPipeAndQueueState distinguishes the two ends of a named pipe and
// verifies that queue handles share priority order, IDs and notifications.
func TestPipeAndQueueState(t *testing.T) {
    const (
        name           = rasterPage
        mode           = testPipeMode | pipeTypeMessage | pipeReadMessage
        expectedServer = 0xc501 // Server end, nonblocking, message type and read mode, one instance.
        expectedClient = 0x0401 // Only the message type and instance count carry over.
        out            = rasterPage + 128
        count          = out + 8
        ptr            = out + 12
        id             = out + 16
        priority       = out + 20
    )

    m := newAPIMachine(t)
    m.Child = &ChildProgram{}
    m.events[7] = 0

    m.putText(name, "\\PIPE\\APP", 64)

    if m.dosCreateNPipe(params{name, out, testPipeInbound, mode}) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.245", m.word(out), count) != rcOK ||
        m.word(count) != expectedServer {
        t.Fatal("missing server state")
    }

    if callOrdinal(t, m, "DOSCALLS.241", m.word(out)) != rcPipeNotConnected ||
        m.dosOpen(params{name, out, ptr, 0, 0, openActionOpenIfExists, testPipeOpen}) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.245", m.word(out), count) != rcOK ||
        m.word(count) != expectedClient {
        t.Fatal("incorrect client state")
    }

    m.putText(name, "\\QUEUES\\APP", 64)

    if callOrdinal(t, m, "QUECALLS.15", ptr, out, name) != rcQueueNameNotFound ||
        callOrdinal(t, m, "QUECALLS.16", out, 2, name) != 0 {
        t.Fatal("could not create a private queue")
    }

    owner := m.word(out)

    if callOrdinal(t, m, "QUECALLS.9", owner, out, count, ptr, 0, 1, priority, 7) != 342 ||
        callOrdinal(t, m, "QUECALLS.15", ptr, out, name) != 0 || m.word(ptr) != 1 {
        t.Fatal("could not register a waiter and open the queue")
    }

    writer := m.word(out)

    if callOrdinal(t, m, "QUECALLS.14", writer, 88, 4, name, 2) != 0 ||
        callOrdinal(t, m, "QUECALLS.14", writer, 99, 8, name + 4, 9) != 0 ||
        m.events[7] != 1 {
        t.Fatal("write or one-shot notification failed")
    }

    if callOrdinal(t, m, "QUECALLS.13", owner, out, count, ptr, id, 1, priority, 0) != 0 ||
        m.word(out + 4) != 99 || m.word(ptr) != name + 4 || m.read(priority, 1)[0] != 9 {
        t.Fatal("the highest priority request was not first")
    }

    if callOrdinal(t, m, "QUECALLS.9", owner, out, count, ptr, m.word(id), 1, priority, 0) != 0 ||
        callOrdinal(t, m, "QUECALLS.12", owner, count) != 0 || m.word(count) != 1 {
        t.Fatal("reading a peeked element did not remove it")
    }

    const fifo = 0 // QUE_FIFO for a new queue using the original name.

    if callOrdinal(t, m, "QUECALLS.11", writer) != rcOK ||
        callOrdinal(t, m, "QUECALLS.12", owner, count) != rcQueueInvalidHandle ||
        callOrdinal(t, m, "QUECALLS.16", out, fifo, name) != rcOK ||
        callOrdinal(t, m, "QUECALLS.12", m.word(out), count) != rcOK || m.word(count) != 0 {
        t.Fatal("closing through an owner alias must purge and release the queue")
    }
}
