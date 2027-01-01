// Package workspace owns optional native private filesystem profiles.
// Guest-visible drive snapshots never contain host paths.
package workspace

import (
    "bytes"
    "crypto/sha256"
    "database/sql"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "slices"
    "sort"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
    pm "pmanywhere/runtime"
)

// Workspace versions identify the storage layout. Only the legacy formats
// use profileFile and the corresponding JSON read limit.
const (
    legacyProfileVersion = 1 // Original JSON image format.
    nativeJSONVersion    = 2 // Former native directory and JSON metadata format.
    profileVersion       = 3 // Real C files and a binary SQLite metadata database.
    profileFile          = "workspace.json"
    profileLock          = "workspace.lock"
    maxProfileBytes      = 16 * drivequota.FileBytes // Bounded JSON, including base64 data, EAs and pending mount recovery.
)

// Workspace storage and staged guest writes use owner-only access on
// creation. A replacement receives the original file's verified mode.
const (
    privateFile      = 0600 // Only the staging owner can open new payloads.
    privateDirectory = 0700 // Hide the final mode until the rename.
)

// Mount describes one explicitly selected host folder. Access is read-only
// unless the owner explicitly enables ReadWrite for this mapping.
type Mount struct {
    Folder      string            `json:"folder"`
    DirectoryID string            `json:"directoryID,omitempty"` // Identity of the folder selected by the user.
    ReadWrite   bool              `json:"readWrite,omitempty"`
    Pending     *Pending          `json:"pending,omitempty"`
    Metadata    map[string][]byte `json:"metadata,omitempty"` // Private per-path FEA2 lists and guest status.
    RootStatus  []byte            `json:"rootStatus,omitempty"`
    sources     fileGuards        // Opened entries in this session's writable snapshot.
}

// Pending preserves both the original host copy and the guest's intended
// tree before any write-back, so a conflict never loses guest changes.
type Pending struct {
    Base     map[string][]byte `json:"base"`
    Desired  map[string][]byte `json:"desired"`
    Guards   fileGuards        `json:"guards,omitempty"` // Opaque hex proofs for the old text journal. SQLite uses file_guard.
    verified bool              // Both journal trees were verified against the saved transaction.
}

// state is the versioned on-disk representation of one application profile.
type state struct {
    Version     int               `json:"version"`
    Application string            `json:"application"`
    Drive       *pm.VolumeImage   `json:"drive,omitempty"`
    Native      *nativeDriveState `json:"native,omitempty"`
    Mounts      map[string]Mount  `json:"mounts"`
}

// Profile holds an exclusive host lock for one private drive across a launch.
type Profile struct {
    views          hostfile.Scope // Private immutable baselines and pending writeback copies.
    dir            string
    root           *os.Root
    lock           *os.File
    state          state
    database       *sql.DB
    recovery       map[string]string
    legacyDigest   [32]byte
    baseline       map[string]map[string][]byte
    nativeBaseline map[string][]byte
    nativeIdentity os.FileInfo
    identity       map[string]os.FileInfo // Host directory identity for the current launch.
}

// Open creates or opens a user-selected profile directory. A different
// application's state cannot be overwritten, nor can a competing process.
func Open(dir, application string) (p *Profile, err error) {
    if dir == "" || application == "" {
        return nil, fmt.Errorf("workspace directory and application required")
    }

    return openProfile(dir, application, false)
}

// OpenSaved opens only a previously initialized profile, under the same
// exclusive lock as the guest. The application identity remains unchanged.
func OpenSaved(dir string) (*Profile, error) {
    return openProfile(dir, "", true)
}

// OpenPrepared opens a new launcher-selected profile for configuring mounts
// even before the original application has been loaded. Its real identity
// will be bound by the first ordinary guest launch.
func OpenPrepared(dir string) (*Profile, error) {
    if dir == "" {
        return nil, fmt.Errorf("workspace directory required")
    }

    if ProfileExists(dir) {
        return OpenSaved(dir)
    }

    return openProfile(dir, "", false)
}

// Prepared reports that no original guest identity or saved C drive exists.
func (p *Profile) Prepared() bool {
    return p.state.Application == "" && p.state.Native == nil && p.state.Drive == nil
}

