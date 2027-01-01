package workspace

import (
    "crypto/rand"
    "database/sql"
    "fmt"
    "net/url"
    "os"
    "path/filepath"
    "strings"
    "time"

    _ "modernc.org/sqlite"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// databaseFile names the SQLite metadata store within a single workspace.
const databaseFile = "workspace.db"

// schema keeps metadata and media references in transactional SQL rows.
// C: and recovery contents live in ordinary files.
const schema = `
CREATE TABLE IF NOT EXISTS profile (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    version INTEGER NOT NULL,
    application TEXT NOT NULL,
    native INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS mount (
    letter TEXT PRIMARY KEY,
    folder TEXT NOT NULL,
    read_write INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS os2_status (
    volume TEXT NOT NULL,
    name TEXT NOT NULL,
    status BLOB NOT NULL,
    extended_attributes BLOB,
    host_modified INTEGER NOT NULL DEFAULT 0,
    host_identity TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (volume, name)
);
CREATE TABLE IF NOT EXISTS recovery (
    volume TEXT PRIMARY KEY,
    directory TEXT NOT NULL
);
`

// ProfileExists checks only the presence of the native SQLite database or
// a previously saved image, without reading any guest documents.
func ProfileExists(dir string) bool {
    for _, name := range []string{databaseFile, profileFile} {
        if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
            return true
        }
    }

    return false
}

// ProfileInitialized reports an existing C drive, not merely a prepared
// mount configuration. First launch must still load its original samples.
func ProfileInitialized(dir string) bool {
    if info, err := os.Lstat(filepath.Join(dir, nativeDriveDirectory)); err == nil && info.IsDir() {
        return true
    }

    info, err := os.Lstat(filepath.Join(dir, profileFile))

    return err == nil && info.Mode().IsRegular()
}

// openDatabase opens the exact private profile database, never a symlink.
// The profile lock held by the caller serializes all PM sessions.
func (p *Profile) openDatabase(create bool) error {
    if p.database != nil {
        return nil
    }

    name := filepath.Join(p.dir, databaseFile)
    info, err := p.root.Lstat(databaseFile)

    if os.IsNotExist(err) && create {
        f, e := p.root.OpenFile(databaseFile, os.O_CREATE | os.O_EXCL | os.O_WRONLY, privateFile)

        if e != nil {
            return e
        }

        f.Close()
    } else if err != nil {
        return err
    } else if !info.Mode().IsRegular() || info.Size() > maxProfileBytes {
        return fmt.Errorf("workspace database must be a bounded regular file")
    }

    absolute := filepath.ToSlash(name)

    if !strings.HasPrefix(absolute, "/") {
        absolute = "/" + absolute
    }

    dsn := (&url.URL{Scheme: "file", Path: absolute}).String()
    db, err := sql.Open("sqlite", dsn)

    if err != nil {
        return err
    }

    db.SetMaxOpenConns(1)

    if _, err = db.Exec("PRAGMA journal_mode=DELETE; PRAGMA synchronous=FULL;"); err != nil {
        db.Close()

        return err
    }

    if create {
        if _, err = db.Exec(schema); err != nil {
            db.Close()

            return err
        }
    }

    p.database = db

    return nil
}

