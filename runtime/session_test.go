package pm

import (
    "bytes"
    "testing"
    "time"
)

// TestVirtualSessions exercises the guest buffers without an application
// archive. Only the test machine's private page is mapped.
func TestVirtualSessions(t *testing.T) {
    useTestEngine(t)
    bindCPU()

    const addr = 0x1000000

    m := &Machine{
        Drive:        NewDrive(),
        Presentation: newPresentation(),
    }

    uc(openCPU(4, 4, &m.handle))

    defer m.cpu.Close()

    uc(memMap(m.handle, addr, 4096, 3))

    checkDetachedSession(t, m, addr)
    checkVirtualMedia(t, m, addr)
    checkEntryTransfer(t, m, addr)
    checkChildResults(t, m, addr)
}

// checkDetachedSession verifies module notification, shutdown and denial of
// inspection requests, including requests for an unrelated process.
func checkDetachedSession(t *testing.T, m *Machine, addr int) {
    t.Helper()

    m.words(addr, terminalPID, 0, 21)

    if m.debugDetached(addr) != 5 {
        t.Fatal("accepted a debug connection without a detached launch")
    }

    m.term = &terminal{debugSession: true}

    if m.debugDetached(addr) != 0 || m.word(addr + 8) != 0 {
        t.Fatal("connection failed")
    }

    m.words(addr + 8, 10)

    if m.debugDetached(addr) != 0 || int32(m.word(addr + 8)) != -8 || m.word(addr + 32) != 1 {
        t.Fatal("missing main module")
    }

    m.words(addr + 8, 10)

    if m.debugDetached(addr) != 0 || m.word(addr + 8) != 0 {
        t.Fatal("unexpected repeat module notification")
    }

    m.words(addr + 8, 22)

    if m.debugDetached(addr) != 5 {
        t.Fatal("permitted a memory read")
    }

    m.words(addr, terminalPID + 1, 0, 21)

    if m.debugDetached(addr) != 5 {
        t.Fatal("accepted an unrelated process")
    }

    m.words(addr, terminalPID, 0, 8)

    if m.debugDetached(addr) != 0 || m.term.debugSession {
        t.Fatal("session survived termination")
    }
}

// checkVirtualMedia verifies device isolation, a bounded track transfer and
// the read-only policy for optical media.
func checkVirtualMedia(t *testing.T, m *Machine, addr int) {
    t.Helper()

    if m.physicalDisk(params{1, addr, 2}) != 0 || m.word(addr) & 65535 != 0 {
        t.Fatal("ordinary session advertised physical disks")
    }

    m.media = &virtualMedia{}

    m.write(addr, []byte("1:"))

    if m.physicalDisk(params{2, addr + 4, 2, addr, 2}) != 0 {
        t.Fatal("open virtual disk")
    }

    handle := m.word(addr + 4) & 65535
    read := params{handle, 9, 0x64, addr + 16, 13, 0, addr + 256, 512, addr + 8}

    m.write(addr + 16, []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 0, 2})
    m.write(addr + 256, bytes.Repeat([]byte{255}, 512))

    if m.deviceControl(read) != 0 || m.word(addr + 8) != 512 ||
        !bytes.Equal(m.read(addr + 256, 512), make([]byte, 512)) {
        t.Fatal("incomplete sector")
    }

    m.write(addr + 17, []byte{diskHeads, 0})

    if m.deviceControl(read) != 87 {
        t.Fatal("accepted a head outside the disk")
    }

    m.write(addr + 17, []byte{0, 0, 0, diskCylinders >> 8})

    if m.deviceControl(read) != 87 {
        t.Fatal("accepted a cylinder outside the disk")
    }

    m.write(addr + 17, []byte{0, 0, 0, 0})

    read[7] = 511

    if m.deviceControl(read) != 87 {
        t.Fatal("accepted a short destination")
    }

    if m.physicalDisk(params{3, 0, 0, addr + 4, 2}) != 0 || m.deviceControl(read) != 6 {
        t.Fatal("stale device handle")
    }

    const opticalMode = openDASD | openFailOnError | openShareDenyReadWrite | openAccessReadOnly

    if m.openDevice("D:", opticalMode) != cdDrive || m.dosWrite(params{cdDrive}) != rcAccessDenied {
        t.Fatal("optical drive must be read-only")
    }
}

