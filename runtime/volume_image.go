package pm

import (
    "fmt"
    "maps"
    "slices"
    "strings"

    "pmanywhere/internal/drivequota"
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
            image.Entries[rel] = slices.Clone(data)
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
    if len(status) < sessionEA || len(status) > sessionEA + eaListLimit {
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
// Validate the full candidate first, preserving the original drive on error.
// The original program and DLLs must be loaded from trusted host inputs;
// this method restores files, not executable CPU mappings.
func (d *Drive) RestoreWorkspace(image VolumeImage) error {
    if d.Letters() != "C" || len(d.handles) != 0 || d.scratch != 0 {
        return fmt.Errorf("restore a workspace before mounting drives or running a guest")
    }

    candidate := NewDrive()

    const root = "C:\\"

    delete(candidate.dirs, root)
    delete(candidate.metadata, root)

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

    used := 0

    for name, data := range candidate.files {
        used += allocatedBytes(len(data))

        if used > fixedCapacity || !candidate.fits(name, len(data)) {
            return fmt.Errorf("workspace exceeds virtual drive capacity")
        }
    }

    if err := candidate.restoreImageStatus(root, image.RootStatus); err != nil {
        return err
    }

    for name, status := range image.Status {
        rel := strings.TrimSuffix(name, "/")
        key := root + strings.ReplaceAll(rel, "/", "\\")

        if _, ok := image.Entries[name]; !ok || key != drivequota.PathKey(key) ||
            (strings.HasSuffix(name, "/") != candidate.dirs[key]) {
            return fmt.Errorf("invalid workspace entry %q", name)
        }

        if _, ok := candidate.files[key]; !ok && !candidate.dirs[key] {
            return fmt.Errorf("missing workspace entry %q", name)
        }

        if err := candidate.restoreImageStatus(key, status); err != nil {
            return err
        }
    }

    d.files, d.dirs, d.metadata, d.ea = candidate.files, candidate.dirs, candidate.metadata, candidate.ea

    if !d.dirs[canonical('C', d.cwd['C'])] {
        delete(d.cwd, 'C')
    }

    return nil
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

    d.metadata, d.ea = candidate.metadata, candidate.ea

    return nil
}

// RestoreWorkspaceFiles reconstructs C: from a host-owned filesystem tree.
// Persisted packed status is applied only to matching entries. New host
// files receive regular guest metadata; the caller supplies no host paths.
func (d *Drive) RestoreWorkspaceFiles(entries map[string][]byte, status map[string][]byte, rootStatus []byte) error {
    candidate := NewDrive()

    const root = "C:\\"

    delete(candidate.dirs, root)
    delete(candidate.metadata, root)

    if err := candidate.installTree(root, entries, fileArchived); err != nil {
        return err
    }

    image, err := candidate.SnapshotVolume("C")

    if err != nil {
        return err
    }

    if len(rootStatus) != 0 {
        image.RootStatus = rootStatus
    }

    for name, record := range status {
        if _, exists := image.Entries[name]; exists {
            image.Status[name] = record
        }
    }

    return d.RestoreWorkspace(image)
}

// SplitWorkspaceStatus separates the fixed packed OS/2 file status from
// its raw FEA2 list for storage in independent database BLOB columns.
func SplitWorkspaceStatus(record []byte) (header, eas []byte, err error) {
    if len(record) < sessionEA || len(record) > sessionEA + eaListLimit {
        return nil, nil, fmt.Errorf("invalid saved OS/2 status length")
    }

    return record[:sessionEA], record[sessionEA:], nil
}