// openProfile opens and validates saved state under an exclusive lock.
// It refuses competing storage formats before opening either set of files.
func openProfile(dir, application string, existing bool) (p *Profile, err error) {
    abs, err := filepath.Abs(dir)

    if err != nil {
        return nil, err
    }

    if !existing {
        err = os.MkdirAll(abs, privateDirectory)
    }

    if err != nil {
        return nil, err
    }

    root, err := os.OpenRoot(abs)

    if err != nil {
        return nil, err
    }

    p = &Profile{
        dir:  abs,
        root: root,
        state: state{
            Version:     profileVersion,
            Application: application,
            Mounts:      make(map[string]Mount),
        },
        baseline: make(map[string]map[string][]byte),
        identity: make(map[string]os.FileInfo),
    }

    defer func() {
        if err != nil {
            p.Close()

            p = nil
        }
    }()

    if info, e := root.Lstat(profileLock); e == nil && !info.Mode().IsRegular() {
        return p, fmt.Errorf("workspace lock must be a regular file")
    } else if e != nil && !os.IsNotExist(e) {
        return p, e
    }

    p.lock, err = root.OpenFile(profileLock, os.O_CREATE | os.O_RDWR, privateFile)

    if err != nil {
        return p, err
    }

    if err = lockFile(p.lock); err != nil {
        return p, fmt.Errorf("workspace already in use: %w", err)
    }

    if info, e := root.Lstat(databaseFile); e == nil {
        if !info.Mode().IsRegular() {
            return p, fmt.Errorf("invalid workspace database")
        }

        //a legacy launcher can create a second save after migration
        if _, e := root.Lstat(profileFile); e == nil {
            return p, fmt.Errorf(
                "workspace contains both %s and %s. Back up the closed profile and read \"Save and recover changes\" in the user guide",
                databaseFile,
                profileFile,
            )
        } else if !os.IsNotExist(e) {
            return p, e
        }

        if err = p.readDatabase(application, existing); err != nil {
            return p, err
        }

        return p, nil
    } else if !os.IsNotExist(e) {
        return p, e
    }

    info, e := root.Lstat(profileFile)

    if os.IsNotExist(e) && !existing {
        return p, nil
    }

    if e != nil {
        return p, e
    }

    if !info.Mode().IsRegular() || info.Size() > maxProfileBytes {
        return p, fmt.Errorf("invalid workspace file")
    }

    f, e := root.Open(profileFile)

    if e != nil {
        return p, e
    }

    defer f.Close()

    raw, e := io.ReadAll(io.LimitReader(f, maxProfileBytes + 1))

    if e != nil {
        return p, e
    }

    if len(raw) > maxProfileBytes {
        return p, fmt.Errorf("workspace file exceeds limit")
    }

    var loaded state

    if e = json.Unmarshal(raw, &loaded); e != nil {
        return p, e
    }

    if (loaded.Version != nativeJSONVersion && loaded.Version != legacyProfileVersion) ||
        loaded.Application == "" || (!existing && loaded.Application != application) ||
        loaded.Mounts == nil {
        return p, fmt.Errorf("workspace belongs to a different application or format")
    }

    for letter, m := range loaded.Mounts {
        if !validLetter(letter) || !filepath.IsAbs(m.Folder) || m.Pending != nil && !m.ReadWrite {
            return p, fmt.Errorf("invalid saved mount %q", letter)
        }
    }

    if loaded.Version == nativeJSONVersion && loaded.Drive != nil ||
        loaded.Version == legacyProfileVersion && loaded.Native != nil {
        return p, fmt.Errorf("invalid workspace storage format")
    }

    p.state = loaded
    p.legacyDigest = sha256.Sum256(raw)

    return p, nil
}

// Close releases the profile lock; caller decides whether to checkpoint.
func (p *Profile) Close() {
    p.views.Close()

    if p.database != nil {
        p.database.Close()

        p.database = nil
    }

    if p.lock != nil {
        p.lock.Close()

        p.lock = nil
    }

    if p.root != nil {
        p.root.Close()

        p.root = nil
    }
}

// Restore restores C: only, before any host drive mapping.
func (p *Profile) Restore(d *pm.Drive) error {
    if err := d.SetVolumeDirectory("C", p.dir); err != nil {
        return err
    }

    if p.state.Native != nil {
        return p.restoreNative(d, true)
    }

    if p.state.Drive == nil {
        return nil
    }

    return d.RestoreWorkspace(*p.state.Drive)
}

