//go:build !js

package pm

import (
    "runtime"
    "strings"
    "testing"
    "time"
)

// pairedCPUs is the smallest group that can expose a stale read or a lost
// write. Both test threads enter the same guest routine.
const pairedCPUs = 2

// workerPair starts two ready workers with a mapped heap page. A counted
// DEC/JNZ loop lasts longer than the serial probe. The caller supplies the
// code under test, including its return or fault, after that loop.
func workerPair(t *testing.T, body []byte) *Machine {
    t.Helper()

    const (
        loopCount = probeInstructions + 1          // Two guest instructions per iteration.
        result    = rasterPage + page - dwordBytes // Last word of the writable fixture.
    )

    code := []byte{0xb9, 0, 0, 0, 0, 0x49, 0x75, 0xfd}

    le.PutUint32(code[1:], loopCount)

    m := newCallbackMachine(t, append(code, body...))

    if err := m.SetProcessors(pairedCPUs); err != nil {
        t.Fatal(err)
    }

    if rc := m.allocatePages(result, page, false); rc != rcOK || m.word(result) != heap {
        t.Fatalf("test heap mapping: %d", rc)
    }

    m.process.mainSuspended = true

    for index := range pairedCPUs {
        request := params{result, rasterPage, index, createStackCommitted, minWorkerStack}

        if rc := m.enqueueWorker(request); rc != rcOK {
            t.Fatalf("create worker %d: %d", index, rc)
        }
    }

    return m
}

// TestWorkerStartupTurn expires the input slice before a PM owner reaches
// WinGetMsg. Both new threads must start before the host can switch frames.
// Once the probes finish, a long computation must still yield to input.
func TestWorkerStartupTurn(t *testing.T) {
    m := workerPair(t, []byte{nearReturn})
    m.instructions = interactiveInstructions
    m.process.mainSuspended = false
    m.AsyncWorkers = true
    m.sliceEnd = time.Now().Add(-inputSlice)

    for started := range pairedCPUs {
        m.yieldWorkers()

        if m.BackgroundReady() {
            t.Fatalf("returned to the host with only %d of %d workers started", started, pairedCPUs)
        }

        m.runFrameWorker()
    }

    m.yieldWorkers()

    if !m.BackgroundReady() || m.WakeDelay() != nextTurn {
        t.Fatal("the running workers did not yield at the next message wait")
    }
}

// TestSharedWorkerWrites forces two increments of one word. Only the second
// copy is stale, so one re-execution must preserve both updates.
func TestSharedWorkerWrites(t *testing.T) {
    const (
        accepted = 1 // The first writer owns the initial snapshot.
        retried  = 1 // The second writer sees the changed page.
    )

    //lock inc dword ptr [heap] followed by ret
    body := []byte{0xf0, 0xff, 0x05, 0, 0, 0, 0, nearReturn}

    le.PutUint32(body[3:], heap)

    m := workerPair(t, body)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    stats := m.ParallelStats()

    if m.word(heap) != pairedCPUs || stats.Committed != accepted || stats.Replayed != retried {
        t.Fatalf("increments %d, counters %+v", m.word(heap), stats)
    }

    if len(m.workers) != 0 || m.threadSlots != 0 {
        t.Fatal("finished workers retained stacks or runnable contexts")
    }
}

