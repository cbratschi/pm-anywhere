package pm

import (
    "bytes"
    "sync/atomic"

    "pmanywhere/internal/hostfile"
)

// sessionStorage owns immutable program images or a command's document
// snapshots. Independent requests can outlive their parent and each other.
// Only the creator populates the scope, before sharing it with any request.
type sessionStorage struct {
    views hostfile.Scope
    users atomic.Int32
}

// newSessionStorage gives the creator the first reference.
func newSessionStorage() *sessionStorage {
    storage := new(sessionStorage)

    storage.users.Store(1)

    return storage
}

// retain gives one launch request its own reference.
func (s *sessionStorage) retain() *sessionStorage {
    if s != nil {
        s.users.Add(1)
    }

    return s
}

// release unmaps the snapshots when their final owner is finished.
func (s *sessionStorage) release() {
    if s != nil && s.users.Add(-1) == 0 {
        s.views.Close()
    }
}

// setSessionSource freezes the authorized executable and linked DLLs for
// independent DosStartSession requests. The launch data may itself be a
// short-lived host mapping. Never resolve the code again on writable C:.
func (m *Machine) setSessionSource(name string, data []byte, libraries map[string][]byte) error {
    storage := newSessionStorage()
    image, err := storage.views.Snapshot(bytes.NewReader(data), len(data))

    if err != nil {
        storage.release()

        return err
    }

    source := &ChildProgram{
        Name:      name,
        Image:     image,
        Libraries: make(map[string][]byte, len(libraries)),
    }

    for file, library := range libraries {
        captured, err := storage.views.Snapshot(bytes.NewReader(library), len(library))

        if err != nil {
            storage.release()

            return err
        }

        source.Libraries[file] = captured
    }

    m.process.sourceStorage.release()

    m.process.sourceStorage = storage
    m.process.source = source

    return nil
}

// Close releases pending desktop children or private snapshots. An opened
// child belongs to the host. A discarded request cannot be used again.
func (s *SessionStart) Close() {
    if s.prepared != nil {
        s.prepared.Close()

        s.prepared = nil
    }

    s.sourceStorage.release()
    s.documents.release()

    s.sourceStorage = nil
    s.documents = nil
    s.Image = nil
    s.Libraries = nil
    s.Files = nil
    s.Status = nil
}