// readDatabase restores identity, mount configuration, raw binary metadata
// and references to ordinary filesystem recovery trees.
func (p *Profile) readDatabase(application string, existing bool) error {
    if err := p.openDatabase(false); err != nil {
        return err
    }

    var loaded state
    var native bool

    err := p.database.QueryRow("SELECT version, application, native FROM profile WHERE id=1").
        Scan(&loaded.Version, &loaded.Application, &native)

    if err != nil {
        return err
    }

    if loaded.Version != profileVersion || loaded.Application == "" && native ||
        (!existing && loaded.Application != "" && loaded.Application != application) {
        return fmt.Errorf("workspace database belongs to another application or format")
    }

    if !existing && loaded.Application == "" {
        //A preconfigured mount-only profile is bound by its first guest.
        loaded.Application = application
    }

    loaded.Mounts = make(map[string]Mount)

    if native {
        loaded.Native = &nativeDriveState{
            Status:   make(map[string][]byte),
            Modified: make(map[string]time.Time),
            FileIDs:  make(map[string]string),
        }
    }

    rows, err := p.database.Query("SELECT letter, folder, read_write FROM mount")

    if err != nil {
        return err
    }

    for rows.Next() {
        var letter string
        var mount Mount

        if err = rows.Scan(&letter, &mount.Folder, &mount.ReadWrite); err != nil ||
            !validLetter(letter) || !filepath.IsAbs(mount.Folder) {
            rows.Close()

            return fmt.Errorf("invalid saved mount")
        }

        mount.Metadata = make(map[string][]byte)
        loaded.Mounts[letter] = mount
    }

    err = rows.Err()

    rows.Close()

    if err != nil {
        return err
    }

    rows, err = p.database.Query(
        "SELECT volume, name, status, extended_attributes, host_modified, host_identity FROM os2_status",
    )

    if err != nil {
        return err
    }

    for rows.Next() {
        var volume, name, id string
        var raw, eas []byte
        var mtime int64

        if err = rows.Scan(&volume, &name, &raw, &eas, &mtime, &id); err != nil {
            rows.Close()

            return err
        }

        raw = append(raw, eas...)

        if volume == "C" && loaded.Native != nil {
            if name == "" {
                loaded.Native.RootStatus = raw
            } else {
                loaded.Native.Status[name] = raw

                if mtime != 0 {
                    loaded.Native.Modified[name] = time.Unix(0, mtime)
                }

                if id != "" {
                    loaded.Native.FileIDs[name] = id
                }
            }
        } else if mount, ok := loaded.Mounts[volume]; ok {
            if name == "" {
                mount.RootStatus = raw
            } else {
                mount.Metadata[name] = raw
            }

            loaded.Mounts[volume] = mount
        } else {
            rows.Close()

            return fmt.Errorf("metadata for unknown virtual drive")
        }
    }

    err = rows.Err()

    rows.Close()

    if err != nil {
        return err
    }

    guards, err := p.readGuards(&loaded)

    if err != nil {
        return err
    }

    if err = p.readFileGuards(guards); err != nil {
        return err
    }

    rows, err = p.database.Query("SELECT volume, directory FROM recovery")

    if err != nil {
        return err
    }

    p.recovery = make(map[string]string)

    for rows.Next() {
        var volume, directory string

        if err = rows.Scan(&volume, &directory); err != nil {
            rows.Close()

            return err
        }

        pending, err := p.loadRecovery(directory)

        if err != nil {
            rows.Close()

            return err
        }

        pending.Guards = guards[volume].files

        if !guards[volume].verified(pending) {
            rows.Close()

            return fmt.Errorf("cannot verify %s recovery in %s, original files retained", volume, directory)
        }

        pending.verified = true
        p.recovery[volume] = directory

        if volume == "C" && loaded.Native != nil {
            loaded.Native.Pending = pending
        } else if mount, ok := loaded.Mounts[volume]; ok && mount.ReadWrite {
            mount.Pending = pending
            loaded.Mounts[volume] = mount
        } else {
            rows.Close()

            return fmt.Errorf("recovery for unknown or read-only drive")
        }
    }

    err = rows.Err()

    rows.Close()

    if err != nil {
        return err
    }

    for letter, guard := range guards {
        if (guard.baseHash != nil || guard.desiredHash != nil) && p.recovery[letter] == "" {
            return fmt.Errorf("missing recovery reference for %s drive", letter)
        }
    }

    p.state = loaded

    return nil
}

// recoveryName restricts SQL references to private folders created below
// the profile, never a decoded guest or outside host path.
func recoveryName(name string) bool {
    suffix, ok := strings.CutPrefix(name, ".recovery-")

    //crypto/rand.Text currently returns at least 128 bits as base32
    const minSuffixLength = 26

    if !ok || len(suffix) < minSuffixLength {
        return false
    }

    for _, c := range suffix {
        if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
            return false
        }
    }

    return true
}

// loadRecovery reads both real file trees retained on a failed sync.
func (p *Profile) loadRecovery(name string) (*Pending, error) {
    if !recoveryName(name) {
        return nil, fmt.Errorf("invalid recovery directory")
    }

    info, err := p.root.Lstat(name)

    if err != nil || !info.IsDir() {
        return nil, fmt.Errorf("workspace recovery directory unavailable")
    }

    root, err := p.root.OpenRoot(name)

    if err != nil {
        return nil, err
    }

    defer root.Close()

    read := func(folder string) (map[string][]byte, error) {
        info, err := root.Lstat(folder)

        if err != nil || !info.IsDir() {
            return nil, fmt.Errorf("invalid recovery tree")
        }

        dir, err := root.OpenRoot(folder)

        if err != nil {
            return nil, err
        }

        defer dir.Close()

        entries, err := program.SnapshotRootIn(dir, nil, nil, &p.views)

        if err != nil {
            return nil, err
        }

        if _, err = hostNames(entries); err != nil {
            return nil, err
        }

        return entries, nil
    }

    base, err := read("base")

    if err != nil {
        return nil, err
    }

    desired, err := read("desired")

    if err != nil {
        return nil, err
    }

    return &Pending{Base: base, Desired: desired}, nil
}

