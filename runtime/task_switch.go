package pm

// switchControlSize includes the 64-byte title and program type fields.
const switchControlSize = 96

// switchPID is the process field of the packed SWCNTRL structure.
// The list is private to the virtual session and never contains host tasks.
const switchPID = 12

// winAddSwitchEntry registers the caller's SWCNTRL without a HAB argument.
func (m *Machine) winAddSwitchEntry(p params) int {
    return m.updateSwitch(params{nullHandle, p[0]}, false)
}

// winCreateSwitchEntry creates a validated SWCNTRL record for the current process.
func (m *Machine) winCreateSwitchEntry(p params) int {
    return m.updateSwitch(p, false)
}

// winChangeSwitchEntry updates an existing private task record by handle.
func (m *Machine) winChangeSwitchEntry(p params) int {
    return m.updateSwitch(p, true)
}

// updateSwitch checks guest window and process ownership before creating or replacing
// a switch entry.
func (m *Machine) updateSwitch(p params, change bool) int {
    const maxEntries = 256 // Maximum private tasks tracked in the session.

    entries := m.services.switches
    entry := entries[p[0]]

    if change && entry == nil {
        return rcInvalidHandle
    }

    if p[1] == nullPointer || !change && len(entries) >= maxEntries {
        return nullHandle
    }

    data := m.read(p[1], switchControlSize)
    window := int(le.Uint32(data))
    pid := int(le.Uint32(data[switchPID:]))

    if window != nullHandle && !m.ownsWindow(window) || pid != 0 && pid != m.word(pib) {
        if change {
            return rcInvalidHandle
        }

        return nullHandle
    }

    le.PutUint32(data[switchPID:], uint32(m.word(pib)))

    if change {
        delete(m.services.frameSwitches, p[0])

        entries[p[0]] = data

        return rcOK
    }

    if entries == nil {
        entries = make(map[int][]byte)
        m.services.switches = entries
    }

    h := m.next()
    entries[h] = data

    return h
}

// winQuerySwitchHandle resolves a visible task by its window or process ID.
// A queued lifecycle observer sees the association at the time of the send.
func (m *Machine) winQuerySwitchHandle(p params) int {
    if event := m.observer.current; event != nil && p[0] == event.window {
        return event.task
    }

    for _, id := range m.switchHandles() {
        data := m.switchData(id)
        hwnd := int(le.Uint32(data))

        if p[0] != nullHandle && hwnd == p[0] ||
            p[0] == nullHandle && p[1] == int(le.Uint32(data[switchPID:])) {
            return id
        }
    }

    return nullHandle
}

// winQuerySwitchList writes a bounded and consistently ordered SWBLOCK list.
func (m *Machine) winQuerySwitchList(p params) int {
    handles := m.switchHandles()

    if p[1] == nullPointer || p[2] < dwordBytes {
        return len(handles)
    }

    const entrySize = switchControlSize + dwordBytes

    count := min(len(handles), (p[2] - dwordBytes) / entrySize)

    m.words(p[1], count)

    for i, h := range handles[:count] {
        addr := p[1] + dwordBytes + i * entrySize

        m.words(addr, h)
        m.write(addr + dwordBytes, m.switchData(h))
    }

    return count
}

// winQuerySwitchEntry copies a packed SWCNTRL for a known task.
func (m *Machine) winQuerySwitchEntry(p params) int {
    entry := m.switchData(p[0])

    if entry == nil {
        return rcInvalidHandle
    }

    if p[1] == nullPointer {
        return rcInvalidParameter
    }

    m.write(p[1], entry)

    return rcOK
}

// winRemoveSwitchEntry removes a valid private task record.
func (m *Machine) winRemoveSwitchEntry(p params) int {
    entries := m.services.switches

    entry := entries[p[0]]

    if entry == nil {
        return rcInvalidHandle
    }

    delete(entries, p[0])
    delete(m.services.frameSwitches, p[0])

    return rcOK
}

// winSwitchToProgram activates a local frame or queues an activation for
// the host of a different process on the same desktop.
func (m *Machine) winSwitchToProgram(p params) int {
    owner, local := m.handleSource(p[0])

    if owner == nil {
        return rcInvalidHandle
    }

    entry := owner.services.switches[local]

    if entry == nil {
        return rcInvalidHandle
    }

    window := int(le.Uint32(entry))

    if owner != m {
        if !owner.ownsWindow(window) {
            return rcInvalidHandle
        }

        m.desktop.pending = desktopSwitch{target: owner, window: window}

        return rcOK
    }

    if window == nullHandle || !m.ActivateFrame(window) {
        return rcInvalidHandle
    }

    m.activeWindow = window

    m.transferFocus(m.clientHWND, fcDefault)
    m.RaiseOnDesktop()

    return rcOK
}

// ownsWindow accepts only live frame and child handles from this process.
func (m *Machine) ownsWindow(handle int) bool {
    for view := m.Presentation; view != nil; view = view.previous {
        if handle != 0 && !view.destroying[handle] &&
            (handle == view.frameHWND || handle == view.clientHWND || view.parents[handle] != 0) {
            return true
        }
    }

    return false
}
