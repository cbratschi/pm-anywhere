package pm

import (
    "maps"
    "slices"
)

// SWCNTRL uses flat OS/2 DWORD fields followed by a fixed, terminated title
// and the program type. These offsets apply to both PM and windowed VIO.
const (
    switchSession    = switchPID + dwordBytes
    switchVisibility = switchSession + dwordBytes
    switchJump       = switchVisibility + dwordBytes
    switchTitle      = switchJump + dwordBytes
    switchType       = switchControlSize - dwordBytes
    switchVisible    = 0x04   // SWL_VISIBLE
    switchJumpable   = 0x02   // SWL_JUMPABLE
    privateSessionID = 1      // The private foreground session in DosGetInfoSeg.
    fcfTaskList      = 0x0800 // FCF_TASKLIST requests a shell entry for a standard frame.
)

// desktopSwitch is an activation requested from another guest. The host
// processes it between CPU turns so the caller never executes peer code.
type desktopSwitch struct {
    target *Machine
    window int
}

// TakeDesktopSwitch returns the next requested task and its own frame
// handle. Discard requests for destroyed frames or departed processes.
func (d *Drive) TakeDesktopSwitch() (*Machine, int) {
    if d.desktop == nil {
        return nil, nullHandle
    }

    change := d.desktop.pending
    owner := change.target

    if owner != nil && owner.Busy() && !owner.Stopped() {
        return nil, nullHandle
    }

    d.desktop.pending = desktopSwitch{}

    if owner == nil || owner.Stopped() || owner.desktop != d.desktop ||
        !owner.ownsWindow(change.window) {
        return nil, nullHandle
    }

    return owner, change.window
}

// RaiseOnDesktop reports a successful host activation to all observers.
// Reordering a live list does not change an outstanding enumeration.
func (m *Machine) RaiseOnDesktop() {
    if m.desktop == nil {
        return
    }

    members := m.desktop.members
    index := slices.Index(members, m)

    if index >= 0 && index != len(members) - 1 {
        copy(members[index:], members[index + 1:])

        members[len(members) - 1] = m
    }
}

// addFrameSwitch registers a shell-owned frame record. Its title tracks
// the frame until the application replaces or removes this record.
func (m *Machine) addFrameSwitch(hwnd, kind int) {
    if m.services.switches == nil {
        m.services.switches = make(map[int][]byte)
    }

    if m.services.frameSwitches == nil {
        m.services.frameSwitches = make(map[int]bool)
    }

    session := privateSessionID

    if m.desktop != nil {
        session = m.desktopPID
    }

    data := make([]byte, switchControlSize)

    le.PutUint32(data, uint32(hwnd))
    le.PutUint32(data[switchPID:], uint32(m.word(pib)))
    le.PutUint32(data[switchSession:], uint32(session))
    le.PutUint32(data[switchVisibility:], switchVisible)
    le.PutUint32(data[switchJump:], switchJumpable)
    le.PutUint32(data[switchType:], uint32(kind))

    h := m.next()
    m.services.switches[h] = data
    m.services.frameSwitches[h] = true
}

// switchData translates a shell entry for its querying process. Foreign
// window, icon and program handles must never alias local handles.
func (m *Machine) switchData(h int) []byte {
    owner, local := m.handleSource(h)

    if owner == nil {
        return nil
    }

    data := owner.services.switches[local]

    if data == nil {
        return nil
    }

    if owner.services.frameSwitches[local] {
        hwnd := int(le.Uint32(data))
        caption := owner.messageFrame(hwnd).titles[hwnd]
        encoded, _ := m.fileEncoding().encode(caption)

        data = slices.Clone(data)

        clear(data[switchTitle:switchType])
        copy(data[switchTitle:switchType - 1], encoded)
    } else if owner != m {
        data = slices.Clone(data)
    }

    if owner != m {
        //the three handle fields precede the PID in SWCNTRL
        for pos := 0; pos < switchPID; pos += dwordBytes {
            field := int(le.Uint32(data[pos:]))

            le.PutUint32(data[pos:], uint32(m.desktopHandle(owner, field)))
        }
    }

    return data
}

// switchHandles returns a reproducible, private or desktop-wide task list.
// No data is copied out of a process that has already stopped.
func (m *Machine) switchHandles() []int {
    if m.desktop == nil {
        return slices.Sorted(maps.Keys(m.services.switches))
    }

    var handles []int

    for _, owner := range m.desktop.members {
        if !owner.Stopped() {
            for local := range owner.services.switches {
                handles = append(handles, m.desktopHandle(owner, local))
            }
        }
    }

    slices.Sort(handles)

    return handles
}
