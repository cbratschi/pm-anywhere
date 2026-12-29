package program

import (
    "fmt"
    "io"
    "io/fs"
    "os"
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
    entries := make(map[string][]byte)
    total, count := 0, 0
    err := fs.WalkDir(root.FS(), ".", func(rel string, item fs.DirEntry, err error) error {
        if err != nil {
            return err
        }

        if rel == "." || !item.IsDir() && !item.Type().IsRegular() {
            return nil
        }

        if len(entries) >= 384 || len(rel) > 230 {
            return fmt.Errorf("too many entries or path too long at %q", rel)
        }

        if item.IsDir() {
            entries[rel + "/"] = nil

            return nil
        }

        count++

        if count > 128 {
            return fmt.Errorf("choose a smaller folder (128 files per session)")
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

        limit := int64(min(maxFile, 2 * maxFile - total))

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

        entries[rel] = data
        total += len(data)

        return nil
    })

    if err != nil {
        return nil, err
    }

    return entries, nil
}
