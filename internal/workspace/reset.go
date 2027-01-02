package workspace

import (
    "errors"
    "fmt"
    "io/fs"
    "os"
    "path/filepath"
    "slices"
    "strings"
    "time"
)

// SharedDirectory is the installed system, which is never eligible for
// a private program reset. Backup names record the UTC instant of the save.
// Staging directories make an interrupted move resumable without SQLite.
const (
    SharedDirectory  = "shared-system"
    checkpointLayout = ".saved-20060102T150405.000000000Z"
    savingDirectory  = ".reset-pending"
    loadingDirectory = ".restore-pending"
)

// Recovery holds the normal private workspace lock without opening a possibly
// corrupt database. Saved copies are ordered newest first.
type Recovery struct {
    root    *os.Root
    lock    *os.File
    pending string
    Current bool
    Saved   []time.Time
}

// lockWorkspace takes the same exclusive lock for normal use and recovery.
// A substituted directory entry cannot authorize editing another profile.
func lockWorkspace(root *os.Root) (*os.File, error) {
    info, err := root.Lstat(profileLock)

    if err == nil && !info.Mode().IsRegular() {
        return nil, errors.New("workspace lock must be a regular file")
    }

    if err != nil && !os.IsNotExist(err) {
        return nil, err
    }

    lock, err := root.OpenFile(profileLock, os.O_CREATE | os.O_RDWR, privateFile)

    if err != nil {
        return nil, err
    }

    if err = lockFile(lock); err != nil {
        lock.Close()

        return nil, fmt.Errorf("workspace already in use: %w", err)
    }

    opened, statErr := lock.Stat()
    entry, err := root.Lstat(profileLock)

    if statErr != nil || err != nil || !entry.Mode().IsRegular() || !os.SameFile(opened, entry) ||
        info != nil && !os.SameFile(info, opened) {
        lock.Close()

        return nil, errors.New("workspace lock changed")
    }

    return lock, nil
}

// pendingRecovery detects an interrupted operation and refuses ambiguous
// states. A normal launch must never create a new database in a partial C:.
func pendingRecovery(root *os.Root) (string, error) {
    pending := ""

    for _, name := range []string{savingDirectory, loadingDirectory} {
        info, err := root.Lstat(name)

        if os.IsNotExist(err) {
            continue
        }

        if err != nil {
            return "", err
        }

        if !info.IsDir() || pending != "" {
            return "", errors.New("invalid workspace recovery state")
        }

        pending = name
    }

    return pending, nil
}

// OpenRecovery lists restore points under a closed, catalog-selected private
// workspace. It never opens a mount or creates a missing guest volume.
func OpenRecovery(base, key string) (*Recovery, error) {
    if !filepath.IsLocal(key) || strings.ContainsAny(key, "./\\:") ||
        strings.EqualFold(key, SharedDirectory) {
        return nil, errors.New("choose a private program workspace")
    }

    parent, err := os.OpenRoot(base)

    if err != nil {
        return nil, err
    }

    defer parent.Close()

    root, identity, err := openSubdirectory(parent, key)

    if err != nil {
        return nil, err
    }

    if shared, e := parent.Lstat(SharedDirectory); e == nil && os.SameFile(identity, shared) {
        root.Close()

        return nil, errors.New("the shared drive cannot be reset here")
    }

    lock, err := lockWorkspace(root)

    if err != nil {
        root.Close()

        return nil, err
    }

    r := &Recovery{root: root, lock: lock}
    r.pending, err = pendingRecovery(root)

    if err != nil {
        r.Close()

        return nil, err
    }

    entries, err := fs.ReadDir(root.FS(), ".")

    if err != nil {
        r.Close()

        return nil, err
    }

    for _, entry := range entries {
        name := entry.Name()

        if _, ok := workspaceEntry(name); ok {
            r.Current = true
        } else if date, e := time.Parse(checkpointLayout, name); e == nil &&
            date.Format(checkpointLayout) == name && entry.IsDir() {
            r.Saved = append(r.Saved, date)
        }
    }

    slices.Reverse(r.Saved)

    return r, nil
}

// Close releases the lock after a confirmation, cancellation or error.
func (r *Recovery) Close() {
    r.lock.Close()
    r.root.Close()
}

