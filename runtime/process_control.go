package pm

// mustComplete tracks nested critical work per guest thread. The virtual
// scheduler delivers no asynchronous host signals while a thread executes.
func (m *Machine) mustComplete(enter bool, out int) int {
    if out == nullPointer {
        return rcInvalidParameter
    }

    if m.process.mustComplete == nil {
        m.process.mustComplete = make(map[int]int)
    }

    levels := m.process.mustComplete
    n := levels[m.workerID]

    if enter {
        if n == dwordMask {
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
    if base == nullPointer || flags == 0 || flags &^ dataPermissions != 0 {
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

    return m.attachShared(parent, base, flags)
}
