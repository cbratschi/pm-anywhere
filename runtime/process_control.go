package pm

// mustComplete tracks nested critical work per guest thread. The virtual
// scheduler delivers no asynchronous host signals while a thread executes.
func (m *Machine) mustComplete(api string, out int) int {
    if out == 0 {
        return rcInvalidParameter
    }

    if m.process.mustComplete == nil {
        m.process.mustComplete = make(map[int]int)
    }

    levels := m.process.mustComplete
    n := levels[m.workerID]

    if api == "DosEnterMustComplete" {
        if n == 0xffffffff {
            return rcNestingTooDeep
        }

        n++
    } else {
        if n == 0 {
            return rcInvalidParameter
        }

        n--
    }

    if n == 0 {
        delete(levels, m.workerID)
    } else {
        levels[m.workerID] = n
    }

    m.words(out, n)

    return 0
}

// killProcess restricts termination to the caller and its virtual children.
// Preserve a stopped child's result until its parent collects DosWaitChild.
func (m *Machine) killProcess(scope, pid int) int {
    if scope > 1 || pid == 0 {
        return rcInvalidParameter
    }

    if pid == m.word(pib) {
        m.ExitCode = 1

        panic(exited{})
    }

    if pid == terminalPID && m.term != nil && m.term.debugSession {
        m.term.launch = nil
        m.term.debugSession = false
        m.term.debugLoad = false

        return 0
    }

    if pid < 2 || pid >= 2 + len(m.toolsRunning) {
        return rcInvalidPID
    }

    child := m.toolsRunning[pid - 2]

    if child == nil || child.stopped {
        return rcInvalidPID
    }

    child.ExitCode = 1
    child.stopped = true

    return 0
}

// getShared grants access only to an existing guest shared allocation.
// A child can attach a gettable parent block as a private copy. This mirrors
// the bounded transfer in DosGiveSharedMem without exposing host memory.
func (m *Machine) getShared(base, flags int) int {
    if base == 0 || flags == 0 || flags &^ 3 != 0 {
        return rcInvalidParameter
    }

    if size := m.alloc[base]; size != 0 {
        pages := m.allocationPages(base)

        if pages.initial & pagShared == 0 {
            return rcInvalidAddress
        }

        if flags &^ pages.initial != 0 {
            return rcAccessDenied
        }

        return 0
    }

    parent := m.parent

    if parent == nil || !parent.process.gettable[base] {
        return rcInvalidAddress
    }

    size := parent.alloc[base]

    if size == 0 || size > maxFile || len(m.alloc) >= 1024 {
        return rcNotEnoughMemory
    }

    if flags &^ parent.allocationPages(base).initial != 0 {
        return rcAccessDenied
    }

    for addr, length := range m.alloc {
        if addr < base + size && addr + length > base {
            return rcNotEnoughMemory
        }
    }

    uc(memMap(m.handle, uint64(base), uintptr(size), uint32(flags)))
    m.write(base, parent.read(base, size))

    m.alloc[base] = size

    m.recordAllocation(base, "DosAllocSharedMem", params{0, 0, size, flags | pagCommit})

    return 0
}
