package pm

import (
    "errors"
    "path"
    "slices"
    "strings"
)

// SessionStart carries an independent program, a prepared process on a live
// desktop or a Workplace Shell request.
// Image and Libraries are read-only. Files contains only ordinary documents
// from C:. A Find request carries virtual names alone, without file contents.
// Call Close when the request has been opened or discarded.
type SessionStart struct {
    ChildProgram
    Find          *ObjectSearch // Non-nil only for a shell Find Objects window.
    Files         map[string][]byte
    Status        map[string][]byte // Read-only timestamps, flags and EAs for the copied documents.
    Document      string            // Canonical virtual C: path, or empty for a blank window.
    arguments     string            // Verbatim guest arguments for a sibling executable only.
    prepared      *Machine          // An installed program awaiting its first host turn.
    sourceStorage *sessionStorage   // Original code shared with the parent.
    documents     *sessionStorage   // Frozen files shared by launches from one action.
    filesystem    string            // Inherited attachment type and allocation geometry.
    diskLimit     int               // Inherited optional writable-volume budget in bytes.
    processors    int               // Inherit the launcher's selection across independent windows.
}

// MaxSessions bounds independent desktop sessions, including CPU-free
// system windows. The initial program occupies one slot.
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
// Guest faults are returned to the caller. Close a non-nil request after use.
func (m *Machine) SessionCommand(id, sessionID int) (*SessionStart, error) {
    starts, err := m.SessionStarts(id, sessionID, singleSession)

    if err != nil || len(starts) == 0 {
        return nil, err
    }

    return starts[0], nil
}

