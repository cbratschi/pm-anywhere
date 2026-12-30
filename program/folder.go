package program

import (
    "fmt"
    "io"
    "io/fs"
    "os"

    "pmanywhere/internal/drivequota"
)

// Snapshot copies regular files below an explicitly selected directory.
// Only relative paths cross into the runtime. Reject oversized snapshots,
// skip symlinks and devices, and confine reads to this root even on renames.
func Snapshot(folder string) (map[string][]byte, error) {
    root, err := os.OpenRoot(folder)

    if err != nil {
        return nil, err
    }

    defer root.Close()

    return SnapshotRoot(root)
}

// SnapshotRoot copies a selected directory through its already open root.
// The caller owns the root, allowing native writeback to check the same directory.
func SnapshotRoot(root *os.Root) (map[string][]byte, error) {
    return SnapshotRootExcept(root, nil)
}

// SnapshotRootExcept applies an optional host-only name policy before
// reading bounded files. An ignored directory's contents are ignored too.
func SnapshotRootExcept(root *os.Root, exclude func(string, fs.DirEntry) bool) (map[string][]byte, error) {
    return SnapshotRootChecked(root, exclude, nil)
}

// SnapshotRootChecked lets a writable volume record host identity from the
// same open handle used for the data. Observe receives a path relative to
// the selected root, with a trailing slash on a directory, and must leave
// the file open. Its first error aborts the entire snapshot.
func SnapshotRootChecked(
    root *os.Root,
    exclude func(string, fs.DirEntry) bool,
    observe func(string, *os.File, os.FileInfo) error,
) (map[string][]byte, error) {
    //keep the folder budget and reserve room for a guest drive prefix
    //and a local name below the longest mounted directory
    const (
        maxEntries       = drivequota.Files + drivequota.Directories
        maxSnapshotBytes = 2 * maxFile // 32 MiB across one selected tree.
    )

    entries := make(map[string][]byte)
    total, count := 0, 0
    err := fs.WalkDir(root.FS(), ".", func(rel string, item fs.DirEntry, err error) error {
        if err != nil {
            return err
        }

        if rel != "." && exclude != nil && exclude(rel, item) {
            if item.IsDir() {
                return fs.SkipDir
            }

            return nil
        }

        if rel == "." || !item.IsDir() && !item.Type().IsRegular() {
            return nil
        }

        if !drivequota.SafeText(rel) {
            return fmt.Errorf("invalid OS/2 name %q", rel)
        }

        if len(entries) >= maxEntries || drivequota.PathUnits(drivequota.PathKey(rel)) > drivequota.RelativePathUnits {
            return fmt.Errorf("too many entries or path too long at %q", rel)
        }

        if !item.IsDir() {
            count++

            if count > drivequota.Files {
                return fmt.Errorf("choose a smaller folder (%d files per session)", drivequota.Files)
            }
        } else if observe == nil {
            entries[rel + "/"] = nil

            return nil
        }

        //Windows directory listings can omit file IDs on removable media.
        //Probe the entry through the same confined root as the open handle.
        original, err := root.Lstat(rel)

        if err != nil {
            return err
        }

        if original.Mode().Type() != item.Type() {
            return fmt.Errorf("entry type changed while mounting %q", rel)
        }

        f, err := root.Open(rel)

        if err != nil {
            return err
        }

        defer f.Close()

        info, err := f.Stat()

        if err != nil {
            return err
        }

        if !os.SameFile(original, info) || item.IsDir() != info.IsDir() {
            return fmt.Errorf("entry changed while mounting %q", rel)
        }

        if info.IsDir() {
            entries[rel + "/"] = nil

            return observe(rel + "/", f, info)
        }

        limit := int64(min(maxFile, maxSnapshotBytes - total))

        if !info.Mode().IsRegular() || info.Size() > limit {
            return fmt.Errorf("cannot mount %q (regular files up to 16 MiB each and 32 MiB total)", rel)
        }

        data, err := io.ReadAll(io.LimitReader(f, limit + 1))

        if err != nil {
            return err
        }

        if int64(len(data)) > limit {
            return fmt.Errorf("file grew while mounting %q", rel)
        }

        if observe != nil {
            if err = observe(rel, f, info); err != nil {
                return err
            }
        }

        entries[rel] = data
        total += len(data)

        return nil
    })

    if err != nil {
        return nil, err
    }

    return entries, nil
}
