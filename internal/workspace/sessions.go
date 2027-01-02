package workspace

import (
    "crypto/rand"
    "encoding/hex"
    "encoding/json"
    "errors"
    "io"
    "os"
    "slices"
    "strings"
    "time"
)

// Session records are ephemeral launcher metadata outside every guest drive.
// Windows locks the first byte, so readers open the JSON immediately after it.
const (
    sessionFolder   = ".sessions"
    sessionIDBytes  = 16       // A random 128-bit name distinguishes simultaneous launches and reused PIDs.
    sessionPayload  = 1        // Offset after the byte reserved by lockFile.
    maxSessionBytes = 16 << 10 // Only short catalog labels, identifiers and a start time are stored.
    allSessionNames = -1       // Readdirnames returns every remaining entry without EOF.
    endSuffix       = ".end"
)

// RunningSession describes one native process. PID is informational only.
// ID identifies a single launch even after the Workplace itself restarts.
type RunningSession struct {
    ID      string
    Key     string
    Name    string
    PID     int
    Started time.Time
    Private bool
    Shared  bool
    Ending  bool `json:"-"`
}

// SessionLease keeps the launcher's record live until the guest host exits.
// A kernel lock is released even after a crash or a forced stop.
type SessionLease struct {
    folder *os.Root
    file   *os.File
    id     string
}

// sessionRoot opens a real private directory directly under the launcher base.
// A lookup never creates a workspace or follows a replacement symlink.
func sessionRoot(base string, create bool) (*os.Root, error) {
    if base == "" {
        return nil, errors.New("missing session directory")
    }

    if create {
        if err := os.MkdirAll(base, privateDirectory); err != nil {
            return nil, err
        }
    }

    root, err := os.OpenRoot(base)

    if err != nil {
        return nil, err
    }

    defer root.Close()

    if create {
        if err := root.Mkdir(sessionFolder, privateDirectory); err != nil && !os.IsExist(err) {
            return nil, err
        }
    }

    folder, _, err := openSubdirectory(root, sessionFolder)

    return folder, err
}

// StartSession publishes a host-owned record after locking a new random file.
// Drive scope and application identity are supplied by the launching host.
func StartSession(base string, app RunningSession) (*SessionLease, error) {
    if app.Name == "" || app.Shared && app.Private {
        return nil, errors.New("invalid session description")
    }

    var nonce [sessionIDBytes]byte

    rand.Read(nonce[:])

    app.ID = hex.EncodeToString(nonce[:])
    app.PID = os.Getpid()
    app.Started = time.Now().UTC()
    data, err := json.Marshal(app)

    if err != nil || len(data) > maxSessionBytes {
        return nil, errors.New("invalid session record")
    }

    folder, err := sessionRoot(base, true)

    if err != nil {
        return nil, err
    }

    file, err := folder.OpenFile(app.ID, os.O_RDWR | os.O_CREATE | os.O_EXCL, privateFile)

    if err != nil {
        folder.Close()

        return nil, err
    }

    lease := &SessionLease{folder: folder, file: file, id: app.ID}

    if err := lockFile(file); err != nil {
        lease.Close()

        return nil, err
    }

    if _, err := file.WriteAt(data, sessionPayload); err != nil {
        lease.Close()

        return nil, err
    }

    return lease, nil
}

// Close removes only this launch's marker and its own request. A stale record
// left by an abrupt termination is ignored because it holds no kernel lock.
func (s *SessionLease) Close() {
    owner, err := s.file.Stat()

    s.file.Close()

    if err == nil {
        info, err := s.folder.Lstat(s.id)

        if err == nil && os.SameFile(info, owner) {
            if s.EndRequested() {
                s.folder.Remove(s.id + endSuffix)
            }

            s.folder.Remove(s.id)
        }
    }

    s.folder.Close()
}

// EndRequested reports whether the launcher requested this exact session.
// A missing directory or a forged symlink cannot request a stop.
func (s *SessionLease) EndRequested() bool {
    return sessionEnding(s.folder, s.id)
}

// sessionEnding recognizes a regular, empty request file.
func sessionEnding(folder *os.Root, id string) bool {
    info, err := folder.Lstat(id + endSuffix)

    return err == nil && info.Mode().IsRegular() && info.Size() == 0
}

// readSession validates a launch token before any filesystem access. An
// unlocked file is a stale record and must never identify an active process.
func readSession(folder *os.Root, id string) (RunningSession, bool) {
    var app RunningSession

    if len(id) != hex.EncodedLen(sessionIDBytes) || strings.ToLower(id) != id {
        return app, false
    }

    if _, err := hex.DecodeString(id); err != nil {
        return app, false
    }

    info, err := folder.Lstat(id)

    if err != nil || !info.Mode().IsRegular() ||
        info.Size() <= sessionPayload || info.Size() > maxSessionBytes + sessionPayload {
        return app, false
    }

    file, err := folder.OpenFile(id, os.O_RDWR, privateFile)

    if err != nil {
        return app, false
    }

    defer file.Close()

    opened, err := file.Stat()

    if err != nil || !os.SameFile(info, opened) || !lockContended(lockFile(file)) {
        return app, false
    }

    payload := io.NewSectionReader(file, sessionPayload, info.Size() - sessionPayload)
    data, err := io.ReadAll(payload)

    if err != nil || json.Unmarshal(data, &app) != nil || app.ID != id ||
        app.PID <= 0 || app.Name == "" || app.Shared && app.Private || app.Started.IsZero() {
        return RunningSession{}, false
    }

    app.Ending = sessionEnding(folder, id)

    return app, true
}

// RunningSessions returns active launches in stable start order across
// Workplace restarts. It never opens any guest drive or saved document.
func RunningSessions(base string) ([]RunningSession, error) {
    folder, err := sessionRoot(base, false)

    if os.IsNotExist(err) {
        return nil, nil
    }

    if err != nil {
        return nil, err
    }

    defer folder.Close()

    dir, err := folder.Open(".")

    if err != nil {
        return nil, err
    }

    defer dir.Close()

    names, err := dir.Readdirnames(allSessionNames)

    if err != nil {
        return nil, err
    }

    var active []RunningSession

    for _, name := range names {
        if app, ok := readSession(folder, name); ok {
            active = append(active, app)
        }
    }

    slices.SortFunc(active, compareSessions)

    return active, nil
}

// compareSessions keeps ties stable even when the host clock is coarse.
func compareSessions(a, b RunningSession) int {
    if order := a.Started.Compare(b.Started); order != 0 {
        return order
    }

    return strings.Compare(a.ID, b.ID)
}

// RequestSessionEnd contacts the matching host through a new empty file.
// No process is ever signaled by a PID read from disk or supplied by the UI.
func RequestSessionEnd(base, id string) error {
    folder, err := sessionRoot(base, false)

    if err != nil {
        return err
    }

    defer folder.Close()

    app, ok := readSession(folder, id)

    if !ok {
        return errors.New("the selected session is no longer running")
    }

    if app.Ending {
        return nil
    }

    marker, err := folder.OpenFile(id + endSuffix, os.O_WRONLY | os.O_CREATE | os.O_EXCL, privateFile)

    if err != nil {
        return err
    }

    return marker.Close()
}
