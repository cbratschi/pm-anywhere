package pm

import (
    "time"

    "pmanywhere/internal/hostfile"
)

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

// prelinkedSlot reserves the first process slot for the single explicit
// child. Tool PIDs start immediately after the virtual root process.
const (
    prelinkedSlot = 0
    firstChildPID = pmProcessID + 1
)

// execGuest starts an explicitly supplied LX tool and returns an OS/2 status.
// EXEC_SYNC waits for this child and writes its result before returning.
// EXEC_ASYNCRESULT leaves the result for DosWaitChild. Ordinary tools receive
// the OS/2 environment and only their explicitly authorized DLLs and helpers.
// A prelinked tool runs until exit or a blocked pipe transfer that needs
// its parent's CPU.
// Only the explicitly supplied child can request one-time host preparation.
// If setup fails, DosExecPgm reports an error and the caller can try again.
func (m *Machine) execGuest(p params) int {
    const (
        execSync        = 0
        execAsyncResult = 2
    )

    tool := m.Child
    synchronous := tool == nil && p[2] == execSync
    present := synchronous && m.command != nil && m.command.hosted && m.atMainRoot()

    if present && m.command.foreground != nil {
        return m.collectForeground(p[5])
    }

    name := m.text(p[6])
    requested := m.Drive.resolve(name)

    if synchronous && m.command != nil {
        tool = m.relatedProgram(name)

        if tool != nil {
            //the session resolver already checked the resulting path against the grant
            requested = tool.Name
        }
    }

    if tool == nil && len(m.Tools) > 0 {
        path := requested

        if data := m.Tools[path]; path != "" && data != nil {
            tool = &ChildProgram{
                Name:      path,
                Image:     data,
                Libraries: m.ToolLibraries,
            }
        }
    }

    if tool == nil ||
        (!synchronous && p[2] != execAsyncResult) ||
        p[5] == 0 ||
        m.childPending || m.Child != nil && m.toolsRunning[prelinkedSlot] != nil ||
        requested != m.Drive.resolve(tool.Name) {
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

    child, rc := m.newTool(tool, args, p[4], present)

    if rc != rcOK {
        return rc
    }

    if present {
        return m.waitForeground(child)
    }

    if m.Child == nil {
        rc := m.queueTool(child, p[5])

        if rc != rcOK || !synchronous {
            return rc
        }

        //collect only this process, keeping any asynchronous results available
        return m.waitTool(params{dcwaProcess, dcwwWait, p[5], nullPointer, m.word(p[5])})
    }

    child.words(pib, terminalPID, pmProcessID)
    child.refreshLocalInfo()

    m.toolsRunning[prelinkedSlot] = child

    if m.runPipeChild() != rcOK {
        return rcInterrupt
    }

    m.childPending = true

    m.words(p[5], terminalPID, rcOK)

    return rcOK
}

// newTool gives an approved LX program its own CPU and handles. DosExecPgm
// and related DosStartSession children share the same virtual files, guest
// environment and restrictions on launching additional helpers. Only a
// synchronous prompt with a window host can request a PM presentation.
func (m *Machine) newTool(tool *ChildProgram, args string, environment int, present bool) (*Machine, int) {
    var child *Machine
    var err error

    if boot := m.process.boot; boot != nil && m.command != nil {
        child, err = m.Drive.startInstalled(tool.Name, args, *boot, m.librarySearch())
    } else {
        image := tool.Image

        if image == nil && m.command != nil && m.Drive.large[tool.Name] != nil {
            var views hostfile.Scope

            defer views.Close()

            image, err = m.Drive.fileView(tool.Name, &views)

            if err != nil {
                return nil, rcReadFault
            }
        }

        child, err = NewWithLibraries(tool.Name, image, args, tool.Libraries)
    }

    if err != nil {
        return nil, rcBadEXEFormat
    }

    if present && child.Image.kind != windowAPI {
        //the caller's explicit environment must be installed after VIO setup
        if err := child.EnableWindowedTerminal(); err != nil {
            child.Close()

            return nil, rcBadEXEFormat
        }
    }

    if m.Child == nil {
        if rc := m.copyToolEnvironment(child, environment); rc != rcOK {
            child.Close()

            return nil, rc
        }

        //an interpreter launches a root with its own explicit helper set
        if m.command != nil {
            if child.Image.kind == windowAPI && !present {
                child.Close()

                return nil, rcBadEXEFormat
            }

            m.grantSessionTools(child, tool.Name)
        } else {
            child.Tools = m.ToolChildren[tool.Name]
        }

        if len(child.Tools) != 0 {
            child.ToolLibraries = m.ToolLibraries
        }
    }

    if child.process.boot == nil {
        child.Drive.Close()

        child.Drive = m.Drive.processDrive()
    }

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

    for fd := range firstFileHandle {
        if f := m.Drive.handles[fd]; f != nil {
            m.inheritFile(child, fd, f)

            continue
        }

        if stream := m.pipes[fd]; stream != nil {
            state, _ := m.fileState(fd)

            if m.handleMode(fd, state) & pipeNoInherit != 0 {
                continue
            }

            if stream.named != nil {
                stream.named.refs++
            }

            if child.pipes == nil {
                child.pipes = map[int]*pipe{}
            }

            child.pipes[fd] = stream
        }
    }

    return child, rcOK
}

// runPipeChild runs a prelinked child until exit or a blocked pipe call.
// Retain its CPU and original limits while its output queue is full.
// Failed launches and failed continuations report ERROR_INTERRUPT.
func (m *Machine) runPipeChild() int {
    child := m.toolsRunning[prelinkedSlot]
    err := child.RunBatchWithEvents(m.Child.Poll)

    if m.stopped {
        panic(exited{})
    }

    if err == nil && !child.stopped && child.mainPipe != nil {
        return rcOK
    }

    m.toolsRunning[prelinkedSlot] = nil
    m.childCode, m.childReason = child.ExitCode, child.process.exitReason

    child.Close()

    if err != nil || m.childCode < 0 {
        m.childCode = exitPending

        return rcInterrupt
    }

    return rcOK
}

// resumePipeChild lets a prelinked asynchronous process continue after
// its parent has made space, supplied data or closed the other endpoint.
func (m *Machine) resumePipeChild() {
    child := m.toolsRunning[prelinkedSlot]

    if m.stopped || m.Child == nil || child == nil || child.mainPipe == nil {
        return
    }

    if child.process.queuedSignals != 0 || child.pipeResult(child.mainPipe, time.Now()) != wait {
        m.runPipeChild()
    }
}

// toolSlotTaken checks the session-wide PID reservation, including the exit
// results retained by each parent until DosWaitChild collects them.
func (m *Machine) toolSlotTaken(slot int) bool {
    if m.toolsRunning[slot] != nil ||
        slot == presentationSlot && (m.process.relatedPM != nil || m.command != nil && m.command.foreground != nil) {
        return true
    }

    for _, child := range m.toolsRunning {
        if child != nil && child.toolSlotTaken(slot) {
            return true
        }
    }

    return false
}

// queueTool assigns a process ID and the parent's bounded resource profile.
// A nested helper cannot outlive its caller. Full queues reject the launch
// and release the child's CPU immediately.
func (m *Machine) queueTool(child *Machine, result int) int {
    const (
        timedHelperCalls = 1_200_000 // Dispatch ceiling for a CPU-intensive helper pass.
        pendingResult    = 0         // The asynchronous RESULTCODES block carries only the PID.
    )

    root := m

    for root.parent != nil {
        root = root.parent
    }

    for i := range m.toolsRunning {
        if root.toolSlotTaken(i) {
            continue
        }

        pid := firstChildPID + i
        m.toolsRunning[i] = child
        child.Profile = m.Profile

        _, limit := m.Profile.jobLimits()
        child.budget = timedHelperCalls
        child.instructions = batchInstructions
        child.deadline = time.Now().Add(limit)

        if !m.Profile.TimedJobs {
            //an ordinary helper cannot outlive or gain more work than its launching action
            child.budget = min(m.budget, batchCallLimit)
            child.instructions = min(m.instructions, batchInstructions)

            if child.deadline.After(m.deadline) {
                child.deadline = m.deadline
            }
        }

        if child.deadline.After(m.jobEnd) {
            child.deadline = m.jobEnd
        }

        //a tool may itself be the authorized parent of a bounded helper
        child.jobEnd = child.deadline

        child.words(pib, pid, m.word(pib))
        child.refreshLocalInfo()

        if result != nullPointer {
            m.words(result, pid, pendingResult)
        }

        return rcOK
    }

    child.Close()

    return rcNotEnoughMemory
}

// waitChild collects a specific child or the first available exit status.
// A polling wait advances each runnable tool once without waiting for I/O.
func (m *Machine) waitChild(p params) int {
    if m.Child == nil && m.toolsRunning != [maxChildProcesses]*Machine{} {
        return m.waitTool(p)
    }

    if !m.childPending || (p[4] != nullHandle && p[4] != terminalPID) {
        return rcNoChildren
    }

    m.resumePipeChild()

    if m.toolsRunning[prelinkedSlot] != nil {
        return rcChildNotComplete
    }

    m.childPending = false

    if m.childCode == exitPending {
        return rcInterrupt
    }

    m.words(p[2], m.childReason, m.childCode)

    if p[3] != nullPointer {
        m.words(p[3], terminalPID)
    }

    return rcOK
}

// mainReadReady reports when a helper's pending device read completes.
// The zero time means no device is blocking the main thread.
func (m *Machine) mainReadReady() time.Time {
    if m.media == nil {
        return time.Time{}
    }

    return m.media.ready[mainThreadID]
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

    ready := m.mainReadReady()

    if now.Before(ready) && len(m.workers) == 0 {
        return ready
    }

    m.toolUntil = now.Add(10 * time.Millisecond)

    //a queued tool has no keyboard event source for a blocking read
    if err := m.runSlice(); err != nil || m.ConsoleWaiting() {
        m.stopped = true
    }

    if m.parent.stopped {
        panic(exited{})
    }

    if len(m.workers) > 0 {
        return time.Time{}
    }

    return m.mainReadReady()
}

// waitTool interleaves the queued CPUs until the requested child exits.
// Siblings keep their status and process ID until a separate wait collects it.
func (m *Machine) waitTool(p params) int {
    if p[1] != dcwwWait && p[1] != dcwwNoWait || p[2] == nullPointer {
        return rcInvalidParameter
    }

    target := p[4]

    if target != 0 &&
        (target < firstChildPID || target >= firstChildPID + len(m.toolsRunning) ||
            m.toolsRunning[target - firstChildPID] == nil) {
        return rcNoChildren
    }

    for {
        var wake time.Time

        runnable := false
        waitingForPipe := false

        for i, child := range m.toolsRunning {
            if child == nil || child.process.termination != nil {
                continue
            }

            //a parent must drain an inherited pipe before its child can
            //continue. Retrying the same pending trap here would spin
            if !child.stopped && child.process.queuedSignals == 0 && child.mainPipe != nil &&
                len(child.workers) == 0 &&
                child.pipeResult(child.mainPipe, time.Now()) == wait {
                waitingForPipe = true

                continue
            }

            pid := firstChildPID + i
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

            m.words(p[2], child.process.exitReason, child.ExitCode)

            if p[3] != 0 {
                m.words(p[3], pid)
            }

            return 0
        }

        if !runnable && wake.IsZero() {
            if waitingForPipe {
                return rcChildNotComplete
            }

            return rcNoChildren
        }

        if p[1] == dcwwNoWait {
            return rcChildNotComplete
        }

        if !runnable {
            m.waitUntilReady(wake)
        }
    }
}

// giveShared copies the completed child's OBJ_GIVEABLE segment at its
// original address. Only the suspended parent can receive this mapping.
func (m *Machine) giveShared(p params) int {
    if m.parent == nil || p[1] != pmProcessID || p[2] &^ dataPermissions != 0 || p[2] == 0 {
        return rcInvalidParameter
    }

    if !m.giveable[p[0]] {
        return rcInvalidAddress
    }

    return m.parent.attachShared(m, p[0], p[2])
}
