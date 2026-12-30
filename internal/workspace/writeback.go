package workspace

import (
    "bytes"
    "crypto/rand"
    "encoding/hex"
    "fmt"
    "io"
    "io/fs"
    "maps"
    "os"
    "path"
    "sort"
    "strings"

    "pmanywhere/internal/drivequota"
    "pmanywhere/program"
)

// hostNames maps canonical OS/2 entry names to the exact current host names.
// A guest cannot select a case-distinct alias by changing capitalization.
func hostNames(entries map[string][]byte) (map[string]string, error) {
    names := make(map[string]string, len(entries))

    for name := range entries {
        rel := strings.TrimSuffix(name, "/")

        if rel == "." || !fs.ValidPath(rel) || strings.ContainsAny(rel, "\\:\x00") {
            return nil, fmt.Errorf("invalid mount path %q", name)
        }

        upper := strings.ToUpper(rel)

        if _, exists := names[upper]; exists {
            return nil, fmt.Errorf("conflicting mount path %q", name)
        }

        names[upper] = rel
    }

    return names, nil
}

// hostPath retains existing folder spelling when creating a guest entry.
func hostPath(names map[string]string, rel string) string {
    if name, ok := names[rel]; ok {
        return name
    }

    parent := path.Dir(rel)

    if parent == "." {
        return rel
    }

    return path.Join(hostPath(names, parent), path.Base(rel))
}

// safeEntry rejects symlinks and special entries at each component below
// the confined root. Root still enforces confinement against path races.
func safeEntry(root *os.Root, rel string) (os.FileInfo, error) {
    if rel == "." || !fs.ValidPath(rel) {
        return nil, fmt.Errorf("invalid mount path")
    }

    parts := strings.Split(rel, "/")

    for i := range parts {
        info, err := root.Lstat(strings.Join(parts[:i + 1], "/"))

        if err != nil {
            return nil, err
        }

        if i != len(parts) - 1 {
            if !info.IsDir() {
                return nil, fmt.Errorf("mount parent is not a directory: %q", rel)
            }
        } else if info.IsDir() || info.Mode().IsRegular() {
            return info, nil
        }
    }

    return nil, fmt.Errorf("refusing symlink or special entry %q", rel)
}

// replacementMetadata captures the host attributes that survive an ordinary
// content update. Access identifies the owner, group and host access policy.
// Host attributes are independent of the guest's OS/2 EA records.
type replacementMetadata struct {
    access     string
    mode       os.FileMode
    attributes map[string][]byte
}

// matches reports whether all supported host metadata is identical.
func (m replacementMetadata) matches(other replacementMetadata) bool {
    return m.access == other.access && m.mode == other.mode &&
        maps.EqualFunc(m.attributes, other.attributes, bytes.Equal)
}

// checkedFile binds the verified contents and metadata to the opened file.
type checkedFile struct {
    info     os.FileInfo
    metadata replacementMetadata
}

// checkFile verifies an existing regular file's exact baseline bytes just
// before a guest-requested replacement or deletion.
func checkFile(root *os.Root, name string, expected []byte) (os.FileInfo, error) {
    info, err := safeEntry(root, name)

    if err != nil {
        return nil, err
    }

    if !info.Mode().IsRegular() || info.Size() > drivequota.FileBytes || info.Mode().Perm() & 0222 == 0 {
        return nil, fmt.Errorf("mount file is not a writable regular file: %q", name)
    }

    f, err := root.Open(name)

    if err != nil {
        return nil, err
    }

    defer f.Close()

    got, err := io.ReadAll(io.LimitReader(f, int64(drivequota.FileBytes) + 1))

    if err != nil {
        return nil, err
    }

    if !bytes.Equal(got, expected) {
        return nil, fmt.Errorf("host file changed: %q", name)
    }

    return info, nil
}