// TestToolTurns checks that a helper can return after an import even if
// another thread is continuously runnable. No application ZIP is required.
func TestToolTurns(t *testing.T) {
    useTestEngine(t)

    //the worker loops on a short jump until the main thread returns
    page := make([]byte, 4096)

    copy(page, []byte{0xeb, 0xfe})

    im := &Image{
        objects: []object{{
            addr:  heap,
            data:  page,
            flags: 7,
        }},
        entry: traps + 2,
        stack: heap + len(page),
    }
    parent := &Machine{
        Profile:  BenchmarkProfile(),
        Tools:    map[string][]byte{"tool": nil},
        sliceEnd: time.Now().Add(time.Minute),
        yieldUI: func(error) bool {
            return true
        },
    }
    child := &Machine{
        parent:       parent,
        Image:        im,
        Presentation: newPresentation(),
        ExitCode:     -1,

        workers: []worker{{
            id:    2,
            entry: heap,
            stack: 16384,
        }},

        media:       &virtualMedia{},
        initialized: true,
        budget:      1000,
        deadline:    time.Now().Add(time.Second),
    }

    child.bindImports([]string{"DOSCALLS.229"})
    child.setup(im, "TOOL.EXE", "")

    defer child.Close()

    for !child.stopped {
        child.advanceTool()
    }

    if child.ExitCode != 0 || child.Calls != 1 || len(child.workers) != 1 ||
        child.workers[0].ctx == 0 {
        t.Fatalf(
            "tool exit %d after %d calls with %d workers",
            child.ExitCode,
            child.Calls,
            len(child.workers),
        )
    }
}

// checkChildResults collects completed children out of order and checks
// that polling a blocked sibling leaves both its ID and status intact.
func checkChildResults(t *testing.T, m *Machine, addr int) {
    t.Helper()

    const first = 2
    const second = 3

    media := &virtualMedia{
        ready: map[int]time.Time{0: time.Now().Add(time.Minute)},
    }
    pending := &Machine{
        media:    media,
        deadline: time.Now().Add(2 * time.Minute),
        ExitCode: -1,
    }
    completed := &Machine{stopped: true, ExitCode: 73}
    request := params{0, 1, addr, addr + 8, first}

    m.toolsRunning[0] = pending
    m.toolsRunning[1] = completed

    if m.waitTool(request) != 129 || m.toolsRunning[0] != pending {
        t.Fatal("poll consumed a running tool")
    }

    request[4] = second

    if m.waitTool(request) != 0 || m.word(addr) != 0 ||
        m.word(addr + 4) != 73 || m.word(addr + 8) != second {
        t.Fatal("wrong result for the second child")
    }

    if m.waitTool(request) != 128 {
        t.Fatal("collected the same child twice")
    }

    pending.stopped = true
    pending.ExitCode = 19
    request[4] = 0

    if m.waitTool(request) != 0 || m.word(addr + 4) != 19 || m.word(addr + 8) != first {
        t.Fatal("wait for any child lost the first result")
    }
}

// checkEntryTransfer round-trips a CP850 buffer and checks line indexing.
func checkEntryTransfer(t *testing.T, m *Machine, addr int) {
    t.Helper()

    const field = 17

    text := []byte("First\r\nSecond")

    m.write(addr + 64, text)
    m.words(addr, 0, len(text))
    m.multilineMessage(field, 0x1c2, addr + 64, len(text))

    if m.multilineMessage(field, 0x1c3, addr, len(text)) != len(text) ||
        m.multilineMessage(field, 0x1bd, 1, 0) != 7 {
        t.Fatal("invalid MLE insertion or second line offset")
    }

    m.words(addr, 0)
    m.multilineMessage(field, 0x1c2, addr + 128, len(text))
    m.multilineMessage(field, 0x1c4, addr, addr + 4)

    if !bytes.Equal(m.read(addr + 128, len(text)), text) {
        t.Fatal("MLE export changed the text")
    }
}