// SessionStarts delivers a command with consecutive host reservations, one
// per successful program or shell request. Program launches share a snapshot
// of the input files. Open gives each instance a private drive.
// Once the command returns, no later guest event can consume unused slots.
// Guest faults are returned without starting any child sessions. Close each
// request after Open or when discarding an unused reservation.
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
// PM action. It copies the guest's files only for independent programs.
func (m *Machine) startFromControl(
    action func(int) error,
    id, firstID, slots int,
) ([]*SessionStart, error) {
    if firstID < firstChildSession || slots <= noSessionSlots ||
        m.parent != nil || m.term != nil || m.Drive.scratch != 0 ||
        m.process.sessionID != noSessionID {
        return nil, action(id)
    }

    m.process.sessionID = firstID
    m.process.sessionSlots = min(slots, MaxSessions - singleSession)

    defer func() {
        m.process.sessionID = noSessionID
        m.process.sessionSlots = noSessionSlots
        m.process.starts = nil
    }()

    if err := action(id); err != nil {
        for _, request := range m.process.starts {
            request.Close()
        }

        return nil, err
    }

    if m.desktop != nil {
        //live children already have a private CPU and access to the same volume
        return m.process.starts, nil
    }

    //a shell command needs no executable, DLL or document snapshot
    if !slices.ContainsFunc(m.process.starts, func(start *SessionStart) bool { return start.Find == nil }) {
        return m.process.starts, nil
    }

    files := make(map[string][]byte)
    status := make(map[string][]byte)

    documents := newSessionStorage()

    defer documents.release()

    for name := range m.Drive.files {
        if !m.sessionFile(name) {
            continue
        }

        data, err := m.Drive.SnapshotFileIn(name, &documents.views)

        if err != nil {
            return nil, err
        }

        files[name] = data
        status[name] = m.Drive.sessionStatus(name)
    }

    for _, start := range m.process.starts {
        if start.Find != nil {
            continue
        }

        start.sourceStorage = m.process.sourceStorage.retain()
        start.documents = documents.retain()
        start.filesystem = m.Drive.filesystem
        start.diskLimit = m.Drive.limit
        start.Files = files
        start.Status = status
        start.processors = m.Processors()
    }

    return m.process.starts, nil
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

// Arguments returns a sibling program's guest inputs or the original
// program's selected document. The string goes only to the guest PIB.
func (s *SessionStart) Arguments() string {
    if s.arguments != "" {
        return s.arguments
    }

    if strings.Contains(s.Document, " ") {
        return `"` + s.Document + `"`
    }

    return s.Document
}

// Open hands a prepared desktop child to its host or creates a shell search
// or private process. The caller owns the machine and closes it even if its
// first Run fails. A prepared request can be consumed only once.
func (s *SessionStart) Open() (*Machine, error) {
    if s.Find != nil {
        return s.Find.Open()
    }

    if s.prepared != nil {
        m := s.prepared
        s.prepared = nil

        return m, nil
    }

    if len(s.Image) == 0 {
        return nil, errors.New("the session request is no longer available")
    }

    m, err := NewSessionImage(s.Name, s.Image, s.Arguments(), s.Libraries)

    if err != nil {
        return nil, err
    }

    defer func() {
        if err != nil {
            m.Close()
            m.Drive.Close()
        }
    }()

    if s.filesystem != "" {
        if err = m.Drive.SetFileSystem(s.filesystem); err != nil {
            return nil, err
        }
    }

    if err = m.Drive.SetDiskLimit(s.diskLimit); err != nil {
        return nil, err
    }

    if s.processors >= SingleProcessor {
        if err = m.SetProcessors(s.processors); err != nil {
            return nil, err
        }
    }

    for name, content := range s.Files {
        if err = m.Drive.PutSessionFile(name, content, s.Status[name]); err != nil {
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

// SessionStatusLimit bounds the packed OS/2 timestamps, attributes and
// optional FEA2LIST that a host can transfer for one file or directory.
const SessionStatusLimit = sessionEA + eaListLimit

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

    if len(status) < sessionEA || len(status) > SessionStatusLimit {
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

// startSession handles related PM startup and VIO commands, the virtual
// book reader, independent PM launches and the VP debugger's preauthorized
// MAIN.EXE request. Independent programs must come from host-selected
// original images. No request opens a host file.
func (m *Machine) startSession(p params) int {
    const (
        startSize     = 60 // STARTDATA.Length for the flat OS/2 request.
        programOffset = 12 // PgmName, a flat PSZ.
        inputOffset   = 16 // PgmInputs, an optional flat PSZ.
        typeOffset    = 28 // InheritOpt and SessionType share one ULONG.
        pmType        = 3  // SSF_TYPE_PM in the high word.
    )

    data := p[0]

    const minimumSize = programOffset + dwordBytes // Through PgmName in STARTDATA.

    if !m.guestBuffer(data, minimumSize, readAccess) ||
        !m.guestBuffer(p[1], dwordBytes, writeAccess) ||
        !m.guestBuffer(p[2], dwordBytes, writeAccess) ||
        m.word(data) & wordMask < minimumSize {
        return rcAccessDenied
    }

    related := m.word(data) >> wordBits == ssfRelatedChild
    canStartRelated := related && (m.command != nil || m.process.startingPM)

    if m.term == nil && !canStartRelated &&
        (m.process.sessionID < firstChildSession || m.process.source == nil) {
        return rcAccessDenied
    }

    program, ok := m.sessionText(m.word(data + programOffset))

    if !ok {
        return rcAccessDenied
    }

    name := m.Drive.resolve(program)

    if canStartRelated {
        if m.word(data) & wordMask != startSize || !m.guestBuffer(data, startSize, readAccess) {
            return rcInvalidParameter
        }

        return m.startRelatedSession(p, program)
    }

    if m.term != nil {
        if path, rc := m.applicationPath(program); rc == rcOK && m.systemViewerAvailable(path) {
            if m.term.help != nil || m.word(data) != startSize || !m.guestBuffer(data, startSize, readAccess) {
                return rcAccessDenied
            }

            kind := m.word(data + typeOffset) >> wordBits
            line, valid := m.sessionText(m.word(data + inputOffset))

            if !valid || kind != ssfTypeDefault && kind != pmType {
                return rcInvalidParameter
            }

            m.term.help = m.viewBook(line)

            if m.term.help == nil {
                return rcFileNotFound
            }

            m.words(p[1], terminalPID)
            m.words(p[2], terminalPID)

            return rcOK
        }

        if m.Child == nil || m.term.launch != nil || name != "C:\\MAIN.EXE" {
            return rcAccessDenied
        }

        m.term.launchViews.Close()

        image, err := m.Drive.SnapshotFileIn(name, &m.term.launchViews)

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
    sibling := name != m.process.source.Name

    if m.word(data) != startSize || !m.guestBuffer(data, startSize, readAccess) ||
        m.desktop == nil && !m.packagedProgram(program, name) {
        return rcAccessDenied
    }

    //accept SSF_TYPE_DEFAULT and SSF_TYPE_PM without environment or geometry overrides
    for field := dwordBytes; field < startSize; field += dwordBytes {
        if field == programOffset || field == inputOffset {
            continue
        }

        value := m.word(data + field)

        if field == typeOffset {
            //STARTDATA.InheritOpt and SessionType are consecutive USHORTs
            kind, inherit := value >> wordBits, value & wordMask

            if kind != ssfTypeDefault && kind != pmType || !m.sessionInheritance(inherit) {
                return rcAccessDenied
            }

            continue
        }

        if value != 0 {
            return rcAccessDenied
        }
    }

    if m.desktop != nil {
        inherit := m.word(data + typeOffset) & wordMask

        return m.startDesktopSession(p, program, m.word(data + inputOffset), inherit)
    }

    start := &SessionStart{ChildProgram: *m.process.source}

    if sibling {
        candidate := m.process.programs[name]
        image, err := link(candidate, start.Libraries)

        if err != nil || image.kind != windowAPI {
            return rcAccessDenied
        }

        start.Name = name
        start.Image = candidate
    }

    if !m.sessionInput(start, m.word(data + inputOffset), sibling) {
        return rcAccessDenied
    }

    m.words(p[1], id)
    m.words(p[2], id)

    m.reserveSession(start)

    return rcOK
}

// reserveSession consumes one host slot for a validated session request.
// Program and shell requests share the same limit and launch order.
func (m *Machine) reserveSession(start *SessionStart) {
    m.process.starts = append(m.process.starts, start)

    if m.process.sessionSlots > singleSession {
        m.process.sessionSlots--
        m.process.sessionID++
    } else {
        m.process.sessionSlots = noSessionSlots
        m.process.sessionID = noSessionID
    }
}
