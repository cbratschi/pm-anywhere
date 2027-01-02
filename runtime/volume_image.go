package pm

import (
    "fmt"
    "maps"
    "slices"
    "strings"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
)

// VolumeImage is a private, host-serializable guest filesystem snapshot.
// Entries are slash-separated relative paths (directories end in slash).
// Status contains the packed guest timestamps, flags and EAs for those
// entries. It contains neither host paths nor open guest handles.
type VolumeImage struct {
    Entries    map[string][]byte `json:"entries"`
    Status     map[string][]byte `json:"status"`
    RootStatus []byte            `json:"rootStatus,omitempty"`
}

// SnapshotVolume copies one mounted virtual drive without exporting any
// backing storage or OS/2 handles. Only the host launcher can persist it.
func (d *Drive) SnapshotVolume(letter string) (VolumeImage, error) {
    return d.SnapshotVolumeIn(letter, nil)
}

// SnapshotVolumeIn captures a volume for native writeback. A non-nil
// scope keeps large immutable snapshots off the Go heap until it closes.
func (d *Drive) SnapshotVolumeIn(letter string, views *hostfile.Scope) (VolumeImage, error) {
    if len(letter) != 1 || !strings.Contains(d.Letters(), letter) {
        return VolumeImage{}, fmt.Errorf("virtual volume %q is unavailable", letter)
    }

    root := letter + ":\\"
    image := VolumeImage{Entries: make(map[string][]byte), Status: make(map[string][]byte), RootStatus: d.sessionStatus(root)}

    for name := range d.dirs {
        if name != root && strings.HasPrefix(name, root) {
            rel := strings.ReplaceAll(strings.TrimPrefix(name, root), "\\", "/") + "/"
            image.Entries[rel] = nil
            image.Status[rel] = d.sessionStatus(name)
        }
    }

    for name, data := range d.files {
        if strings.HasPrefix(name, root) {
            rel := strings.ReplaceAll(strings.TrimPrefix(name, root), "\\", "/")

            if d.large[name] != nil {
                var err error

                if views != nil {
                    data, err = d.fileView(name, views)
                } else {
                    data, err = d.CopyVolumeFile(name)
                }

                if err != nil {
                    return VolumeImage{}, err
                }

                image.Entries[rel] = data
            } else {
                image.Entries[rel] = slices.Clone(data)
            }

            image.Status[rel] = d.sessionStatus(name)
        }
    }

    for name := range image.Entries {
        if _, err := volumeName(strings.TrimSuffix(name, "/"), maxRelativePathUnits); err != nil {
            return VolumeImage{}, err
        }
    }

    return image, nil
}

