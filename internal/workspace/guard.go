package workspace

import (
    "bytes"
    "crypto/sha256"
    "database/sql"
    "encoding/binary"
    "fmt"
    "maps"
    "os"
    "path/filepath"
    "slices"

    "pmanywhere/program"
)

// guardSchema extends the initial SQLite format on the next explicit save.
// Older path-only mappings stay unresolved until the user selects them again.
const guardSchema = `
CREATE TABLE IF NOT EXISTS volume_guard (
    volume TEXT PRIMARY KEY,
    directory_id TEXT NOT NULL,
    base_hash BLOB,
    desired_hash BLOB
);
CREATE TABLE IF NOT EXISTS file_guard (
    volume TEXT NOT NULL,
    name TEXT NOT NULL,
    signature TEXT NOT NULL,
    PRIMARY KEY (volume, name)
);
`

// volumeGuard binds a selection to a host directory, and a pending journal
// to both snapshots recorded in the same SQLite transaction.
type volumeGuard struct {
    directoryID string
    baseHash    []byte
    desiredHash []byte
    files       fileGuards
}

// directoryID takes the identity from the open directory handle, including
// the volume on Windows, so a rename cannot redirect the lookup to a new tree.
func directoryID(root *os.Root, expected os.FileInfo) (string, error) {
    file, err := root.Open(".")

    if err != nil {
        return "", err
    }

    defer file.Close()

    info, err := file.Stat()

    if err != nil || !info.IsDir() || !os.SameFile(info, expected) {
        return "", fmt.Errorf("host directory changed while opening")
    }

    id := hostFileIdentity(file, info)

    if id == "" {
        return "", fmt.Errorf("cannot verify host directory identity")
    }

    return id, nil
}

// openSubdirectory checks the final directory entry against the opened
// handle before using a private C: volume or either recovery tree.
func openSubdirectory(parent *os.Root, name string) (*os.Root, os.FileInfo, error) {
    info, err := parent.Lstat(name)

    if err != nil {
        return nil, nil, err
    }

    if !info.IsDir() {
        return nil, nil, fmt.Errorf("%s must be a real directory", name)
    }

    root, err := parent.OpenRoot(name)

    if err != nil {
        return nil, nil, err
    }

    opened, err := root.Stat(".")

    if err != nil || !os.SameFile(info, opened) {
        root.Close()

        return nil, nil, fmt.Errorf("workspace directory changed: %s", name)
    }

    return root, opened, nil
}

// openMount verifies a selection against the exact handle used for reading.
func openMount(mount *Mount, selecting bool) (*os.Root, os.FileInfo, error) {
    info, err := os.Lstat(mount.Folder)

    if err != nil {
        return nil, nil, err
    }

    if !info.IsDir() {
        return nil, nil, fmt.Errorf("select a real folder without a symbolic link")
    }

    root, err := os.OpenRoot(mount.Folder)

    if err != nil {
        return nil, nil, err
    }

    id, err := directoryID(root, info)

    if err != nil {
        root.Close()

        return nil, nil, err
    }

    if selecting {
        mount.DirectoryID = id
    } else if id != mount.DirectoryID {
        root.Close()

        return nil, nil, fmt.Errorf("saved folder identity is missing or changed")
    }

    return root, info, nil
}

// snapshotFiles binds the writable entries to their original host handles.
func snapshotFiles(root *os.Root, files fileGuards) (map[string][]byte, error) {
    return program.SnapshotRootChecked(root, nil, files.record)
}

// snapshotMount reads only after binding an explicit selection or checking
// the saved identity of a remembered folder.
func (p *Profile) snapshotMount(mount *Mount, selecting bool) (map[string][]byte, os.FileInfo, error) {
    root, info, err := openMount(mount, selecting)

    if err != nil {
        return nil, nil, err
    }

    defer root.Close()

    if !mount.ReadWrite {
        entries, err := program.SnapshotRootIn(root, nil, nil, &p.views)

        return entries, info, err
    }

    sources := make(fileGuards)
    entries, err := program.SnapshotRootIn(root, nil, sources.record, &p.views)
    mount.sources = sources

    return entries, info, err
}