// Existing reports whether the profile contains saved guest files.
func (p *Profile) Existing() bool { return p.state.Drive != nil || p.state.Native != nil }

// validLetter accepts only the supported upper-case external drive letters.
func validLetter(letter string) bool { return len(letter) == 1 && letter[0] >= 'D' && letter[0] <= 'Z' }

// MountFolder installs an explicitly chosen folder and remembers permission.
// A pre-existing unresolved RW delta must be recovered before relinking.
func (p *Profile) MountFolder(d *pm.Drive, letter, folder string, rw bool) error {
    if !validLetter(letter) {
        return fmt.Errorf("invalid mount letter")
    }

    if p.state.Mounts[letter].Pending != nil {
        return fmt.Errorf("mount %s: has unsynchronized guest changes", letter)
    }

    defer p.releaseSnapshots()

    mount, data, identity, err := p.selectMount(folder, rw)

    if err != nil {
        return err
    }

    if err = d.MountFolderSnapshot(letter, mount.Folder, data, rw); err != nil {
        return err
    }

    saved := p.state.Mounts[letter]

    if saved.DirectoryID == mount.DirectoryID {
        mount.Metadata, mount.RootStatus = saved.Metadata, saved.RootStatus

        if rw {
            if err = d.RestoreVolumeStatus(letter, mount.Metadata, mount.RootStatus); err != nil {
                return err
            }
        }
    }

    p.state.Mounts[letter] = mount

    if rw {
        p.baseline[letter] = data
        p.identity[letter] = identity
    }

    return p.Checkpoint(d, false)
}

// RestoreMounts reads a fresh host snapshot for each remembered mapping.
// Missing or conflicted folders remain explicitly unresolved; no silent
// remapping occurs. Pending RW changes remain recoverable in the profile.
func (p *Profile) RestoreMounts(d *pm.Drive, skip ...string) []error {
    defer p.releaseSnapshots()

    letters := make([]string, 0, len(p.state.Mounts))

    for letter := range p.state.Mounts {
        letters = append(letters, letter)
    }

    sort.Strings(letters)

    var failed []error

    for _, letter := range letters {
        if slices.Contains(skip, letter) {
            continue
        }

        mount := p.state.Mounts[letter]
        data, identity, err := p.snapshotMount(&mount, false)

        if err == nil && mount.Pending != nil {
            // A prior failed sync stays in the virtual copy until explicitly
            // committed. Never replace its desired bytes with host contents.
            if mount.Pending.accepts(data, mount.sources) {
                p.baseline[letter] = data
            } else {
                failed = append(failed, fmt.Errorf("mount %s: host changed; pending guest changes retained", letter))

                p.baseline[letter] = mount.Pending.Base
                mount.sources = mount.Pending.Guards
            }

            data = mount.Pending.Desired
        } else if err == nil && mount.ReadWrite {
            p.baseline[letter] = data
        }

        if err == nil {
            if mount.ReadWrite {
                p.identity[letter] = identity
                p.state.Mounts[letter] = mount
            }

            err = d.MountFolderSnapshot(letter, mount.Folder, data, mount.ReadWrite)

            if err == nil && mount.ReadWrite {
                err = d.RestoreVolumeStatus(letter, mount.Metadata, mount.RootStatus)
            }
        }

        if err != nil {
            failed = append(failed, fmt.Errorf("mount %s: unresolved (%w); select its folder again to relink", letter, err))
        }
    }

    return failed
}

