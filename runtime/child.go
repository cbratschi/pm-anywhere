package pm

import (
    "runtime"
    "time"
)

// benchmarkLimits returns wall-clock limits for a complete job and each
// helper. Only WebAssembly sessions with explicitly supplied benchmark
// tools get extra time for translated CPU loops. Guest timers are unchanged.
func (m *Machine) benchmarkLimits() (time.Duration, time.Duration) {
    if runtime.GOOS == "js" && len(m.Tools) > 0 {
        return 2 * time.Hour, 10 * time.Minute
    }

    return 45 * time.Minute, 5 * time.Minute
}

// ChildProgram describes a guest tool explicitly made available to a parent.
// A child runs in its own CPU, with no host pathname or process access.
type ChildProgram struct {
    Name      string
    Image     []byte
    Libraries map[string][]byte
    Prepare   func(*Drive) error // Optional host setup before the first authorized child launch.
    Poll      func()             // Optional host event pump while the parent waits. Must not reenter the guest.
}

// prepareChild suspends the caller's action timer for the authorized
// setup work. Its separate execution budget cannot extend the job limit.
func (m *Machine) prepareChild(tool *ChildProgram) error {
    started := time.Now()

    defer func() {
        m.deadline = m.deadline.Add(time.Since(started))

        if m.deadline.After(m.jobEnd) {
            m.deadline = m.jobEnd
        }
    }()

    return tool.Prepare(m.Drive)
}

// execGuest starts an explicitly supplied LX tool and returns an OS/2 status.
// EXEC_SYNC waits for this child and writes its result before returning.
// EXEC_ASYNCRESULT leaves the result for DosWaitChild. The prelinked compiler
// finishes early so the IDE can read its shared output when it resumes.
// Only the explicitly supplied child can request one-time host preparation.
// If setup fails, DosExecPgm reports an error and the caller can try again.
func (m *Machine) execGuest(p params) int {
    const (
        execSync        = 0
        execAsyncResult = 2
    )

    tool := m.Child
    synchronous := tool == nil && p[2] == execSync

    if tool == nil && len(m.Tools) > 0 {
        path := m.Drive.resolve(m.text(p[6]))

        if data := m.Tools[path]; data != nil {
            tool = &ChildProgram{Name: path, Image: data}
        }
    }

    if tool == nil ||
        (!synchronous && p[2] != execAsyncResult) ||
        p[5] == 0 ||
        m.childPending ||
        m.Drive.resolve(m.text(p[6])) != m.Drive.resolve(tool.Name) {
        return rcAccessDenied
    }

    args := ""

    if p[3] != 0 {
        first := m.text(p[3])
        args = m.text(p[3] + len(first) + 1)
    }

    if m.Child != nil {
        if m.TerminalRefresh != nil {
            m.TerminalRefresh()
        }

        if tool.Prepare != nil {
            if err := m.prepareChild(tool); err != nil {
                return rcAccessDenied
            }

            tool.Prepare = nil
        }
    }

    child, err := NewWithLibraries(tool.Name, tool.Image, args, tool.Libraries)

    if err != nil {
        return rcBadEXEFormat
    }

    drive := *m.Drive
    drive.handles = make(map[int]*file)
    child.Drive = &drive

    //child processes share CPU accounting but never guest mappings or engines
    if m.parallel == nil {
        child.parallel = nil
    } else {
        child.parallel = &processorGroup{extra: m.parallel.extra}
    }

    child.parent = m
    child.timerOrigin = m.timerOrigin
    child.process.extPath = m.process.extPath

    child.Trace = m.Trace

    for _, fd := range []int{1, 2} {
        if stream := m.pipes[fd]; stream != nil {
            if child.pipes == nil {
                child.pipes = map[int]*pipe{}
            }

            child.pipes[fd] = stream
        }
    }

    if m.Child == nil {
        rc := m.queueTool(child, p[5])

        if rc != 0 || !synchronous {
            return rc
        }

        //collect only this process, keeping any asynchronous results available
        return m.waitTool(params{0, 0, p[5], 0, m.word(p[5])})
    }

    defer child.Close()

    child.words(pib, 2, 1)

    err = child.RunBatchWithEvents(tool.Poll)

    if m.stopped {
        panic(exited{})
    }

    if err != nil || child.ExitCode < 0 {
        return rcInterrupt
    }

    m.childCode = child.ExitCode
    m.childPending = true

    m.words(p[5], 2, 0)

    return 0
}

