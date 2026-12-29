// Package workspace owns optional native private filesystem profiles.
// Guest-visible drive snapshots never contain host paths.
package workspace

import (
    "bytes"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "slices"
    "sort"
    "strings"

    "pmanywhere/internal/drivequota"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

const (
    profileVersion  = 1 // Initial native workspace storage format.
    profileFile     = "workspace.json"
    profileLock     = "workspace.lock"
    maxProfileBytes = 16 * drivequota.FileBytes // Bounded JSON, including base64 data, EAs and pending mount recovery.
)

// Mount describes one explicitly selected host folder. ReadOnly is the
// safe zero value; writable copies are synchronized only by the owner.
type Mount struct {
    Folder     string            `json:"folder"`
    ReadWrite  bool              `json:"readWrite,omitempty"`
    Pending    *Pending          `json:"pending,omitempty"`
    Metadata   map[string][]byte `json:"metadata,omitempty"` // Private per-path FEA2 lists and guest status.
    RootStatus []byte            `json:"rootStatus,omitempty"`
}

// Pending preserves both the original host copy and the guest's intended
// tree before any write-back, so a conflict never loses guest changes.
type Pending struct {
    Base    map[string][]byte `json:"base"`
    Desired map[string][]byte `json:"desired"`
}

// state is the versioned on-disk representation of one application profile.
type state struct {
    Version     int              `json:"version"`
    Application string           `json:"application"`
    Drive       *pm.VolumeImage  `json:"drive,omitempty"`
    Mounts      map[string]Mount `json:"mounts"`
}

// Profile holds an exclusive host lock for one private drive across a launch.
type Profile struct {
    dir      string
    root     *os.Root
    lock     *os.File
    state    state
    baseline map[string]map[string][]byte
    identity map[string]os.FileInfo // Host directory identity for the current launch.
}

// Open creates or opens a user-selected profile directory. A different
// application's state cannot be overwritten, nor can a competing process.
func Open(dir, application string) (p *Profile, err error) {
    if dir == "" || application == "" {
        return nil, fmt.Errorf("workspace directory and application required")
    }

    abs, err := filepath.Abs(dir)

    if err != nil {
        return nil, err
    }

    if err = os.MkdirAll(abs, 0700); err != nil {
        return nil, err
    }

    root, err := os.OpenRoot(abs)

    if err != nil {
        return nil, err
    }

    p = &Profile{dir: abs, root: root, state: state{Version: profileVersion, Application: application, Mounts: make(map[string]Mount)}, baseline: make(map[string]map[string][]byte), identity: make(map[string]os.FileInfo)}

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

    p.lock, err = root.OpenFile(profileLock, os.O_CREATE | os.O_RDWR, 0600)

    if err != nil {
        return p, err
    }

    if err = lockFile(p.lock); err != nil {
        return p, fmt.Errorf("workspace already in use: %w", err)
    }

    info, e := root.Lstat(profileFile)

    if os.IsNotExist(e) {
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

    if loaded.Version != profileVersion || loaded.Application != application || loaded.Mounts == nil {
        return p, fmt.Errorf("workspace belongs to a different application or format")
    }

    for letter, m := range loaded.Mounts {
        if !validLetter(letter) || !filepath.IsAbs(m.Folder) || m.Pending != nil && !m.ReadWrite {
            return p, fmt.Errorf("invalid saved mount %q", letter)
        }
    }

    p.state = loaded

    return p, nil
}

// Close releases the profile lock; caller decides whether to checkpoint.
func (p *Profile) Close() {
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
    if p.state.Drive == nil {
        return nil
    }

    return d.RestoreWorkspace(*p.state.Drive)
}

// Existing reports whether the profile contains saved guest files.
func (p *Profile) Existing() bool { return p.state.Drive != nil }

// validLetter accepts only the supported upper-case external drive letters.
func validLetter(letter string) bool { return len(letter) == 1 && letter[0] >= 'D' && letter[0] <= 'Z' }

// snapshotFolder captures both the tree and the selected directory identity
// while the same confined host directory remains open.
func snapshotFolder(folder string) (map[string][]byte, os.FileInfo, error) {
    root, err := os.OpenRoot(folder)

    if err != nil {
        return nil, nil, err
    }

    defer root.Close()

    info, err := root.Stat(".")

    if err != nil {
        return nil, nil, err
    }

    entries, err := program.SnapshotRoot(root)

    return entries, info, err
}

// MountFolder installs an explicitly chosen folder and remembers permission.
// A pre-existing unresolved RW delta must be recovered before relinking.
func (p *Profile) MountFolder(d *pm.Drive, letter, folder string, rw bool) error {
    if !validLetter(letter) {
        return fmt.Errorf("invalid mount letter")
    }

    if p.state.Mounts[letter].Pending != nil {
        return fmt.Errorf("mount %s: has unsynchronized guest changes", letter)
    }

    abs, err := filepath.Abs(folder)

    if err != nil {
        return err
    }

    data, identity, err := snapshotFolder(abs)

    if err != nil {
        return err
    }

    if err = d.MountMode(letter, data, rw); err != nil {
        return err
    }

    saved := p.state.Mounts[letter]
    mount := Mount{Folder: abs, ReadWrite: rw}

    if saved.Folder == abs {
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
        data, identity, err := snapshotFolder(mount.Folder)

        if err == nil && mount.Pending != nil {
            // A prior failed sync stays in the virtual copy until explicitly
            // committed. Never replace its desired bytes with host contents.
            if !sameTree(data, mount.Pending.Base) && !sameTree(data, mount.Pending.Desired) {
                failed = append(failed, fmt.Errorf("mount %s: host changed; pending guest changes retained", letter))
            }

            data = mount.Pending.Desired
            p.baseline[letter] = mount.Pending.Base
        } else if err == nil && mount.ReadWrite {
            p.baseline[letter] = data
        }

        if err == nil {
            if mount.ReadWrite {
                p.identity[letter] = identity
            }

            err = d.MountMode(letter, data, mount.ReadWrite)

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
    image, err := d.SnapshotVolume("C")

    if err != nil {
        return err
    }

    p.state.Drive = &image

    for letter, mount := range p.state.Mounts {
        if !mount.ReadWrite || !d.Writable(letter) {
            continue
        }

        volume, e := d.SnapshotVolume(letter)

        if e != nil {
            return e
        }

        mount.Metadata, mount.RootStatus = volume.Status, volume.RootStatus
        base := p.baseline[letter]

        if sameTree(base, volume.Entries) {
            mount.Pending = nil
        } else {
            mount.Pending = &Pending{Base: base, Desired: volume.Entries}
        }

        p.state.Mounts[letter] = mount
    }

    if err = p.save(); err != nil {
        return err
    }

    if !syncMounts {
        return nil
    }

    var failures []error

    for letter, mount := range p.state.Mounts {
        if mount.Pending == nil || !d.Writable(letter) {
            continue
        }

        if e := syncTree(mount.Folder, mount.Pending, p.identity[letter]); e != nil {
            failures = append(failures, fmt.Errorf("mount %s: guest changes retained in workspace: %w", letter, e))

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

// canonicalTree converts source spelling to guest OS/2 names without
// collapsing case-distinct host entries. The virtual drive already rejects
// those aliases on mount.
func canonicalTree(input map[string][]byte) map[string][]byte {
    result := make(map[string][]byte, len(input))

    for name, data := range input {
        result[strings.ToUpper(name)] = data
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

    return nil
}
