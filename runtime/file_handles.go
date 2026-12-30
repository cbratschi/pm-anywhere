package pm

// availableHandle finds a free HFILE in the common process table. DOS file
// and pipe handles must fit in the array advertised by DosSetRelMaxFH.
func (m *Machine) availableHandle(start int) int {
    limit := m.fileLimit

    if limit == 0 {
        limit = initialFileLimit
    }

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

    if handle >= 0 && handle < firstFileHandle {
        return openAccessReadWrite, true
    }

    if file := m.Drive.handles[handle]; file != nil {
        return file.state | file.mode, true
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