// writeRecovery creates bounded ordinary filesystem copies before publishing
// their references in the database transaction. No document bytes enter SQL.
func (p *Profile) writeRecovery(pending *Pending) (name string, err error) {
    name = ".recovery-" + rand.Text()

    if err = p.root.Mkdir(name, privateDirectory); err != nil {
        return "", err
    }

    created := name

    defer func() {
        if err != nil {
            p.root.RemoveAll(created)
        }
    }()

    root, err := p.root.OpenRoot(name)

    if err != nil {
        return "", err
    }

    defer root.Close()

    for directory, tree := range map[string]map[string][]byte{"base": pending.Base, "desired": pending.Desired} {
        if err = root.Mkdir(directory, privateDirectory); err != nil {
            return "", err
        }

        subtree, _, err := openSubdirectory(root, directory)

        if err != nil {
            return "", err
        }

        copyTree := &Pending{Base: map[string][]byte{}, Desired: tree}
        err = syncRoot(subtree, copyTree, snapshotFiles)
        closeErr := subtree.Close()

        if err != nil {
            return "", err
        }

        if closeErr != nil {
            return "", closeErr
        }
    }

    if err = syncDirectory(root, "."); err != nil {
        return "", err
    }

    if err = syncDirectory(p.root, "."); err != nil {
        return "", err
    }

    saved, err := p.loadRecovery(name)

    if err != nil || !sameTree(saved.Base, pending.Base) || !sameTree(saved.Desired, pending.Desired) {
        return "", fmt.Errorf("workspace recovery copy could not be verified")
    }

    return name, nil
}

// saveDatabase publishes all profile metadata in a single transaction.
// A pending delta refers to real recovery files; old references remain
// usable until the new transaction commits.
func (p *Profile) saveDatabase() (err error) {
    if err = p.openDatabase(true); err != nil {
        return err
    }

    next := make(map[string]string)
    pending := make(map[string]*Pending)

    if p.state.Native != nil && p.state.Native.Pending != nil {
        pending["C"] = p.state.Native.Pending
    }

    for letter, mount := range p.state.Mounts {
        if mount.Pending != nil {
            pending[letter] = mount.Pending
        }
    }

    //keep new recovery folders if a transaction's outcome is uncertain
    for letter, delta := range pending {
        name, e := p.writeRecovery(delta)

        if e != nil {
            return e
        }

        next[letter] = name
    }

    tx, err := p.database.Begin()

    if err != nil {
        return err
    }

    defer tx.Rollback()

    if _, err = tx.Exec(guardSchema); err != nil {
        return err
    }

    if _, err = tx.Exec(
        "DELETE FROM file_guard; DELETE FROM volume_guard; DELETE FROM profile; " +
            "DELETE FROM mount; DELETE FROM os2_status; DELETE FROM recovery;",
    ); err != nil {
        return err
    }

    if _, err = tx.Exec(
        "INSERT INTO profile VALUES (1, ?, ?, ?)",
        profileVersion,
        p.state.Application,
        p.state.Native != nil,
    ); err != nil {
        return err
    }

    put := func(volume, name string, raw []byte, modified time.Time, id string) error {
        if len(raw) == 0 {
            return nil
        }

        var stamp int64

        if !modified.IsZero() {
            stamp = modified.UnixNano()
        }

        header, eas, err := pm.SplitWorkspaceStatus(raw)

        if err != nil {
            return err
        }

        _, err = tx.Exec("INSERT INTO os2_status VALUES (?, ?, ?, ?, ?, ?)", volume, name, header, eas, stamp, id)

        return err
    }

    if native := p.state.Native; native != nil {
        if err = guardVolume(tx, "C", native.DirectoryID, native.Pending); err != nil {
            return err
        }

        if err = put("C", "", native.RootStatus, time.Time{}, ""); err != nil {
            return err
        }

        for name, raw := range native.Status {
            if err = put("C", name, raw, native.Modified[name], native.FileIDs[name]); err != nil {
                return err
            }
        }
    }

    for letter, mount := range p.state.Mounts {
        if _, err = tx.Exec(
            "INSERT INTO mount VALUES (?, ?, ?)",
            letter,
            mount.Folder,
            mount.ReadWrite,
        ); err != nil {
            return err
        }

        if err = guardVolume(tx, letter, mount.DirectoryID, mount.Pending); err != nil {
            return err
        }

        if err = put(letter, "", mount.RootStatus, time.Time{}, ""); err != nil {
            return err
        }

        for name, raw := range mount.Metadata {
            if err = put(letter, name, raw, time.Time{}, ""); err != nil {
                return err
            }
        }
    }

    for letter, name := range next {
        if _, err = tx.Exec("INSERT INTO recovery VALUES (?, ?)", letter, name); err != nil {
            return err
        }
    }

    if err = tx.Commit(); err != nil {
        return err
    }

    for _, name := range p.recovery {
        if recoveryName(name) {
            p.root.RemoveAll(name)
        }
    }

    p.recovery = next

    return nil
}