// restoreImageStatus validates the original FILESTATUS and EA record before
// adding metadata to a temporary drive. Directories cannot become files.
func (d *Drive) restoreImageStatus(key string, status []byte) error {
    if len(status) < sessionEA || len(status) > SessionStatusLimit {
        return fmt.Errorf("invalid volume image status for %q", key)
    }

    entry := fileMetadata{
        created:    int(le.Uint32(status[statusCreated:])),
        accessed:   int(le.Uint32(status[statusAccessed:])),
        written:    int(le.Uint32(status[statusWritten:])),
        attributes: int(le.Uint32(status[sessionAttributes:])),
    }
    ea := status[sessionEA:]
    _, invalid := unpackAttributes(ea, false)

    if invalid != eaValid || entry.attributes &^ (fileMutable | fileDirectory) != 0 ||
        (entry.attributes & fileDirectory != 0) != d.dirs[key] ||
        !validFileStamp(entry.created) || !validFileStamp(entry.accessed) || !validFileStamp(entry.written) {
        return fmt.Errorf("invalid volume image metadata for %q", key)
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

// RestoreWorkspace replaces only the private C: tree before the guest starts.
// Reject live or borrowed volumes. Validate the full candidate first,
// preserving the original drive on error.
// The original program and DLLs must be loaded from trusted host inputs;
// this method restores files, not executable CPU mappings.
func (d *Drive) RestoreWorkspace(image VolumeImage) error {
    if d.desktop != nil || d.borrowed || d.Letters() != "C" || len(d.handles) != 0 || d.scratch != 0 {
        return fmt.Errorf("restore a workspace before mounting drives or running a guest")
    }

    candidate := d.workspaceCandidate()

    defer candidate.Close()

    const root = "C:\\"

    if len(image.Entries) != len(image.Status) {
        return fmt.Errorf("incomplete workspace metadata")
    }

    if err := candidate.installTree(root, image.Entries, fileArchived); err != nil {
        return err
    }

    // The input may not use aliases or infer unlisted directory entries.
    if len(candidate.files) + len(candidate.dirs) - 1 != len(image.Entries) {
        return fmt.Errorf("workspace must enumerate every directory and file")
    }

    if err := candidate.restoreImageStatus(root, image.RootStatus); err != nil {
        return err
    }

    for name, status := range image.Status {
        rel := strings.TrimSuffix(name, "/")
        key := root + strings.ReplaceAll(rel, "/", "\\")

        data, listed := image.Entries[name]

        if !listed || key != drivequota.PathKey(key) ||
            strings.HasSuffix(name, "/") != candidate.dirs[key] ||
            candidate.dirs[key] && len(data) != 0 {
            return fmt.Errorf("invalid workspace entry %q", name)
        }

        if _, ok := candidate.files[key]; !ok && !candidate.dirs[key] {
            return fmt.Errorf("missing workspace entry %q", name)
        }

        if err := candidate.restoreImageStatus(key, status); err != nil {
            return err
        }
    }

    d.installWorkspace(candidate)

    return nil
}

// workspaceCandidate preserves the selected host volume and filesystem
// settings when validating an isolated replacement for the whole drive.
func (d *Drive) workspaceCandidate() *Drive {
    candidate := NewDrive()
    candidate.limit = d.limit
    candidate.filesystem = d.filesystem
    candidate.space = d.space

    delete(candidate.dirs, "C:\\")
    delete(candidate.metadata, "C:\\")

    return candidate
}

// installWorkspace transfers validated contents, including ownership of
// temporary files, and resets a working directory removed by the restore.
func (d *Drive) installWorkspace(candidate *Drive) {
    d.Close()

    d.files, d.dirs, d.metadata, d.ea = candidate.files, candidate.dirs, candidate.metadata, candidate.ea
    d.large = candidate.large
    candidate.large = nil

    if !d.dirs[canonical('C', d.cwd['C'])] {
        delete(d.cwd, 'C')
    }
}

// RestoreVolumeStatus applies persisted OS/2 metadata to existing entries
// on an explicitly writable mounted snapshot. Missing paths are ignored:
// an external rename cannot silently attach another file's EAs. Validate
// all matching records before replacing the current metadata.
func (d *Drive) RestoreVolumeStatus(letter string, status map[string][]byte, rootStatus []byte) error {
    if !d.Writable(letter) || letter == "C" {
        return fmt.Errorf("metadata applies only to an explicitly writable mounted volume")
    }

    candidate := *d
    candidate.metadata = maps.Clone(d.metadata)
    candidate.ea = maps.Clone(d.ea)
    root := letter + ":\\"

    if len(rootStatus) != 0 {
        if err := candidate.restoreImageStatus(root, rootStatus); err != nil {
            return err
        }
    }

    for rel, record := range status {
        name := strings.TrimSuffix(rel, "/")

        if !validTreePath(name) || name != drivequota.PathKey(name) {
            return fmt.Errorf("invalid mounted metadata path %q", rel)
        }

        key := root + strings.ReplaceAll(name, "/", "\\")

        if _, exists := candidate.files[key]; !exists && !candidate.dirs[key] {
            continue
        }

        if candidate.dirs[key] != strings.HasSuffix(rel, "/") {
            continue
        } // The host replaced a file with a directory or vice versa.

        if err := candidate.restoreImageStatus(key, record); err != nil {
            return err
        }
    }

    //a folder may be mounted while other programs are browsing the same drive
    for view := range d.processViews() {
        view.metadata, view.ea = candidate.metadata, candidate.ea
    }

    return nil
}

// RestoreWorkspaceFiles reconstructs an idle C: from a host-owned filesystem tree.
// Persisted packed status is applied only to matching entries. New host
// files receive regular guest metadata; the caller supplies no host paths.
func (d *Drive) RestoreWorkspaceFiles(entries map[string][]byte, status map[string][]byte, rootStatus []byte) error {
    if d.desktop != nil || d.borrowed || d.Letters() != "C" || len(d.handles) != 0 || d.scratch != 0 {
        return fmt.Errorf("restore a workspace before mounting drives or running a guest")
    }

    const root = "C:\\"

    candidate := d.workspaceCandidate()

    defer candidate.Close()

    if err := candidate.installTree(root, entries, fileArchived); err != nil {
        return err
    }

    if len(rootStatus) != 0 {
        if err := candidate.restoreImageStatus(root, rootStatus); err != nil {
            return err
        }
    }

    for name, record := range status {
        rel := strings.TrimSuffix(name, "/")
        key := root + strings.ReplaceAll(rel, "/", "\\")

        if rel == "" || name != drivequota.PathKey(name) || !validTreePath(rel) ||
            strings.HasSuffix(name, "/") != candidate.dirs[key] {
            continue
        }

        if _, file := candidate.files[key]; !file && !candidate.dirs[key] {
            continue
        }

        if err := candidate.restoreImageStatus(key, record); err != nil {
            return err
        }
    }

    d.installWorkspace(candidate)

    return nil
}

// SplitWorkspaceStatus separates the fixed packed OS/2 file status from
// its raw FEA2 list for storage in independent database BLOB columns.
func SplitWorkspaceStatus(record []byte) (header, eas []byte, err error) {
    if len(record) < sessionEA || len(record) > sessionEA + eaListLimit {
        return nil, nil, fmt.Errorf("invalid saved OS/2 status length")
    }

    return record[:sessionEA], record[sessionEA:], nil
}