// replaceFile writes into an exclusive temporary name in the same directory.
// New destinations use a hard link to ensure they cannot clobber an
// unexpected existing path; existing destinations are replaced atomically.
func replaceFile(root *os.Root, name string, data []byte, base []byte, exists bool) error {
    const privateFile = 0600

    mode := os.FileMode(privateFile)

    if exists {
        info, err := checkFile(root, name, base)

        if err != nil {
            return err
        }

        mode = info.Mode().Perm()
    } else {
        if _, err := root.Lstat(name); !os.IsNotExist(err) {
            return fmt.Errorf("mount destination already exists or is inaccessible: %q", name)
        }
    }

    var nonce [16]byte

    if _, err := rand.Read(nonce[:]); err != nil {
        return err
    }

    temp := path.Join(path.Dir(name), ".pm-anywhere-" + hex.EncodeToString(nonce[:]))
    f, err := root.OpenFile(temp, os.O_WRONLY | os.O_CREATE | os.O_EXCL, mode)

    if err != nil {
        return err
    }

    defer root.Remove(temp)

    if _, err = f.Write(data); err == nil {
        err = f.Sync()
    }

    if closeErr := f.Close(); err == nil {
        err = closeErr
    }

    if err != nil {
        return err
    }

    if exists {
        if _, err = checkFile(root, name, base); err != nil {
            return err
        }

        return root.Rename(temp, name)
    }

    return root.Link(temp, name)
}

// syncTree applies guest changes only to the explicitly selected folder,
// after checking the complete host baseline. Each file replacement is
// atomic. If an I/O failure interrupts a multi-file update, the caller keeps
// both original baseline and desired state in its profile for recovery.
func syncTree(folder string, pending *Pending, identity ...os.FileInfo) error {
    root, err := os.OpenRoot(folder)

    if err != nil {
        return err
    }

    defer root.Close()

    if len(identity) != 0 && identity[0] != nil {
        info, e := root.Stat(".")

        if e != nil {
            return e
        }

        if !os.SameFile(identity[0], info) {
            return fmt.Errorf("host mount directory changed since selection")
        }
    }

    current, err := program.SnapshotRoot(root)

    if err != nil {
        return err
    }

    if _, err = hostNames(pending.Base); err != nil {
        return err
    }

    if _, err = hostNames(pending.Desired); err != nil {
        return err
    }

    names, err := hostNames(current)

    if err != nil {
        return err
    }

    if sameTree(current, pending.Desired) {
        return nil
    } // Prior completed sync.

    if !sameTree(current, pending.Base) {
        return fmt.Errorf("host folder changed since mounting; not overwriting it")
    }

    base, desired := canonicalTree(pending.Base), canonicalTree(pending.Desired)

    // Preflight every changed existing file and validate every existing path
    // before making any changes, including collisions with skipped symlinks.
    for name, data := range base {
        rel := strings.TrimSuffix(name, "/")
        actual := hostPath(names, rel)
        info, e := safeEntry(root, actual)

        if e != nil {
            return e
        }

        if strings.HasSuffix(name, "/") != info.IsDir() {
            return fmt.Errorf("host type changed: %q", actual)
        }

        if !info.IsDir() {
            if next, ok := desired[name]; !ok || !bytes.Equal(next, data) {
                if _, e = checkFile(root, actual, data); e != nil {
                    return e
                }
            }
        }
    }

    for name := range desired {
        if _, exists := base[name]; exists {
            continue
        }

        rel := strings.TrimSuffix(name, "/")

        if _, known := names[rel]; known {
            continue
        } // Explicit type replacement.

        actual := hostPath(names, rel)

        if _, err := root.Lstat(actual); !os.IsNotExist(err) {
            return fmt.Errorf("mount target already exists or is inaccessible: %q", actual)
        }
    }

    var remove, dirs, files []string

    for name := range base {
        if _, ok := desired[name]; !ok {
            remove = append(remove, name)
        }
    }

    for name, data := range desired {
        before, ok := base[name]

        if ok && bytes.Equal(data, before) {
            continue
        }

        if strings.HasSuffix(name, "/") {
            dirs = append(dirs, name)
        } else {
            files = append(files, name)
        }
    }

    sort.Slice(remove, func(i, j int) bool { return len(remove[i]) > len(remove[j]) })

    for _, name := range remove {
        actual := hostPath(names, strings.TrimSuffix(name, "/"))

        if !strings.HasSuffix(name, "/") {
            if _, err = checkFile(root, actual, base[name]); err != nil {
                return err
            }
        } else if _, err = safeEntry(root, actual); err != nil {
            return err
        }

        if err = root.Remove(actual); err != nil {
            return err
        }
    }

    sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) < len(dirs[j]) })

    for _, name := range dirs {
        actual := hostPath(names, strings.TrimSuffix(name, "/"))

        if err = root.Mkdir(actual, 0700); err != nil {
            return err
        }
    }

    sort.Strings(files)

    for _, name := range files {
        actual := hostPath(names, name)
        before, exists := base[name]

        if err = replaceFile(root, actual, desired[name], before, exists); err != nil {
            return err
        }
    }

    return nil
}
