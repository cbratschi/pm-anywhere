package pm

import (
    "path"
    "slices"
    "strings"
)

// SessionStart carries the original program and a private copy of its data
// files to another PM window. Image and Libraries are read-only. Files contains
// only ordinary documents from C:, never a mounted drive or a host path.
type SessionStart struct {
    ChildProgram
    Files map[string][]byte
}

// sessionSource retains the trusted LX and its explicitly linked DLLs for
// programs that import DosStartSession. Guest writes cannot change this code.
func sessionSource(name string, data []byte, libraries map[string][]byte) *ChildProgram {
    source := &ChildProgram{
        Name:      name,
        Image:     slices.Clone(data),
        Libraries: make(map[string][]byte, len(libraries)),
    }

    for file, image := range libraries {
        source.Libraries[file] = slices.Clone(image)
    }

    return source
}

// SessionCommand delivers a user command and allows one independent copy of
// the same program to start during that command. The host reserves a session
// ID greater than one, or passes zero to deny a launch. The result is nil for
// an ordinary command. Guest faults are returned to the caller.
func (m *Machine) SessionCommand(id, sessionID int) (*SessionStart, error) {
    if sessionID < 2 || m.process.source == nil || m.parent != nil || m.term != nil ||
        m.Drive.scratch != 0 || m.process.sessionID != 0 {
        return nil, m.Command(id)
    }

    m.process.sessionID = sessionID

    defer func() {
        m.process.sessionID = 0
    }()

    if err := m.Command(id); err != nil {
        return nil, err
    }

    if m.process.sessionID != 0 {
        return nil, nil
    }

    start := &SessionStart{
        ChildProgram: *m.process.source,
        Files:        make(map[string][]byte),
    }

    for name, content := range m.Drive.files {
        if !strings.HasPrefix(name, "C:\\") || name == m.Name {
            continue
        }

        //only the initial host selection can supply loadable modules
        switch path.Ext(name) {
            case ".EXE", ".DLL", ".RUN":
                continue
        }

        start.Files[name] = slices.Clone(content)
    }

    return start, nil
}

// Open creates the requested PM process with empty arguments, new handles
// and a private drive. The caller owns the machine and must close it even
// if its first Run fails. Loading errors leave no live guest.
func (s *SessionStart) Open() (*Machine, error) {
    m, err := NewWithLibraries(s.Name, s.Image, "", s.Libraries)
    if err != nil {
        return nil, err
    }

    for name, content := range s.Files {
        if _, err := m.Drive.Put(name, content); err != nil {
            m.Close()

            return nil, err
        }
    }

    return m, nil
}

// startSession handles independent PM launches and the VP debugger's
// preauthorized MAIN.EXE request. Only an empty foreground request for the
// current executable can consume a pending user command. Other requests
// return ERROR_ACCESS_DENIED without starting a host process.
func (m *Machine) startSession(p params) int {
    data := p[0]

    if data == 0 || p[1] == 0 || p[2] == 0 || m.word(data) & 65535 < 16 {
        return rcAccessDenied
    }

    if m.term == nil && (m.process.sessionID < 2 || m.process.source == nil) {
        return rcAccessDenied
    }

    address := m.word(data + 12)

    if address == 0 {
        return rcAccessDenied
    }

    name := m.Drive.resolve(m.text(address))

    if m.term != nil {
        if m.Child == nil || m.term.launch != nil || name != "C:\\MAIN.EXE" {
            return rcAccessDenied
        }

        image, err := m.Drive.CopyFile(name)
        if err != nil {
            return rcFileNotFound
        }

        m.term.launch = image
        m.term.debugSession = true
        m.term.debugLoad = false

        m.words(p[1], terminalPID)
        m.words(p[2], terminalPID)

        return 0
    }

    id := m.process.sessionID

    if name != m.process.source.Name || m.word(data) != 60 ||
        m.word(data + 4) != 0 || m.word(data + 8) != 0 {
        return rcAccessDenied
    }

    //accept SSF_TYPE_DEFAULT and SSF_TYPE_PM with no arguments or overrides
    for field := 16; field < 60; field += 4 {
        value := m.word(data + field)

        if field == 28 && value == 3 << 16 {
            continue
        }

        if value != 0 {
            return rcAccessDenied
        }
    }

    m.words(p[1], id)
    m.words(p[2], id)

    m.process.sessionID = 0

    return 0
}
