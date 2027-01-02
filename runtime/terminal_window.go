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
    if err := m.enableTerminal(windowedType); err != nil {
        return err
    }

    //the windowed session already has the PM control library loaded
    if m.process.loadedModules == nil {
        m.process.loadedModules = make(map[int]bool)
    }

    m.process.loadedModules[pmctlsModule] = true

    title := m.Name[strings.LastIndexByte(m.Name, '\\') + 1:]

    m.addFrameSwitch(m.frameHWND, windowedType)

    m.titles[m.frameHWND] = title

    m.observeFrame(m.frameHWND, create)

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