// TestWorkerReadConflict checks the read set separately from the output.
// The second worker reads an old value and writes it to a different page.
func TestWorkerReadConflict(t *testing.T) {
    const (
        output  = heap + page // A different page from the input word.
        result  = rasterPage + page - dwordBytes
        written = 37 // Distinguish the first worker's value from zeroed memory.
        retried = 1  // The reader must revisit its input after the writer.
    )

    //branch on the argument at ESP+4, write the input or copy it into output
    body := []byte{
        0x83, 0x7c, 0x24, 0x04, 0x00, 0x75, 0x0b,
        0xc7, 0x05, 0, 0, 0, 0, written, 0, 0, 0, nearReturn,
        0xa1, 0, 0, 0, 0, 0xa3, 0, 0, 0, 0, nearReturn,
    }

    le.PutUint32(body[9:], heap)
    le.PutUint32(body[19:], heap)
    le.PutUint32(body[24:], output)

    m := workerPair(t, body)

    if rc := m.allocatePages(result, page, false); rc != rcOK || m.word(result) != output {
        t.Fatalf("test output mapping: %d", rc)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.word(output) != written || m.ParallelStats().Replayed != retried {
        t.Fatalf("stale output %d, counters %+v", m.word(output), m.ParallelStats())
    }
}

// TestWorkerImportBoundary requires each guest to post an event exactly once.
// Resolving the trap in a replica must never dispatch a host API.
func TestWorkerImportBoundary(t *testing.T) {
    const eventID = 7 // Process-local event handle that fits in PUSH imm8.

    //mov ebx, DosPostEventSem, push event, call ebx, add esp, 4, ret
    body := []byte{0xbb, 0, 0, 0, 0, 0x6a, eventID, 0xff, 0xd3, 0x83, 0xc4, 4, nearReturn}

    le.PutUint32(body[1:], traps + flatStubBytes)

    m := workerPair(t, body)
    m.events = map[int]int{eventID: 0}

    m.bindImports([]string{"DOSCALLS.328"})

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.events[eventID] != pairedCPUs ||
        m.Calls != pairedCPUs ||
        m.ParallelStats().Committed != pairedCPUs {
        t.Fatalf("posts %d, calls %d, counters %+v", m.events[eventID], m.Calls, m.ParallelStats())
    }
}

// TestWorkerMemoryFault returns an unrecognized mapping to the original CPU,
// which must report the guest fault and leave all private writes unpublished.
func TestWorkerMemoryFault(t *testing.T) {
    //read a dword beyond the virtual address space
    body := []byte{0xa1, 0, 0, 0, 0, nearReturn}

    le.PutUint32(body[1:], virtualAddressLimit)

    m := workerPair(t, body)

    err := m.Run()

    if err == nil || !strings.Contains(err.Error(), "CPU stopped") ||
        m.ParallelStats().Replayed != pairedCPUs {
        t.Fatal(err, m.ParallelStats())
    }
}

// TestWorkerInstructionBudget checks that serial probes, parallel work and
// fallback share a single allowance. The infinite loop must hit that bound.
func TestWorkerInstructionBudget(t *testing.T) {
    const (
        limit    = probeInstructions * 2 // One probe, a second turn and the reserved instruction.
        deadline = 5 * time.Second       // Long enough to distinguish a count stop from a timeout.
    )

    m := workerPair(t, []byte{0xeb, 0xfe}) // JMP to itself.

    err := m.run(runLimits{action: deadline}, pairedCPUs, limit)

    if err == nil || !strings.Contains(err.Error(), "instruction budget") ||
        m.ParallelStats().Committed != pairedCPUs || m.budget != 0 {
        t.Fatal(err, m.ParallelStats(), m.budget)
    }
}

// TestWorkerCriticalSection verifies that a lock acquired after the probes
// prevents speculative execution until its final matching exit.
func TestWorkerCriticalSection(t *testing.T) {
    m := workerPair(t, []byte{nearReturn})
    m.instructions = interactiveInstructions

    for range pairedCPUs {
        m.runWorker()
    }

    m.dosEnterCritSec(params{})
    m.dosEnterCritSec(params{})
    m.dosExitCritSec(params{})

    if m.parallel.pool.advance(m) {
        t.Fatal("ran a group inside a critical section")
    }

    m.dosExitCritSec(params{})

    if !m.parallel.pool.advance(m) {
        t.Fatal("eligible workers remained blocked")
    }
}

// TestProcessorConfiguration verifies the default and invalid counts. The
// number visible to DOSCALLS must stay fixed once execution has begun.
func TestProcessorConfiguration(t *testing.T) {
    const (
        invalidCount = 0 // Explicit zero is invalid, even though the option is optional.
        reported     = rasterPage + page - dwordBytes
    )

    m := newCallbackMachine(t, []byte{nearReturn})

    if m.Processors() != SingleProcessor {
        t.Fatal("unexpected default processor count")
    }

    if err := m.SetProcessors(pairedCPUs); err != nil {
        t.Fatal(err)
    }

    for _, count := range []int{invalidCount, MaxProcessors + 1} {
        if err := m.SetProcessors(count); err == nil || m.Processors() != pairedCPUs {
            t.Fatalf("invalid processor count %d changed the machine", count)
        }
    }

    query := params{qsvNumProcessors, qsvNumProcessors, reported, dwordBytes}

    if rc := m.dosQuerySysInfo(query); rc != rcOK || m.word(reported) != pairedCPUs {
        t.Fatal(rc, m.word(reported))
    }

    m.process.mainSuspended = true

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.SetProcessors(SingleProcessor); err == nil {
        t.Fatal("processor count changed while the process was running")
    }
}

// TestProcessorCounters verifies two distinct packed CPUUTIL records and
// makes sure the write does not extend past the requested processor array.
func TestProcessorCounters(t *testing.T) {
    const (
        noInterrupts = 0    // Virtual CPUUTIL reports no physical interrupt handling.
        readCPU      = 0x63 // DosPerfSysCall reads CPU utilization.
        buffer       = rasterPage
        record       = 32     // OS/2 CPUUTIL contains four 64-bit fields, in microseconds.
        sentinel     = 0xa55a // Immediately beyond the caller's output buffer.
        elapsed      = time.Second
        busy         = elapsed / 4 // Give only the second CPU a completed compute interval.
    )

    m := newCallbackMachine(t, []byte{nearReturn})

    if err := m.SetProcessors(pairedCPUs); err != nil {
        t.Fatal(err)
    }

    m.usage.origin = time.Now().Add(-elapsed)
    m.parallel.extra[0].active = busy

    m.words(buffer + record * pairedCPUs, sentinel)

    if rc := m.cpuCounters(params{readCPU, buffer}); rc != rcOK {
        t.Fatal(rc)
    }

    for index := range pairedCPUs {
        values := m.read(buffer + index * record, record)
        total := le.Uint64(values)
        idle := le.Uint64(values[cpuValueBytes:])
        active := le.Uint64(values[2 * cpuValueBytes:])
        interrupt := le.Uint64(values[3 * cpuValueBytes:])

        if total != idle + active ||
            interrupt != noInterrupts ||
            active != uint64(index) * uint64(busy.Microseconds()) {
            t.Fatalf(
                "CPU %d: total=%d, idle=%d, busy=%d, irq=%d",
                index,
                total,
                idle,
                active,
                interrupt,
            )
        }
    }

    if m.word(buffer + record * pairedCPUs) != sentinel {
        t.Fatal("CPU counters exceeded the processor array")
    }
}

// TestWorkerJoin distinguishes a nonblocking poll from a main-thread wait.
// One wait must run both workers and retain the primary thread's registers.
func TestWorkerJoin(t *testing.T) {
    const target = rasterPage + page - dwordBytes // Last TID written by workerPair.

    m := workerPair(t, []byte{nearReturn})
    m.instructions = interactiveInstructions
    initialSP := m.reg(sp)

    if rc := m.waitThread(target, dcwwNoWait); rc != rcThreadNotTerminated || m.threadSlots != 0 {
        t.Fatal("poll dispatched work", rc, m.threadSlots)
    }

    rc := m.waitThread(target, dcwwWait)

    if rc != rcOK || m.reg(sp) != initialSP || len(m.workers) != 0 ||
        m.threadSlots != 0 || m.ParallelStats().Committed != pairedCPUs {
        t.Fatal(rc, m.reg(sp), m.ParallelStats())
    }

    if rc := m.waitThread(target, dcwwNoWait); rc != rcOK {
        t.Fatal("completed worker still pending", rc)
    }
}

// TestWorkerPageCommit reloads FS inside the worker CPU, reads TIB2's TID
// and writes it to a separately committed heap page for each worker.
func TestWorkerPageCommit(t *testing.T) {
    const (
        output = heap + page
        result = rasterPage + page - dwordBytes
    )

    //reload IBM's literal FS selector 150Bh, read FS:[12] and dereference TIB2
    //multiply the thread argument by the page size and store the TID
    body := []byte{
        0x66, 0xb8, 0x0b, 0x15, 0x8e, 0xe0,
        0x64, 0xa1, 0x0c, 0, 0, 0, 0x8b, 0x00,
        0x8b, 0x54, 0x24, 0x04, 0xc1, 0xe2, 0x0c,
        0x89, 0x82, 0, 0, 0, 0, nearReturn,
    }

    le.PutUint32(body[23:], heap)

    m := workerPair(t, body)

    if rc := m.allocatePages(result, page, false); rc != rcOK || m.word(result) != output {
        t.Fatal(rc, m.word(result))
    }

    for index := range pairedCPUs {
        address := heap + index * page

        if rc := m.dosSetMem(params{address, page, pagDecommit}); rc != rcOK {
            t.Fatal(rc)
        }

        if rc := m.setMemory(params{address, page, pagCommit}); rc != rcOK {
            t.Fatal(rc)
        }
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.ParallelStats().Committed != pairedCPUs {
        t.Fatal("could not resume both worker segments", m.ParallelStats())
    }

    for index := range pairedCPUs {
        if id := m.word(heap + index * page); id != pmThreadID + index + 1 {
            t.Fatalf("worker %d got TID %d", index, id)
        }
    }
}

// TestWorkerRetry discards an increment before an unsupported memory read.
// The parked CPU can read the global information segment and must execute
// exactly one increment per worker when replaying the original registers.
func TestWorkerRetry(t *testing.T) {
    //inc dword ptr [heap], mov eax, [gis], ret
    body := []byte{0xff, 0x05, 0, 0, 0, 0, 0xa1, 0, 0, 0, 0, nearReturn}

    le.PutUint32(body[2:], heap)
    le.PutUint32(body[7:], gis)

    m := workerPair(t, body)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    stats := m.ParallelStats()

    if stats.Committed != 0 || stats.Replayed != pairedCPUs || m.word(heap) != pairedCPUs {
        t.Fatal("partial writes escaped a retry", m.word(heap), stats)
    }
}

// TestWorkerProtectedPages checks that a heap reservation alone cannot give
// a worker read, write or execute permission. Changes apply per guest page.
func TestWorkerProtectedPages(t *testing.T) {
    m := workerPair(t, []byte{nearReturn})
    lane := workerCPU{
        machine: m,
        thread:  &m.workers[0],
    }

    for _, flags := range []int{
        dataPermissions,
        dataPermissions | pagCommit | pagShared,
        dataPermissions | pagCommit | pagGuard,
        executeAccess | pagCommit,
    } {
        m.recordAllocation(heap, flags)

        if access := lane.pageAccess(heap); access != noPageAccess {
            t.Fatalf("heap flags %#x granted access %#x", flags, access)
        }
    }

    m.recordAllocation(heap, readAccess | pagCommit)

    if access := lane.pageAccess(heap); access != readAccess {
        t.Fatalf("read-only heap access %#x", access)
    }
}

// TestWorkerLongQueue ensures that oversubscribed CPU-bound workers rotate
// before a long loop exhausts its original instruction allowance.
func TestWorkerLongQueue(t *testing.T) {
    const (
        result      = rasterPage + page - dwordBytes
        extraWorker = 1 // The ready queue contains more threads than available CPUs.
    )

    m := workerPair(t, []byte{0xeb, 0xfe}) // A bounded turn in a JMP loop.
    m.instructions = interactiveInstructions

    request := params{result, rasterPage, nullPointer, createStackCommitted, minWorkerStack}

    if rc := m.enqueueWorker(request); rc != rcOK {
        t.Fatal(rc)
    }

    lastID := m.word(result)

    for range pairedCPUs + extraWorker {
        m.runWorker()
    }

    m.runWorker()

    if m.ParallelStats().Committed != pairedCPUs || m.workers[0].id != lastID {
        t.Fatal("a later worker could not run", m.ParallelStats(), m.workers[0].id)
    }
}

// TestProcessorDevices lets two workers compute beside attached devices
// and tools. Only the process CPU may consume the pending DSP byte.
func TestProcessorDevices(t *testing.T) {
    const (
        pendingByte = 1           // Exactly one reply can be consumed.
        portByte    = 1           // Byte-wide x86 IN operation.
        dspRead     = sbBase + 10 // DSP data port.
        answer      = 0xaa        // A single pending DSP reset response.
        empty       = 0xff        // An empty DSP returns the open bus.
    )

    //mov edx,dspRead / in al,dx / mov [esp+4],al / ret
    read := []byte{0xba, 0, 0, 0, 0, 0xec, 0x88, 0x44, 0x24, 0x04, nearReturn}

    le.PutUint32(read[1:], dspRead)

    for _, access := range []bool{false, true} {
        code := []byte{nearReturn}

        if access {
            code = read
        }

        m := workerPair(t, code)
        m.Drive = NewDrive()
        m.Profile = BenchmarkProfile()
        m.Tools = map[string][]byte{"tool": nil}
        m.releasePorts = attachPorts(m.handle, &m.sound)
        m.sound.reply[0] = answer
        m.sound.pending = pendingByte

        if err := m.SetProcessors(pairedCPUs); err != nil {
            t.Fatal(err)
        }

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        stats := m.ParallelStats()
        value := m.sound.input(dspRead, portByte)

        if access {
            if stats.Replayed != pairedCPUs || stats.Committed != 0 || value != empty {
                t.Fatalf("port access: stats %+v, remaining value %#x", stats, value)
            }
        } else if stats.Committed != pairedCPUs || stats.Replayed != 0 || value != answer {
            t.Fatalf("pure compute: stats %+v, remaining value %#x", stats, value)
        }
    }
}

// TestDefaultProcessors respects both the host scheduler and the bounded
// guest stack arena. An explicit serial launch remains available.
func TestDefaultProcessors(t *testing.T) {
    want := min(runtime.GOMAXPROCS(querySchedulerLimit), runtime.NumCPU(), MaxProcessors)

    if count := DefaultProcessors(); count != want {
        t.Fatalf("selected %d CPUs, want %d", count, want)
    }

    m := workerPair(t, []byte{nearReturn})

    if err := m.SetProcessors(SingleProcessor); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Processors() != SingleProcessor || m.ParallelStats() != (ParallelStats{}) {
        t.Fatal("serial override ignored")
    }
}
