package workspace

import (
    "bytes"
    "compress/gzip"
    "crypto/sha256"
    "fmt"
    "io"
    "io/fs"
    "maps"
    "os"
    "path"
    "path/filepath"
    "strings"
    "time"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// Native storage keeps the accessible C: tree and the migration backup
// beside the database in each private workspace.
const (
    nativeDriveDirectory = "C"                          // Real Finder-accessible private guest files.
    legacyBackupFile     = "legacy-workspace.backup.gz" // Immutable migration recovery copy.
)

// nativeDriveState stores only metadata during normal operation. Pending
// recovery bytes are retained exclusively while a checked save is incomplete.
type nativeDriveState struct {
    DirectoryID string               `json:"directoryID,omitempty"` // Host identity of the private C directory.
    Status      map[string][]byte    `json:"status"`
    RootStatus  []byte               `json:"rootStatus,omitempty"`
    FileIDs     map[string]string    `json:"-"`
    Modified    map[string]time.Time `json:"hostModified,omitempty"`
    Pending     *Pending             `json:"pending,omitempty"`
    sources     fileGuards           // Identity checks for the current C: snapshot.
}

// nativeSnapshot ignores Finder's local view metadata without treating it
// as guest data. No other native user file is excluded by name.
func nativeSnapshot(root *os.Root, views *hostfile.Scope) (map[string][]byte, error) {
    return program.SnapshotRootIn(root, skipNativeEntry, nil, views)
}

// snapshotNativeFiles binds the original C: entries to the same host
// handles used for reading, applying the file policy used during recovery.
func (p *Profile) snapshotNativeFiles(root *os.Root, files fileGuards) (map[string][]byte, error) {
    return program.SnapshotRootIn(root, skipNativeEntry, files.record, &p.views)
}

// skipNativeEntry applies the same host-only policy to ordinary and guarded reads.
func skipNativeEntry(rel string, item fs.DirEntry) bool {
    return !item.IsDir() && path.Base(rel) == ".DS_Store"
}

// NativeDirectory returns the actual C drive directory when the profile
// already uses native files. A legacy image requires explicit migration.
func (p *Profile) NativeDirectory() (string, error) {
    if p.state.Native == nil && p.state.Version == profileVersion {
        return "", fmt.Errorf("launch the program once to create its C drive")
    }

    if (p.state.Version != profileVersion && p.state.Version != nativeJSONVersion) || p.state.Native == nil {
        return "", fmt.Errorf("this legacy workspace must be migrated before opening C: in Finder")
    }

    name := filepath.Join(p.dir, nativeDriveDirectory)
    root, info, err := p.nativeRoot()

    if err != nil {
        return "", err
    }

    defer root.Close()

    id, err := directoryID(root, info)

    if err != nil {
        return "", err
    }

    if expected := p.state.Native.DirectoryID; expected != "" && expected != id {
        return "", fmt.Errorf("native C drive directory changed")
    }

    return name, nil
}

// nativeRoot refuses replaced directories and symlinks before opening C.
func (p *Profile) nativeRoot() (*os.Root, os.FileInfo, error) {
    return openSubdirectory(p.root, nativeDriveDirectory)
}

// readNativeMetadata collects per-file xattrs where supported. The manifest
// is a lossless fallback for systems that do not support native xattrs.
func readNativeMetadata(
    root *os.Root,
    entries map[string][]byte,
    state *nativeDriveState,
) (map[string][]byte, []byte, map[string]time.Time, error) {
    status := make(map[string][]byte)
    modified := make(map[string]time.Time)
    rootStatus := state.RootStatus
    byID := make(map[string]string)

    for name, id := range state.FileIDs {
        if _, duplicate := byID[id]; duplicate {
            byID[id] = ""
        } else {
            byID[id] = name
        }
    }

    rootFile, err := root.Open(".")

    if err != nil {
        return nil, nil, nil, err
    }

    if len(rootStatus) == 0 {
        if raw, e := readOS2Status(rootFile); e != nil {
            rootFile.Close()

            return nil, nil, nil, e
        } else if len(raw) != 0 {
            rootStatus = raw
        }
    }

    rootFile.Close()

    for name := range entries {
        key := drivequota.PathKey(name)
        rel := strings.TrimSuffix(name, "/")
        info, err := safeEntry(root, rel)

        if err != nil {
            return nil, nil, nil, err
        }

        f, err := root.Open(rel)

        if err != nil {
            return nil, nil, nil, err
        }

        opened, err := f.Stat()

        if err != nil || !os.SameFile(info, opened) {
            f.Close()

            return nil, nil, nil, fmt.Errorf("C drive entry changed: %s", name)
        }

        //match by stable file ID so EAs follow a Finder rename but not a replacement
        id := hostFileIdentity(f, opened)

        var raw []byte

        if priorID := state.FileIDs[key]; priorID == "" || priorID == id {
            raw = state.Status[key]
        }

        if len(raw) == 0 && id != "" {
            if prior := byID[id]; prior != "" {
                raw = state.Status[prior]
            }
        }

        if len(raw) == 0 && len(state.FileIDs) == 0 {
            raw, err = readOS2Status(f)
        }

        f.Close()

        if err != nil {
            return nil, nil, nil, err
        }

        if len(raw) != 0 {
            status[key] = raw
        }

        if !info.IsDir() {
            modified[key] = info.ModTime()
        }
    }

    return status, rootStatus, modified, nil
}

// writeNativeMetadata preserves packed guest status on the actual files and
// separately in the manifest. It never places OS/2 metadata in another
// application's file or changes unrelated extended attributes.
func writeNativeMetadata(root *os.Root, state *nativeDriveState, mirrorXattrs bool) error {
    var views hostfile.Scope

    defer views.Close()

    entries, err := nativeSnapshot(root, &views)

    if err != nil {
        return err
    }

    f, err := root.Open(".")

    if err != nil {
        return err
    }

    if mirrorXattrs {
        err = writeOS2Status(f, state.RootStatus)
    }

    f.Close()

    if err != nil {
        return err
    }

    modified := make(map[string]time.Time)
    ids := make(map[string]string)

    for name := range entries {
        rel := strings.TrimSuffix(name, "/")
        key := drivequota.PathKey(name)
        raw, ok := state.Status[key]

        if !ok {
            return fmt.Errorf("native C changed while saving metadata: %q", name)
        }

        info, err := safeEntry(root, rel)

        if err != nil {
            return err
        }

        f, err := root.Open(rel)

        if err != nil {
            return err
        }

        opened, err := f.Stat()

        if err != nil || !os.SameFile(info, opened) {
            f.Close()

            return fmt.Errorf("C entry changed before metadata save: %q", name)
        }

        if mirrorXattrs {
            err = writeOS2Status(f, raw)
        }

        ids[key] = hostFileIdentity(f, opened)

        f.Close()

        if err != nil {
            return err
        }

        if !info.IsDir() {
            modified[key] = info.ModTime()
        }
    }

    state.Modified = modified
    state.FileIDs = ids

    return nil
}

// restoreNative reloads real user-visible files and retained OS/2 metadata,
// refusing to discard any exceptional recovery journal. Checkpoint completed
// recovery on ordinary launches. Migration saves through SQLite instead.
func (p *Profile) restoreNative(d *pm.Drive, checkpoint bool) error {
    root, identity, err := p.nativeRoot()

    if err != nil {
        return err
    }

    defer root.Close()

    id, err := directoryID(root, identity)

    if err != nil {
        return err
    }

    native := p.state.Native

    if native.DirectoryID != id && (native.DirectoryID != "" || native.Pending != nil) {
        return fmt.Errorf("C drive directory changed, saved files and recovery retained")
    }

    native.DirectoryID = id
    p.nativeIdentity = identity

    if native.Pending != nil {
        if err = p.flushNative(checkpoint); err != nil {
            return err
        }
    }

    sources := make(fileGuards)
    entries, err := p.snapshotNativeFiles(root, sources)

    if err != nil {
        return err
    }

    status, rootStatus, modified, err := readNativeMetadata(root, entries, p.state.Native)

    if err != nil {
        return err
    }

    if err = d.RestoreWorkspaceFiles(entries, status, rootStatus); err != nil {
        return err
    }

    //preserve EAs when importing the actual host modification time
    for name, stamp := range modified {
        if previous, exists := p.state.Native.Modified[name]; !exists || !previous.Equal(stamp) {
            d.SetModified("C:\\" + strings.ReplaceAll(name, "/", "\\"), stamp)
        }
    }

    p.nativeBaseline = entries
    native.sources = sources

    return nil
}

// prepareNative records a recoverable intent before any actual C file is
// modified. Normal saved state omits the pending byte maps.
func (p *Profile) prepareNative(image pm.VolumeImage) error {
    if p.state.Native == nil {
        if err := p.root.Mkdir(nativeDriveDirectory, privateDirectory); err != nil {
            return fmt.Errorf("cannot create C drive without overwriting existing files: %w", err)
        }

        root, identity, err := p.nativeRoot()

        if err != nil {
            return err
        }

        id, err := directoryID(root, identity)

        root.Close()

        if err != nil {
            return err
        }

        p.nativeIdentity = identity
        p.nativeBaseline = make(map[string][]byte)
        p.state.Native = &nativeDriveState{DirectoryID: id}
    }

    if p.nativeIdentity == nil {
        return fmt.Errorf("C drive must be restored before saving")
    }

    if p.state.Native.Pending == nil && p.state.Native.FileIDs != nil &&
        sameTree(p.nativeBaseline, image.Entries) &&
        maps.EqualFunc(p.state.Native.Status, image.Status, bytes.Equal) &&
        bytes.Equal(p.state.Native.RootStatus, image.RootStatus) {
        //leave concurrent Finder edits for the next launch when the guest has no changes
        return nil
    }

    p.state.Native.Status = image.Status
    p.state.Native.RootStatus = image.RootStatus
    p.state.Native.Pending = &Pending{
        Base:    p.nativeBaseline,
        Desired: image.Entries,
        Guards:  p.state.Native.sources,
    }

    return nil
}

// flushNative uses the same conflict-checked, confined sync engine as RW
// mappings. When checkpoint is false, the original recovery record stays
// authoritative until migration has saved and verified the new database.
func (p *Profile) flushNative(checkpoint bool) error {
    native := p.state.Native

    if native == nil || native.Pending == nil {
        return nil
    }

    root, identity, err := p.nativeRoot()

    if err != nil {
        return err
    }

    defer root.Close()

    id, err := directoryID(root, identity)

    if err != nil || id != native.DirectoryID || p.nativeIdentity == nil ||
        !os.SameFile(p.nativeIdentity, identity) {
        return fmt.Errorf("C drive directory changed")
    }

    if err = syncRoot(root, native.Pending, p.snapshotNativeFiles); err != nil {
        return fmt.Errorf("C drive conflict: guest changes retained for recovery: %w", err)
    }

    current, err := p.root.Lstat(nativeDriveDirectory)

    if err != nil || !current.IsDir() || !os.SameFile(identity, current) {
        return fmt.Errorf("C drive directory changed during save")
    }

    sources := make(fileGuards)
    actual, err := p.snapshotNativeFiles(root, sources)

    if err != nil || !sameTree(actual, native.Pending.Desired) {
        return fmt.Errorf("C drive changed during save; recovery retained")
    }

    if err = writeNativeMetadata(root, native, p.state.Version == nativeJSONVersion); err != nil {
        return err
    }

    if p.state.Version == nativeJSONVersion {
        //legacy metadata writes change the file attributes after content verification
        sources = make(fileGuards)
        actual, err = p.snapshotNativeFiles(root, sources)

        if err != nil || !sameTree(actual, native.Pending.Desired) {
            return fmt.Errorf("C drive changed during legacy metadata update")
        }
    }

    p.nativeBaseline = native.Pending.Desired
    native.sources = sources
    native.Pending = nil

    if checkpoint {
        return p.save()
    }

    return nil
}

// createLegacyBackup writes a new compressed backup without replacing any file.
// A pending native save can fail after the backup succeeds. On retry the
// caller must still verify the existing regular file against the source.
func (p *Profile) createLegacyBackup(raw []byte, retry bool) error {
    //the backup can contain private guest documents
    backup, err := p.root.OpenFile(legacyBackupFile, os.O_WRONLY | os.O_CREATE | os.O_EXCL, privateFile)

    if os.IsExist(err) && retry {
        info, err := p.root.Lstat(legacyBackupFile)

        if err != nil || !info.Mode().IsRegular() {
            return fmt.Errorf("legacy backup must be a regular file")
        }

        return nil
    }

    if err != nil {
        return fmt.Errorf("legacy backup already exists or cannot be created: %w", err)
    }

    archive := gzip.NewWriter(backup)

    if _, err = archive.Write(raw); err == nil {
        err = archive.Close()
    } else {
        archive.Close()
    }

    if err == nil {
        err = backup.Sync()
    }

    if closeErr := backup.Close(); err == nil {
        err = closeErr
    }

    return err
}

// legacySource checks that the regular legacy file still contains the
// exact bytes read when this profile was opened. Repeat before removal so
// an external edit during conversion stays available alongside the database.
func (p *Profile) legacySource() ([]byte, error) {
    info, err := p.root.Lstat(profileFile)

    if err != nil || !info.Mode().IsRegular() || info.Size() > maxProfileBytes {
        return nil, fmt.Errorf("legacy workspace is missing or invalid")
    }

    source, err := p.root.Open(profileFile)

    if err != nil {
        return nil, err
    }

    defer source.Close()

    opened, err := source.Stat()

    if err != nil || !os.SameFile(info, opened) {
        return nil, fmt.Errorf("legacy workspace replaced during migration")
    }

    raw, err := io.ReadAll(io.LimitReader(source, maxProfileBytes + 1))

    if err != nil || len(raw) > maxProfileBytes || sha256.Sum256(raw) != p.legacyDigest {
        return nil, fmt.Errorf("legacy workspace changed since opening, migration stopped")
    }

    return raw, nil
}

// MigrateNative converts a legacy image or native-JSON review profile only
// after explicit host selection. The byte-exact old JSON is archived as a
// compressed recovery backup. The active metadata becomes SQLite.
// A pending native save may replay only after verifying the original backup.
func (p *Profile) MigrateNative() error {
    if p.state.Version == profileVersion {
        return nil
    }

    if !p.NeedsNativeMigration() {
        return fmt.Errorf("no saved legacy workspace to migrate")
    }

    prior := p.state
    pending := prior.Native != nil && prior.Native.Pending != nil
    d := pm.NewDrive()

    if !pending {
        if err := p.Restore(d); err != nil {
            return err
        }
    }

    raw, err := p.legacySource()

    if err != nil {
        return err
    }

    if err := p.createLegacyBackup(raw, pending); err != nil {
        return err
    }

    //verify the exact legacy bytes before changing the active workspace format
    check, err := p.root.Open(legacyBackupFile)

    if err != nil {
        return err
    }

    reader, err := gzip.NewReader(check)

    if err != nil {
        check.Close()

        return err
    }

    restored, err := io.ReadAll(io.LimitReader(reader, maxProfileBytes + 1))

    reader.Close()
    check.Close()

    if err != nil || !bytes.Equal(restored, raw) {
        return fmt.Errorf("legacy backup verification failed")
    }

    //publish the backup before recovery can replace files on C:
    if err := syncDirectory(p.root, "."); err != nil {
        return err
    }

    if pending {
        if err := p.restoreNative(d, false); err != nil {
            return err
        }
    }

    image, err := d.SnapshotVolume("C")

    if err != nil {
        return err
    }

    p.state.Version, p.state.Drive = profileVersion, nil

    if err = p.prepareNative(image); err != nil {
        p.state = prior

        return err
    }

    if err = p.save(); err != nil {
        return err
    }

    if err = p.flushNative(true); err != nil {
        return err
    }

    //reopen SQLite and C: to verify file bytes, packed EAs and mount metadata
    //before removing the active legacy image
    if err = p.verifyMigration(image, prior); err != nil {
        return err
    }

    if _, err := p.legacySource(); err != nil {
        return err
    }

    return p.root.Remove(profileFile)
}

// NeedsNativeMigration reports whether the selected host profile must
// explicitly convert its older JSON storage before normal SQLite use.
func (p *Profile) NeedsNativeMigration() bool {
    return p.state.Version == legacyProfileVersion && p.state.Drive != nil ||
        p.state.Version == nativeJSONVersion && p.state.Native != nil
}

// verifyMigration compares the independently reopened database and actual
// files against the validated original image before removing active JSON.
func (p *Profile) verifyMigration(original pm.VolumeImage, prior state) error {
    if err := p.database.Close(); err != nil {
        return err
    }

    p.database = nil

    if err := p.readDatabase(prior.Application, false); err != nil {
        return err
    }

    var integrity string

    if err := p.database.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
        return fmt.Errorf("workspace database integrity check failed")
    }

    native := p.state.Native

    if native == nil || native.Pending != nil ||
        !maps.EqualFunc(native.Status, original.Status, bytes.Equal) ||
        !bytes.Equal(native.RootStatus, original.RootStatus) {
        return fmt.Errorf("migrated C: metadata differs from original")
    }

    root, _, err := p.nativeRoot()

    if err != nil {
        return err
    }

    defer root.Close()

    var views hostfile.Scope

    defer views.Close()

    actual, err := nativeSnapshot(root, &views)

    if err != nil || !sameTree(actual, original.Entries) {
        return fmt.Errorf("migrated C: file contents differ from original")
    }

    if len(p.state.Mounts) != len(prior.Mounts) {
        return fmt.Errorf("migrated drive mappings differ")
    }

    for letter, old := range prior.Mounts {
        next, found := p.state.Mounts[letter]

        if !found || old.Folder != next.Folder || old.ReadWrite != next.ReadWrite ||
            !maps.EqualFunc(old.Metadata, next.Metadata, bytes.Equal) ||
            !bytes.Equal(old.RootStatus, next.RootStatus) ||
            (old.Pending == nil) != (next.Pending == nil) {
            return fmt.Errorf("migrated mount metadata differs: %s", letter)
        }

        if old.Pending != nil && (!sameTree(old.Pending.Base, next.Pending.Base) ||
            !sameTree(old.Pending.Desired, next.Pending.Desired)) {
            return fmt.Errorf("migrated pending mount changes differ: %s", letter)
        }
    }

    return nil
}
