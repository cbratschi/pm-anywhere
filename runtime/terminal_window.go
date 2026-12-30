package pm

import "strings"

// sessionTypeOffset locates the process type in the PIB. Windowed VIO
// sessions report the same category in the switch list.
const (
    sessionTypeOffset = 6 * dwordBytes // PIB.pib_ultype follows process status.
    windowedType      = 2              // PT_WINDOWABLEVIO and PROG_WINDOWABLEVIO.
)

// EnableWindowedTerminal starts a windowable VIO session. The OS/2 shell
// owns the PM frame and its switch entry before the guest's first call.
// An already running or configured terminal returns an error.
func (m *Machine) EnableWindowedTerminal() error {
    const (
        sessionID     = 1    // Private foreground session reported by DosGetInfoSeg.
        visible       = 0x04 // SWL_VISIBLE
        jumpable      = 0x02 // SWL_JUMPABLE
        switchSession = switchPID + dwordBytes
        visibilityAt  = switchSession + dwordBytes
        jumpAt        = visibilityAt + dwordBytes
        titleAt       = jumpAt + dwordBytes
        typeAt        = switchControlSize - dwordBytes // SWCNTRL.bProgType
    )

    if err := m.enableTerminal(windowedType); err != nil {
        return err
    }

    m.term.viewerStatus = newFileMetadata(fileReadOnly | fileSystem)

    //the windowed session already has the PM control library loaded
    if m.process.loadedModules == nil {
        m.process.loadedModules = make(map[int]bool)
    }

    m.process.loadedModules[pmctlsModule] = true

    title := m.Name[strings.LastIndexByte(m.Name, '\\') + 1:]
    data := make([]byte, switchControlSize)
    encoded, _ := m.fileEncoding().encode(title)

    le.PutUint32(data, uint32(m.frameHWND))
    le.PutUint32(data[switchPID:], uint32(m.word(pib)))
    le.PutUint32(data[switchSession:], sessionID)
    le.PutUint32(data[visibilityAt:], visible)
    le.PutUint32(data[jumpAt:], jumpable)
    copy(data[titleAt:typeAt - 1], encoded)
    le.PutUint32(data[typeAt:], windowedType)

    if m.services.switches == nil {
        m.services.switches = make(map[int][]byte)
    }

    m.services.switches[m.next()] = data
    m.titles[m.frameHWND] = title

    return nil
}

// WindowedTerminal reports whether the host owns a VIO frame and history.
func (m *Machine) WindowedTerminal() bool {
    return m.term != nil && m.term.windowed
}

// winSetTitle updates the windowed VIO caption from a far OS/2 string.
func (m *Machine) winSetTitle(a farArgs) int {
    address := m.popPointer(&a)

    if !m.WindowedTerminal() || address == nullPointer {
        return rcInvalidParameter
    }

    m.titles[m.frameHWND] = m.queueText(address)

    return rcOK
}

// winSetTitleAndIcon decodes the icon path before the title in Pascal
// stack order. VIO hosts currently display only the caption.
func (m *Machine) winSetTitleAndIcon(a farArgs) int {
    m.popPointer(&a)

    return m.winSetTitle(a)
}