// workspaceEntry identifies directories and files belonging to one save.
// Other host documents, launcher metadata and prior backups stay in place.
func workspaceEntry(name string) (directory, owned bool) {
    if name == nativeDriveDirectory || recoveryName(name) {
        return true, true
    }

    switch name {
        case profileFile, databaseFile, legacyBackupFile,
            databaseFile + "-journal", databaseFile + "-wal", databaseFile + "-shm":
            return false, true
    }

    return false, false
}

// saveMembers verifies entry types before creating staging markers. Only the
// active profile can contain unrelated files. A nil target means preflight.
func saveMembers(source, target *os.Root, active bool) ([]string, error) {
    entries, err := fs.ReadDir(source.FS(), ".")

    if err != nil {
        return nil, err
    }

    var names []string

    for _, entry := range entries {
        name := entry.Name()
        directory, owned := workspaceEntry(name)

        if !owned && active {
            continue
        }

        if !owned || directory != entry.IsDir() || !directory && !entry.Type().IsRegular() {
            return nil, fmt.Errorf("unexpected workspace entry %q", name)
        }

        if target != nil {
            if _, err := target.Lstat(name); !os.IsNotExist(err) {
                return nil, fmt.Errorf("refusing to overwrite workspace entry %q", name)
            }
        }

        names = append(names, name)
    }

    return names, nil
}

// moveSave moves only recognized entries between the locked profile and an
// in-profile staging directory. Check all destinations before the first move.
// A failed or interrupted series of renames can continue from remaining entries.
func (r *Recovery) moveSave(stage string) error {
    subtree, _, err := openSubdirectory(r.root, stage)

    if err != nil {
        return err
    }

    defer subtree.Close()

    source, target := r.root, subtree
    from, to := ".", stage

    if stage == loadingDirectory {
        source, target = subtree, r.root
        from, to = stage, "."
    }

    names, err := saveMembers(source, target, stage == savingDirectory)

    if err != nil {
        return err
    }

    for _, name := range names {
        if err := r.root.Rename(filepath.Join(from, name), filepath.Join(to, name)); err != nil {
            return err
        }
    }

    return nil
}

// Interrupted reports whether an earlier confirmed operation must finish first.
func (r *Recovery) Interrupted() bool {
    return r.pending != ""
}

// Finish completes the pending move. Only an emptied restore directory is
// removed. A backup always stays on the same file system as the original.
func (r *Recovery) Finish() error {
    if !r.Interrupted() {
        return errors.New("no pending recovery")
    }

    if err := r.moveSave(r.pending); err != nil {
        return err
    }

    if r.pending == loadingDirectory {
        if err := r.root.Remove(r.pending); err != nil {
            return err
        }
    } else {
        saved := time.Now().UTC().Format(checkpointLayout)

        if _, err := r.root.Lstat(saved); !os.IsNotExist(err) {
            return errors.New("backup name already in use")
        }

        if err := r.root.Rename(r.pending, saved); err != nil {
            return err
        }
    }

    r.Current = r.pending == loadingDirectory
    r.pending = ""

    return nil
}

// Reset sets aside the complete current save, including guest metadata and
// pending mount conflicts. The next launch initializes the original samples.
func (r *Recovery) Reset() error {
    if r.Interrupted() || !r.Current {
        return errors.New("no complete workspace available to reset")
    }

    if _, err := saveMembers(r.root, nil, true); err != nil {
        return err
    }

    if err := r.root.Mkdir(savingDirectory, privateDirectory); err != nil {
        return err
    }

    r.pending = savingDirectory

    return r.Finish()
}

// Restore promotes only a listed, real backup directory. Preserve the active
// contents first so the user can undo a restore in the same dialog later.
func (r *Recovery) Restore(date time.Time) error {
    if r.Interrupted() || !slices.Contains(r.Saved, date) {
        return errors.New("invalid restore point")
    }

    name := date.Format(checkpointLayout)
    backup, _, err := openSubdirectory(r.root, name)

    if err != nil {
        return err
    }

    names, err := saveMembers(backup, nil, false)

    backup.Close()

    if err != nil {
        return err
    }

    if len(names) == 0 {
        return errors.New("empty restore point")
    }

    if r.Current {
        if err := r.Reset(); err != nil {
            return err
        }
    }

    if err := r.root.Rename(name, loadingDirectory); err != nil {
        return err
    }

    r.pending = loadingDirectory

    return r.Finish()
}