// queueTool assigns a process ID and independent device handles to a tool.
// Full queues reject the launch and release the child's CPU immediately.
func (m *Machine) queueTool(child *Machine, result int) int {
    for i, current := range m.toolsRunning {
        if current != nil {
            continue
        }

        pid := i + 2
        m.toolsRunning[i] = child
        child.media = &virtualMedia{}

        //a timed helper can spend minutes in a single CPU-intensive pass
        child.budget = 1200000
        child.instructions = 30000000
        _, limit := m.benchmarkLimits()
        child.deadline = time.Now().Add(limit)

        if child.deadline.After(m.jobEnd) {
            child.deadline = m.jobEnd
        }

        child.words(pib, pid, 1)
        m.words(result, pid, 0)

        return 0
    }

    child.Close()

    return rcNotEnoughMemory
}

// waitChild collects a specific child or the first available exit status.
// A polling wait advances each runnable tool once without waiting for I/O.
func (m *Machine) waitChild(p params) int {
    if m.Child == nil && len(m.Tools) > 0 {
        return m.waitTool(p)
    }

    if !m.childPending || (p[4] != 0 && p[4] != 2) {
        return rcNoChildren
    }

    m.words(p[2], 0, m.childCode)

    if p[3] != 0 {
        m.words(p[3], 2)
    }

    m.childPending = false

    return 0
}

// advanceTool runs one turn unless the main thread is waiting for its
// device. The result is the earliest time the process can run again.
func (m *Machine) advanceTool() time.Time {
    if m.stopped {
        return time.Time{}
    }

    now := time.Now()

    if !now.Before(m.deadline) {
        m.stopped = true

        return time.Time{}
    }

    ready := m.media.ready[0]

    if now.Before(ready) && len(m.workers) == 0 {
        return ready
    }

    m.toolUntil = now.Add(10 * time.Millisecond)

    if err := m.runSlice(); err != nil {
        m.stopped = true
    }

    if m.parent.stopped {
        panic(exited{})
    }

    if len(m.workers) > 0 {
        return time.Time{}
    }

    return m.media.ready[0]
}

// waitTool interleaves the queued CPUs until the requested child exits.
// Siblings keep their status and process ID until a separate wait collects it.
func (m *Machine) waitTool(p params) int {
    if p[1] < 0 || p[1] > 1 || p[2] == 0 {
        return rcInvalidParameter
    }

    target := p[4]

    if target != 0 &&
        (target < 2 || target >= 2 + len(m.toolsRunning) || m.toolsRunning[target - 2] == nil) {
        return rcNoChildren
    }

    for {
        var wake time.Time

        runnable := false

        for i, child := range m.toolsRunning {
            if child == nil {
                continue
            }

            pid := i + 2
            ready := child.advanceTool()

            if !child.stopped {
                if ready.IsZero() {
                    runnable = true
                } else if wake.IsZero() || ready.Before(wake) {
                    wake = ready
                }

                continue
            }

            if target != 0 && target != pid {
                continue
            }

            m.toolsRunning[i] = nil

            child.Close()

            if child.ExitCode < 0 {
                return rcInterrupt
            }

            m.words(p[2], 0, child.ExitCode)

            if p[3] != 0 {
                m.words(p[3], pid)
            }

            return 0
        }

        if !runnable && wake.IsZero() {
            return rcNoChildren
        }

        if p[1] != 0 {
            return rcChildNotComplete
        }

        if !runnable {
            m.waitForMedia(wake)
        }
    }
}

// giveShared copies the completed child's OBJ_GIVEABLE segment at its
// original address. Only the suspended parent can receive this mapping.
func (m *Machine) giveShared(p params) int {
    if m.parent == nil || p[1] != 1 || p[2] &^ 3 != 0 || p[2] == 0 {
        return rcInvalidParameter
    }

    if !m.giveable[p[0]] {
        return rcInvalidAddress
    }

    size := m.alloc[p[0]]
    parent := m.parent

    for addr, n := range parent.alloc {
        if addr < p[0] + size && addr + n > p[0] {
            return rcNotEnoughMemory
        }
    }

    if size == 0 || size > maxFile || len(parent.alloc) >= 1024 {
        return rcNotEnoughMemory
    }

    uc(memMap(parent.handle, uint64(p[0]), uintptr(size), uint32(p[2])))
    parent.write(p[0], m.read(p[0], size))

    parent.alloc[p[0]] = size

    parent.recordAllocation(p[0], p[2] & allocationFlags | pagCommit | pagShared)

    return 0
}
