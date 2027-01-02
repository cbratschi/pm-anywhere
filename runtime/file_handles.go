package pm

// handleLimit returns the exclusive upper bound for process HFILE slots.
// DosSetRelMaxFH can resize the initial OS/2 handle table.
func (m *Machine) handleLimit() int {
    if m.fileLimit == 0 {
        return initialFileLimit
    }

    return m.fileLimit
}

// availableHandle finds a free HFILE in the common process table. DOS file
// and pipe handles must fit in the array advertised by DosSetRelMaxFH.
func (m *Machine) availableHandle(start int) int {
    limit := m.handleLimit()

    for id := max(start, firstFileHandle); id < limit; id++ {
        if _, reserved := m.pipes[id]; !reserved && m.Drive.handles[id] == nil {
            return id
        }
    }

    return nullHandle
}

// openLocality combines SEQUENTIAL and RANDOM from BSEDOS.H. DosSetFHState
// accepts only mutable OPEN_FLAGS bits. Access and sharing are fixed at open.
const (
    openLocality  = 0x0300
    openNoCache   = 0x1000
    fileStateMask = pipeNoInherit | openLocality | openNoCache | openFailOnError | pipeThrough
)

// fileState resolves a process HFILE independently of the system handle
// allocator. Redirected streams take precedence over standard handles.
func (m *Machine) fileState(handle int) (int, bool) {
    if device, ok := m.services.configFiles[handle]; ok {
        return device.mode, true
    }

    if stream, exists := m.pipes[handle]; exists {
        if stream == nil {
            return 0, false
        }

        if stream.named != nil {
            return stream.named.access, true
        }

        return openAccessReadWrite, true
    }

    if file := m.Drive.handles[handle]; file != nil {
        return file.state | file.mode, true
    }

    if handle >= 0 && handle < firstFileHandle {
        return openAccessReadWrite, true
    }

    return 0, false
}

// dosSetFHState changes only the mutable flags of a live handle. Keeping
// overrides per descriptor allows duplicates to differ in inheritance.
func (m *Machine) dosSetFHState(p params) int {
    if _, ok := m.fileState(p[0]); !ok {
        return rcInvalidHandle
    }

    if p[1] &^ (fileStateMask | openShareMask | openAccessMask) != 0 {
        return rcInvalidParameter
    }

    if m.process.fileModes == nil {
        m.process.fileModes = make(map[int]int)
    }

    m.process.fileModes[p[0]] = p[1] & fileStateMask

    return rcOK
}

// handleMode combines the original open mode with any per-handle override.
func (m *Machine) handleMode(handle, state int) int {
    if updated, found := m.process.fileModes[handle]; found {
        return state &^ fileStateMask | updated
    }

    return state
}

// inheritFile shares the open file description with a child. Copy the
// descriptor's current flags so subsequent DosSetFHState calls stay local.
func (m *Machine) inheritFile(child *Machine, fd int, f *file) {
    if m.handleMode(fd, f.state) & pipeNoInherit != 0 {
        return
    }

    child.Drive.handles[fd] = f

    if flags, ok := m.process.fileModes[fd]; ok {
        child.dosSetFHState(params{fd, flags})
    }
}

// dosDupHandle aliases an open file or stream in the process handle table.
// An explicit destination replaces that slot only after validation. Aliases
// share the file position and retain independent DosSetFHState overrides.
func (m *Machine) dosDupHandle(p params) int {
    const (
        newHandle   = 0xffffffff // Full HFILE request for a previously unused handle.
        newHandle16 = wordMask   // Zero-extended legacy OS/2 HFILE sentinel.
    )

    source, address := p[0], p[1]
    file := m.Drive.handles[source]
    stream, reserved := m.pipes[source]

    if file == nil && stream == nil {
        if reserved || source != stdoutHandle && source != stderrHandle &&
            (source != stdinHandle || m.term == nil) {
            return rcInvalidHandle
        }

        stream = &pipe{}
    }

    if !m.guestBuffer(address, dwordBytes, dataPermissions) {
        return rcInvalidAddress
    }

    target := m.word(address)

    if target == newHandle || target == newHandle16 {
        target = m.availableHandle(firstFileHandle)

        if target == nullHandle {
            return rcTooManyOpenFiles
        }
    } else if target >= m.handleLimit() {
        return rcInvalidHandle
    } else if target == source {
        return rcOK
    }

    previous, occupied := m.pipes[target]

    if occupied && previous == nil {
        //a disconnected pipe client keeps its slot until DosClose
        return rcInvalidHandle
    }

    savedStream := stream != nil && (stream.name != "" || target >= firstFileHandle)

    if savedStream && !occupied && len(m.pipes) >= maxPipeHandles {
        return rcTooManyOpenFiles
    }

    if occupied || m.Drive.handles[target] != nil {
        if rc := m.dosClose(params{target}); rc != rcOK {
            return rc
        }
    }

    if file != nil {
        m.Drive.handles[target] = file
    } else if savedStream {
        if stream.named != nil {
            stream.named.refs++
        }

        m.pipeTable()[target] = stream
    }

    if mode, set := m.process.fileModes[source]; set {
        m.process.fileModes[target] = mode
    } else {
        delete(m.process.fileModes, target)
    }

    m.words(address, target)

    return rcOK
}
