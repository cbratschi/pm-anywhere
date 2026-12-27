package pm

import (
    "maps"
    "slices"
)

// switchControlSize includes the 64-byte title and program type fields.
const switchControlSize = 96

// switchAPI implements the application's private PM switch list. Entries
// can activate an existing frame in this guest, including a suspended owner.
func (m *Machine) switchAPI(api string, p params) int {
    entries := m.services.switches
    entry := entries[p[0]]

    switch api {
        case "WinCreateSwitchEntry", "WinChangeSwitchEntry":
            if api == "WinChangeSwitchEntry" && entry == nil {
                return rcInvalidHandle
            }

            if p[1] == 0 || api == "WinCreateSwitchEntry" && len(entries) >= 256 {
                return 0
            }

            data := m.read(p[1], switchControlSize)
            window := int(le.Uint32(data))
            pid := int(le.Uint32(data[12:]))

            if window != 0 && !m.ownsWindow(window) || pid != 0 && pid != m.word(pib) {
                if api == "WinChangeSwitchEntry" {
                    return rcInvalidHandle
                }

                return 0
            }

            le.PutUint32(data[12:], uint32(m.word(pib)))

            if api == "WinChangeSwitchEntry" {
                entries[p[0]] = data

                return 0
            }

            if entries == nil {
                entries = make(map[int][]byte)
                m.services.switches = entries
            }

            h := m.next()
            entries[h] = data

            return h

        case "WinQuerySwitchHandle":
            for _, id := range slices.Sorted(maps.Keys(entries)) {
                data := entries[id]
                hwnd := int(le.Uint32(data))

                if p[0] != 0 && hwnd == p[0] ||
                    p[0] == 0 && p[1] == int(le.Uint32(data[12:])) {
                    return id
                }
            }

            return 0

        case "WinQuerySwitchList":
            if p[1] == 0 || p[2] < 4 {
                return len(entries)
            }

            const entrySize = switchControlSize + 4

            count := min(len(entries), (p[2] - 4) / entrySize)

            m.words(p[1], count)

            for i, h := range slices.Sorted(maps.Keys(entries))[:count] {
                addr := p[1] + 4 + i * entrySize

                m.words(addr, h)
                m.write(addr + 4, entries[h])
            }

            return count
    }

    if entry == nil {
        return rcInvalidHandle
    }

    switch api {
        case "WinQuerySwitchEntry":
            if p[1] == 0 {
                return rcInvalidParameter
            }

            m.write(p[1], entry)

        case "WinRemoveSwitchEntry":
            delete(entries, p[0])

        case "WinSwitchToProgram":
            window := int(le.Uint32(entry))

            if window == 0 || !m.ActivateFrame(window) {
                return rcInvalidHandle
            }

            m.activeWindow = window
            m.focus = m.clientHWND

        default:
            return rcInvalidHandle
    }

    return 0
}

// switchPID is the process field of the packed SWCNTRL structure.
// The list is private to the virtual session and never contains host tasks.
const switchPID = 12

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

// winQuerySwitchHandle resolves a private switch handle by window or process.
func (m *Machine) winQuerySwitchHandle(p params) int {
    entries := m.services.switches

    for _, id := range slices.Sorted(maps.Keys(entries)) {
        data := entries[id]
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
    entries := m.services.switches

    if p[1] == nullPointer || p[2] < dwordBytes {
        return len(entries)
    }

    const entrySize = switchControlSize + dwordBytes

    count := min(len(entries), (p[2] - dwordBytes) / entrySize)

    m.words(p[1], count)

    for i, h := range slices.Sorted(maps.Keys(entries))[:count] {
        addr := p[1] + dwordBytes + i * entrySize

        m.words(addr, h)
        m.write(addr + dwordBytes, entries[h])
    }

    return count
}

// winQuerySwitchEntry copies a packed SWCNTRL for a known task.
func (m *Machine) winQuerySwitchEntry(p params) int {
    entries := m.services.switches

    entry := entries[p[0]]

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

    return rcOK
}

// winSwitchToProgram activates an existing guest frame and its client.
func (m *Machine) winSwitchToProgram(p params) int {
    entries := m.services.switches

    entry := entries[p[0]]

    if entry == nil {
        return rcInvalidHandle
    }

    window := int(le.Uint32(entry))

    if window == nullHandle || !m.ActivateFrame(window) {
        return rcInvalidHandle
    }

    m.activeWindow = window
    m.focus = m.clientHWND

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