// Checkpoint atomically stores C: and all current RW changes. On a clean
// exit the caller also requests guarded host synchronization. A failure
// leaves the intended guest bytes in the profile for later recovery.
func (p *Profile) Checkpoint(d *pm.Drive, syncMounts bool) error {
    defer p.releaseSnapshots()

    image, err := d.SnapshotVolumeIn("C", &p.views)

    if err != nil {
        return err
    }

    if p.state.Version == legacyProfileVersion {
        p.state.Drive = &image
    } else if err = p.prepareNative(image); err != nil {
        return err
    }

    for letter, mount := range p.state.Mounts {
        if !mount.ReadWrite || !d.Writable(letter) {
            continue
        }

        if p.identity[letter] == nil || p.baseline[letter] == nil || mount.DirectoryID == "" {
            return fmt.Errorf("mount %s requires a verified folder before saving", letter)
        }

        volume, e := d.SnapshotVolumeIn(letter, &p.views)

        if e != nil {
            return e
        }

        mount.Metadata, mount.RootStatus = volume.Status, volume.RootStatus
        base := p.baseline[letter]

        if sameTree(base, volume.Entries) {
            mount.Pending = nil
        } else {
            mount.Pending = &Pending{Base: base, Desired: volume.Entries, Guards: mount.sources}
        }

        p.state.Mounts[letter] = mount
    }

    if err = p.save(); err != nil {
        return err
    }

    if p.state.Native != nil {
        if err = p.flushNative(true); err != nil {
            return err
        }
    }

    if !syncMounts {
        return nil
    }

    var failures []error

    for letter, mount := range p.state.Mounts {
        if mount.Pending == nil || !d.Writable(letter) {
            continue
        }

        if e := syncMount(mount, p.identity[letter]); e != nil {
            failures = append(failures, fmt.Errorf("mount %s: guest changes retained in workspace: %w", letter, e))

            continue
        }

        actual, _, e := p.snapshotMount(&mount, false)

        if e != nil || !sameTree(actual, mount.Pending.Desired) {
            failures = append(failures, fmt.Errorf("mount %s changed during save, recovery retained", letter))

            continue
        }

        //Use the committed guest bytes as the baseline. An external edit
        //immediately after syncing must still conflict at the next sync.
        p.baseline[letter] = mount.Pending.Desired
        mount.Pending = nil

        p.state.Mounts[letter] = mount
    }

    if err = p.save(); err != nil {
        failures = append(failures, err)
    }

    return errors.Join(failures...)
}

// releaseSnapshots keeps only bytes reachable from a current baseline
// or recovery record. Call after the last temporary comparison is complete.
func (p *Profile) releaseSnapshots() {
    tables := []map[string][]byte{p.nativeBaseline}

    if p.state.Drive != nil {
        tables = append(tables, p.state.Drive.Entries)
    }

    if native := p.state.Native; native != nil && native.Pending != nil {
        tables = append(tables, native.Pending.Base, native.Pending.Desired)
    }

    for letter, mount := range p.state.Mounts {
        tables = append(tables, p.baseline[letter])

        if mount.Pending != nil {
            tables = append(tables, mount.Pending.Base, mount.Pending.Desired)
        }
    }

    p.views.Retain(tables...)
}

// canonicalTree converts source spelling to guest OS/2 names without
// collapsing case-distinct host entries. The virtual drive already rejects
// those aliases on mount.
func canonicalTree(input map[string][]byte) map[string][]byte {
    result := make(map[string][]byte, len(input))

    for name, data := range input {
        result[drivequota.PathKey(name)] = data
    }

    return result
}

// sameTree compares file content and explicit directory entries.
func sameTree(a, b map[string][]byte) bool {
    if len(a) != len(b) {
        return false
    }

    a, b = canonicalTree(a), canonicalTree(b)

    for name, data := range a {
        other, ok := b[name]

        if !ok || !bytes.Equal(data, other) {
            return false
        }
    }

    return true
}

// save writes a new complete profile and atomically replaces the old one
// only after the bytes reach the filesystem. No host pathname is derived
// from a guest file name.
func (p *Profile) save() error {
    if p.state.Version == profileVersion {
        return p.saveDatabase()
    }

    raw, err := json.Marshal(p.state)

    if err != nil {
        return err
    }

    if len(raw) > maxProfileBytes {
        return fmt.Errorf("workspace exceeds profile limit")
    }

    f, err := os.CreateTemp(p.dir, ".workspace-")

    if err != nil {
        return err
    }

    name := filepath.Base(f.Name())

    defer p.root.Remove(name)

    if _, err = f.Write(raw); err == nil {
        err = f.Sync()
    }

    if closeErr := f.Close(); err == nil {
        err = closeErr
    }

    if err != nil {
        return err
    }

    if err = p.root.Rename(name, profileFile); err != nil {
        return err
    }

    // On supported hosts this flushes the directory entry as well.
    if folder, err := p.root.Open("."); err == nil {
        _ = folder.Sync()

        folder.Close()
    }

    p.legacyDigest = sha256.Sum256(raw)

    return nil
}
