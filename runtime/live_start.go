package pm

import (
    "slices"
    "strings"
)

// startDesktopSession validates a PM target on the live guest's own system.
// A document, an arbitrary EXE on C: or a host path cannot grant launch
// permission. The child is loaded before returning its PID and is scheduled
// only after the caller returns control to the host.
func (m *Machine) startDesktopSession(p params, name string, input, inherit int) int {
    d := m.desktop.volume

    if len(m.desktop.members) >= MaxSessions {
        return rcAccessDenied
    }

    path, rc := m.applicationPath(name)

    if rc != rcOK {
        return rc
    }

    if !strings.HasPrefix(path, "C:\\") {
        return rcAccessDenied
    }

    programs, err := d.WorkplacePrograms("")

    if err != nil || !slices.ContainsFunc(programs, func(row WorkplaceProgram) bool {
        return !row.Terminal && row.Executable == path
    }) {
        return rcAccessDenied
    }

    request := &SessionStart{ChildProgram: ChildProgram{Name: path}}

    if !m.sessionInput(request, input, true) {
        return rcInvalidParameter
    }

    child, rc := m.prepareDesktopChild(path, request.Arguments(), inherit)

    if rc != rcOK {
        return rc
    }

    if err := d.joinDesktop(child, m.desktopPID); err != nil {
        child.Close()

        return rcAccessDenied
    }

    request.prepared = child

    m.words(p[1], child.desktopPID)
    m.words(p[2], child.desktopPID)
    m.reserveSession(request)

    return rcOK
}

// prepareDesktopChild applies the requested OS/2 inheritance policy to the
// new address space. Only explicitly inheritable virtual files share their
// positions. The host's file descriptors and environment stay outside it.
func (m *Machine) prepareDesktopChild(path, args string, inherit int) (*Machine, int) {
    var child *Machine
    var err error

    if inherit == ssfInheritParent {
        child, err = m.Drive.startInstalled(path, args, *m.process.boot, m.librarySearch())
    } else {
        child, err = m.desktop.volume.StartProgram(path, args)
    }

    if err != nil {
        return nil, rcBadEXEFormat
    }

    if child.Image.kind != windowAPI {
        child.Close()

        return nil, rcBadEXEFormat
    }

    if inherit == ssfInheritParent {
        if rc := m.copyToolEnvironment(child, nullPointer); rc != rcOK {
            child.Close()

            return nil, rc
        }

        child.process.extPath = m.process.extPath

        child.fileLimit = m.fileLimit

        for fd, f := range m.Drive.handles {
            m.inheritFile(child, fd, f)
        }
    }

    if err := child.SetProcessors(m.Processors()); err != nil {
        child.Close()

        return nil, rcInvalidParameter
    }

    return child, rcOK
}
