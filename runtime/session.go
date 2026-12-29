package pm

import (
    "errors"
    "path"
    "slices"
    "strings"
)

// SessionStart carries the original program and a private copy of its data
// files to another PM window. Image and Libraries are read-only. Files contains
// only ordinary documents from C:, never a mounted drive or a host path.
type SessionStart struct {
    ChildProgram
    Files      map[string][]byte
    Status     map[string][]byte // Read-only timestamps, flags and EAs for the copied documents.
    Document   string            // Canonical virtual C: path, or empty for a blank window.
    processors int               // Inherit the launcher's selection across independent windows.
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

// MaxSessions bounds independent desktops because each owns a CPU, guest
// memory and a private virtual drive. The initial program occupies one slot.
const MaxSessions = 8

// firstChildSession is the first reservation above the initial system process.
const (
    firstChildSession = 2
    noSessionID       = 0 // No child identifier is reserved.
    noSessionSlots    = 0 // No remaining launch capacity for this command.
    singleSession     = 1
)

// SessionCommand delivers a user command with one independent launch slot.
// A zero session ID denies a launch. An ordinary command returns nil.
// Guest faults are returned to the caller.
func (m *Machine) SessionCommand(id, sessionID int) (*SessionStart, error) {
    starts, err := m.SessionStarts(id, sessionID, singleSession)

    if err != nil || len(starts) == 0 {
        return nil, err
    }

    return starts[0], nil
}

// SessionStarts delivers a command with consecutive host reservations, one
// per successful DosStartSession. All starts share an immutable snapshot of
// the program and its input files. Open gives each instance a private drive.
// Once the command returns, no later guest event can consume unused slots.
// Guest faults are returned without starting any child sessions.
func (m *Machine) SessionStarts(id, firstID, slots int) ([]*SessionStart, error) {
    return m.startFromControl(m.Command, id, firstID, slots)
}

// ToolbarStarts gives a real toolbar activation the same temporary session
// reservations as a menu. It returns independent starts or the guest error.
func (m *Machine) ToolbarStarts(handle int, pointer bool, firstID, slots int) ([]*SessionStart, error) {
    action := m.ToolbarKey

    if pointer {
        action = m.ToolbarButton
    }

    return m.startFromControl(action, handle, firstID, slots)
}

// ToolbarPointerStarts dispatches a toolbar event with the same session
// reservations as a keyboard action. The point is relative to the button's
// top-left corner in guest pels. Only the guest can request a new process.
func (m *Machine) ToolbarPointerStarts(
    handle int,
    phase string,
    x, y, firstID, slots int,
) ([]*SessionStart, error) {
    dispatch := func(h int) error {
        return m.ToolbarPointer(h, phase, x, y)
    }

    return m.startFromControl(dispatch, handle, firstID, slots)
}

// startFromControl limits session creation to the duration of the original
// PM action. It copies the guest's files only when a session was requested.
func (m *Machine) startFromControl(
    action func(int) error,
    id, firstID, slots int,
) ([]*SessionStart, error) {
    if firstID < firstChildSession || slots <= noSessionSlots || m.process.source == nil ||
        m.parent != nil || m.term != nil || m.Drive.scratch != 0 ||
        m.process.sessionID != noSessionID {
        return nil, action(id)
    }

    m.process.sessionID = firstID
    m.process.sessionSlots = min(slots, MaxSessions - singleSession)

    defer func() {
        m.process.sessionID = noSessionID
        m.process.sessionSlots = noSessionSlots
        m.process.documents = nil
    }()

    if err := action(id); err != nil {
        return nil, err
    }

    if len(m.process.documents) == 0 {
        return nil, nil
    }

    files := make(map[string][]byte)
    status := make(map[string][]byte)

    for name, content := range m.Drive.files {
        if m.sessionFile(name) {
            files[name] = slices.Clone(content)
            status[name] = m.Drive.sessionStatus(name)
        }
    }

    starts := make([]*SessionStart, 0, len(m.process.documents))

    for _, document := range m.process.documents {
        starts = append(starts, &SessionStart{
            ChildProgram: *m.process.source,
            Files:        files,
            Status:       status,
            Document:     document,
            processors:   m.Processors(),
        })
    }

    return starts, nil
}

// sessionFile excludes program images and libraries from copied documents.
// Only the initial host selection can supply loadable modules.
func (m *Machine) sessionFile(name string) bool {
    if !strings.HasPrefix(name, "C:\\") || name == m.Name {
        return false
    }

    switch path.Ext(name) {
        case ".EXE", ".DLL", ".RUN":
            return false
    }

    return true
}

// Arguments returns the single guest filename, quoted if needed. No host
// command line or environment is forwarded to an independent process.
func (s *SessionStart) Arguments() string {
    if strings.Contains(s.Document, " ") {
        return `"` + s.Document + `"`
    }

    return s.Document
}

// Open creates the requested PM process with its selected document, new handles
// and a private drive. It inherits the processor count. The caller owns
// the machine and must close it even if its first Run fails. Loading errors
// leave no live guest.
func (s *SessionStart) Open() (*Machine, error) {
    m, err := NewWithLibraries(s.Name, s.Image, s.Arguments(), s.Libraries)

    if err != nil {
        return nil, err
    }

    if s.processors >= SingleProcessor {
        if err := m.SetProcessors(s.processors); err != nil {
            m.Close()

            return nil, err
        }
    }

    for name, content := range s.Files {
        if err := m.Drive.PutSessionFile(name, content, s.Status[name]); err != nil {
            m.Close()

            return nil, err
        }
    }

    return m, nil
}

// sessionAttributes follows the three FILESTATUS3 timestamps. The session
// transfers no file sizes or offsets into a different guest's memory.
const (
    sessionAttributes = statusWritten + dwordBytes
    sessionEA         = sessionAttributes + dwordBytes // Optional packed FEA2LIST.
)

// sessionStatus snapshots a document's OS/2 state for native and Wasm
// sessions. The parent remains free to change its copy after the command.
func (d *Drive) sessionStatus(key string) []byte {
    entry := d.metadata[key]
    data := make([]byte, sessionEA, sessionEA + len(d.ea[key]))

    le.PutUint32(data[statusCreated:], uint32(entry.created))
    le.PutUint32(data[statusAccessed:], uint32(entry.accessed))
    le.PutUint32(data[statusWritten:], uint32(entry.written))
    le.PutUint32(data[sessionAttributes:], uint32(entry.attributes))

    return append(data, d.ea[key]...)
}

// PutSessionFile installs one copied document on the new virtual drive.
// Validate the transferred metadata before replacing any content. Without
// a status record the file receives normal import times and attributes.
// It reports malformed metadata and any error from writing the document.
func (d *Drive) PutSessionFile(name string, content, status []byte) error {
    if len(status) == 0 {
        _, err := d.Put(name, content)

        return err
    }

    if len(status) < sessionEA || len(status) > sessionEA + eaListLimit {
        return errors.New("invalid session file status length")
    }

    entry := fileMetadata{
        created:    int(le.Uint32(status[statusCreated:])),
        accessed:   int(le.Uint32(status[statusAccessed:])),
        written:    int(le.Uint32(status[statusWritten:])),
        attributes: int(le.Uint32(status[sessionAttributes:])),
    }
    ea := status[sessionEA:]
    _, invalid := unpackAttributes(ea, false)

    if invalid != eaValid || entry.attributes &^ fileMutable != 0 ||
        !validFileStamp(entry.created) || !validFileStamp(entry.accessed) || !validFileStamp(entry.written) {
        return errors.New("invalid session file status")
    }

    key, err := d.Put(name, content)

    if err != nil {
        return err
    }

    d.metadata[key] = entry

    if len(ea) != 0 {
        if d.ea == nil {
            d.ea = make(map[string][]byte)
        }

        d.ea[key] = slices.Clone(ea)
    }

    return nil
}

// startSession handles independent PM launches and the VP debugger's
// preauthorized MAIN.EXE request. A foreground request for the original
// executable may name one existing document on the private drive. Other requests
// return ERROR_ACCESS_DENIED without starting a host process.
func (m *Machine) startSession(p params) int {
    const (
        startSize     = 60 // STARTDATA.Length for the flat OS/2 request.
        programOffset = 12 // PgmName, a flat PSZ.
        inputOffset   = 16 // PgmInputs, an optional flat PSZ.
        typeOffset    = 28 // InheritOpt and SessionType share one ULONG.
        pmType        = 3  // SSF_TYPE_PM in the high word.
    )

    data := p[0]

    if data == nullPointer || p[1] == nullPointer || p[2] == nullPointer ||
        m.word(data) & wordMask < programOffset + dwordBytes {
        return rcAccessDenied
    }

    if m.term == nil && (m.process.sessionID < firstChildSession || m.process.source == nil) {
        return rcAccessDenied
    }

    address := m.word(data + programOffset)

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

    if name != m.process.source.Name || m.word(data) != startSize {
        return rcAccessDenied
    }

    //accept SSF_TYPE_DEFAULT and SSF_TYPE_PM without environment or geometry overrides
    for field := dwordBytes; field < startSize; field += dwordBytes {
        if field == programOffset || field == inputOffset {
            continue
        }

        value := m.word(data + field)

        if field == typeOffset && value == pmType << wordBits {
            continue
        }

        if value != 0 {
            return rcAccessDenied
        }
    }

    var document string

    if input := m.word(data + inputOffset); input != nullPointer {
        //low words are not flat OS/2 pointers
        if input <= wordMask {
            return rcAccessDenied
        }

        argument := m.text(input)

        if len(argument) >= 2 && argument[0] == '"' && argument[len(argument) - 1] == '"' {
            argument = argument[1 : len(argument) - 1]
        }

        document = m.Drive.resolve(argument)
        _, present := m.Drive.files[document]

        if !present || !m.sessionFile(document) || !strings.EqualFold(argument, document) ||
            strings.ContainsAny(argument, "\"\r\n\t") {
            return rcAccessDenied
        }
    }

    m.words(p[1], id)
    m.words(p[2], id)

    m.process.documents = append(m.process.documents, document)

    if m.process.sessionSlots > singleSession {
        m.process.sessionSlots--
        m.process.sessionID++
    } else {
        m.process.sessionSlots = noSessionSlots
        m.process.sessionID = noSessionID
    }

    return rcOK
}