// selectMount keeps a profile, its database and its recovery files out of
// the mounted guest tree, including when either path has an aliased parent.
func (p *Profile) selectMount(folder string, rw bool) (Mount, map[string][]byte, os.FileInfo, error) {
    abs, err := filepath.Abs(folder)

    if folder == "" || err != nil {
        return Mount{}, nil, nil, fmt.Errorf("select a folder to mount")
    }

    selected, err := filepath.EvalSymlinks(abs)

    if err != nil {
        return Mount{}, nil, nil, err
    }

    profile, err := filepath.EvalSymlinks(p.dir)

    if err != nil {
        return Mount{}, nil, nil, err
    }

    if containsFolder(profile, selected) || containsFolder(selected, profile) {
        return Mount{}, nil, nil, fmt.Errorf("select a folder separate from the workspace")
    }

    mount := Mount{Folder: abs, ReadWrite: rw}
    data, identity, err := p.snapshotMount(&mount, true)

    return mount, data, identity, err
}

// containsFolder reports whether inner is at or below outer, checking the
// actual directory identities to handle case-insensitive file systems.
func containsFolder(outer, inner string) bool {
    info, err := os.Stat(outer)

    if err != nil {
        return true
    }

    for {
        ancestor, err := os.Stat(inner)

        if err != nil || os.SameFile(info, ancestor) {
            return true
        }

        parent := filepath.Dir(inner)

        if parent == inner {
            return false
        }

        inner = parent
    }
}

// treeDigest covers the full OS/2 name, including directory markers, and
// exact data of each entry. Lengths prevent ambiguous name/data boundaries.
func treeDigest(tree map[string][]byte) []byte {
    hash := sha256.New()
    entries := canonicalTree(tree)

    for _, name := range slices.Sorted(maps.Keys(entries)) {
        data := entries[name]

        hash.Write(binary.LittleEndian.AppendUint64(nil, uint64(len(name))))
        hash.Write([]byte(name))
        hash.Write(binary.LittleEndian.AppendUint64(nil, uint64(len(data))))
        hash.Write(data)
    }

    return hash.Sum(nil)
}

// guardVolume stores the original host identity even when there are no
// changes. A journal without a verifiable target cannot be replayed.
func guardVolume(tx *sql.Tx, letter, id string, pending *Pending) error {
    var base, desired []byte

    if pending != nil {
        if id == "" {
            return fmt.Errorf("missing target identity for %s drive recovery", letter)
        }

        if err := pending.writeFileGuards(tx, letter); err != nil {
            return err
        }

        base = pending.baselineDigest()
        desired = treeDigest(pending.Desired)
    }

    _, err := tx.Exec("INSERT INTO volume_guard VALUES (?, ?, ?, ?)", letter, id, base, desired)

    return err
}

// readGuards accepts older clean workspaces without changing the database
// on open. An older unverified journal is retained for manual recovery.
func (p *Profile) readGuards(loaded *state) (map[string]volumeGuard, error) {
    var exists bool

    err := p.database.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='volume_guard')").Scan(&exists)

    if err != nil || !exists {
        return nil, err
    }

    rows, err := p.database.Query("SELECT volume, directory_id, base_hash, desired_hash FROM volume_guard")

    if err != nil {
        return nil, err
    }

    defer rows.Close()

    guards := make(map[string]volumeGuard)

    for rows.Next() {
        var volume string
        var guard volumeGuard

        if err = rows.Scan(&volume, &guard.directoryID, &guard.baseHash, &guard.desiredHash); err != nil {
            return nil, err
        }

        if volume == "C" && loaded.Native != nil {
            loaded.Native.DirectoryID = guard.directoryID
        } else if mount, ok := loaded.Mounts[volume]; ok {
            mount.DirectoryID = guard.directoryID
            loaded.Mounts[volume] = mount
        } else {
            return nil, fmt.Errorf("identity for unknown virtual drive")
        }

        guards[volume] = guard
    }

    return guards, rows.Err()
}

// verified checks the two independently stored digests before a missing
// file can be interpreted as an intentional deletion.
func (g volumeGuard) verified(pending *Pending) bool {
    return g.directoryID != "" &&
        bytes.Equal(g.baseHash, pending.baselineDigest()) &&
        bytes.Equal(g.desiredHash, treeDigest(pending.Desired))
}

// canResume permits completed operations from a verified journal. Every
// entry, including its presence and type, must match one of the two images.
func (p *Pending) canResume(current map[string][]byte) bool {
    if !p.verified {
        return false
    }

    old, next, actual := canonicalTree(p.Base), canonicalTree(p.Desired), canonicalTree(current)

    for name, data := range actual {
        before, was := old[name]
        after, will := next[name]

        if (!was || !bytes.Equal(data, before)) && (!will || !bytes.Equal(data, after)) {
            return false
        }
    }

    for name := range old {
        if _, ok := actual[name]; ok {
            continue
        }

        if _, ok := next[name]; ok {
            return false
        }
    }

    return true
}
