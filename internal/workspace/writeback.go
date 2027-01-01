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
    "runtime"
    "sort"
    "strings"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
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

        upper := drivequota.PathKey(rel)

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
// before a guest-requested replacement or deletion. Also check that this
// is the same file with the same host attributes as in the original snapshot.
func (files fileGuards) checkFile(root *os.Root, name string, expected []byte) (*checkedFile, error) {
    info, err := safeEntry(root, name)

    if err != nil {
        return nil, err
    }

    const writeBits = 0222 // Owner, group and other write permissions.

    if !info.Mode().IsRegular() ||
        info.Mode().Perm() & writeBits == 0 {
        return nil, fmt.Errorf("mount file is not a writable regular file: %q", name)
    }

    //require actual write access without truncating the host file
    f, err := root.OpenFile(name, os.O_RDWR, 0)

    if err != nil {
        return nil, err
    }

    defer f.Close()

    opened, err := f.Stat()

    if err != nil {
        return nil, err
    }

    if !os.SameFile(info, opened) {
        return nil, fmt.Errorf("host file identity changed: %q", name)
    }

    metadata, err := readEntryMetadata(f, opened)

    if err != nil {
        return nil, fmt.Errorf("cannot preserve host metadata for %q: %w", name, err)
    }

    id := hostFileIdentity(f, opened)

    if id == "" || files[drivequota.PathKey(name)] != entryProof(name, id, opened.Mode(), metadata) {
        return nil, fmt.Errorf("host file identity or metadata changed: %q", name)
    }

    same, err := hostfile.Equal(f, expected)

    if err != nil {
        return nil, err
    }

    if !same {
        return nil, fmt.Errorf("host file changed: %q", name)
    }

    return &checkedFile{info: opened, metadata: metadata}, nil
}

// stageReplacement checks the inherited access policy before writing any
// payload. Publish only after restoring and checking every supported attribute.
func stageReplacement(file *os.File, data []byte, original *checkedFile) error {
    if original != nil {
        if err := verifyReplacement(file, original.metadata, false); err != nil {
            return err
        }
    }

    if err := hostfile.WriteSnapshot(file, data); err != nil {
        return err
    }

    if original != nil {
        if err := restoreReplacementMetadata(file, original.metadata); err != nil {
            return err
        }

        if err := verifyReplacement(file, original.metadata, true); err != nil {
            return err
        }
    }

    return file.Sync()
}

// verifyReplacement checks inherited ownership and access control before
// writing and verifies an exact metadata match before publication.
func verifyReplacement(file *os.File, want replacementMetadata, complete bool) error {
    info, err := file.Stat()

    if err != nil {
        return err
    }

    got, err := readEntryMetadata(file, info)

    if err != nil {
        return err
    }

    if got.access != want.access || (complete && !got.matches(want)) {
        return fmt.Errorf("cannot preserve host file ownership or metadata")
    }

    return nil
}

// replaceFile writes into an exclusive temporary name in the same directory.
// New destinations use a hard link to ensure they cannot clobber an
// unexpected existing path; existing destinations are replaced atomically.
func (files fileGuards) replaceFile(root *os.Root, name string, data []byte, base []byte, exists bool) error {
    const nonceBytes = 16 // 128 random bits for exclusive staging names.

    var original *checkedFile
    var err error

    if exists {
        original, err = files.checkFile(root, name, base)

        if err != nil {
            return err
        }
    } else if _, err := root.Lstat(name); !os.IsNotExist(err) {
        return fmt.Errorf("mount destination already exists or is inaccessible: %q", name)
    }

    var nonce [nonceBytes]byte

    if _, err := rand.Read(nonce[:]); err != nil {
        return err
    }

    temp := path.Join(path.Dir(name), ".pm-anywhere-" + hex.EncodeToString(nonce[:]))

    if exists {
        if err := root.Mkdir(temp, privateDirectory); err != nil {
            return err
        }

        defer root.Remove(temp)

        temp = path.Join(temp, "content")
    }

    f, err := root.OpenFile(temp, os.O_RDWR | os.O_CREATE | os.O_EXCL, privateFile)

    if err != nil {
        return err
    }

    defer root.Remove(temp)

    err = stageReplacement(f, data, original)

    //a Windows reader may block rename after we close the staging file
    var staged fileGuards

    if err == nil && exists && runtime.GOOS == "windows" {
        var info os.FileInfo

        if info, err = f.Stat(); err == nil {
            staged = make(fileGuards)
            err = staged.record(temp, f, info)
        }
    }

    if closeErr := f.Close(); err == nil {
        err = closeErr
    }

    if err != nil {
        return fmt.Errorf("cannot stage %q: %w", name, err)
    }

    if !exists {
        return root.Link(temp, name)
    }

    for attempt := 0; ; attempt++ {
        current, err := files.checkFile(root, name, base)

        if err != nil {
            return err
        }

        if !os.SameFile(original.info, current.info) || !original.metadata.matches(current.metadata) {
            return fmt.Errorf("host file or metadata changed: %q", name)
        }

        err = root.Rename(temp, name)

        if err == nil || !waitForReader(err, attempt) {
            return err
        }

        //verify both files again after the wait, with the host document last
        if _, err = staged.checkFile(root, temp, data); err != nil {
            return fmt.Errorf("cannot verify staged replacement for %q: %w", name, err)
        }
    }
}

// syncMount reopens a remembered directory using its saved volume and file ID.
// A path-based os.Stat result can still lack the file ID on Windows until the
// first os.SameFile comparison. Check the saved ID against the actual handle
// used for both preflight and writeback, even for an empty mount.
func syncMount(mount Mount, selected os.FileInfo) error {
    root, info, err := openMount(&mount, false)

    if err != nil {
        return err
    }

    defer root.Close()

    if selected == nil || !os.SameFile(selected, info) {
        return fmt.Errorf("host mount directory changed since selection")
    }

    var views hostfile.Scope

    defer views.Close()

    return syncRoot(root, mount.Pending, func(dir *os.Root, guard fileGuards) (map[string][]byte, error) {
        return program.SnapshotRootIn(dir, nil, guard.record, &views)
    })
}

// syncDirectory orders directory entries before the SQLite transaction that
// publishes a journal or retires a successful one. Windows does not support
// FlushFileBuffers on the read-only directory handles returned by os.Open.
func syncDirectory(root *os.Root, name string) error {
    if runtime.GOOS == "windows" {
        return nil
    }

    dir, err := root.Open(name)

    if err != nil {
        return err
    }

    defer dir.Close()

    return dir.Sync()
}

// belowReplacedFile reports whether a new child is currently blocked by
// a regular file that the same plan replaces with a directory. The old
// file is checked before removal and new children still use exclusive writes.
func belowReplacedFile(rel string, base, desired map[string][]byte) bool {
    for parent := path.Dir(rel); parent != "."; parent = path.Dir(parent) {
        if _, file := base[parent]; file {
            _, directory := desired[parent + "/"]

            return directory
        }
    }

    return false
}

// removalFolder checks the metadata and identity of a directory through its
// open handle. The caller closes the handle before attempting removal.
func (files fileGuards) removalFolder(root *os.Root, name string, expected os.FileInfo) (*os.File, error) {
    folder, err := root.Open(name)

    if err != nil {
        return nil, err
    }

    current, err := folder.Stat()

    if err != nil || !current.IsDir() || !os.SameFile(expected, current) {
        folder.Close()

        return nil, fmt.Errorf("mount directory changed before removal: %q", name)
    }

    metadata, err := readEntryMetadata(folder, current)

    if err != nil {
        folder.Close()

        return nil, fmt.Errorf("cannot verify directory metadata for %q: %w", name, err)
    }

    id := hostFileIdentity(folder, current)
    key := drivequota.PathKey(name) + "/"

    if id == "" || files[key] != entryProof(name + "/", id, current.Mode(), metadata) {
        folder.Close()

        return nil, fmt.Errorf("host directory changed since mounting %q", name)
    }

    return folder, nil
}

// checkRemovalChildren rejects a directory containing entries outside the
// snapshot, such as skipped symlinks or Finder metadata. Discover these
// conflicts before removing any sibling files from the selected tree.
func (files fileGuards) checkRemovalChildren(
    root *os.Root,
    name string,
    expected os.FileInfo,
    names map[string]string,
) error {
    folder, err := files.removalFolder(root, name, expected)

    if err != nil {
        return err
    }

    defer folder.Close()

    //one unexpected entry beyond the whole snapshot is sufficient to refuse
    remaining := len(names)

    for remaining >= 0 {
        children, err := folder.ReadDir(remaining + 1)

        if err != nil && err != io.EOF {
            return err
        }

        for _, child := range children {
            actual := path.Join(name, child.Name())

            if names[drivequota.PathKey(actual)] != actual || !child.IsDir() && !child.Type().IsRegular() {
                return fmt.Errorf("cannot remove directory with untracked host entry: %q", actual)
            }
        }

        if err == io.EOF {
            return nil
        }

        remaining -= len(children)
    }

    return fmt.Errorf("mount directory changed while checking %q", name)
}

// removeTreeEntry rechecks each directory scheduled for removal on the
// entry's path. A substituted folder may contain files with identical bytes.
// A substituted regular file must never be removed as an empty directory.
func (files fileGuards) removeTreeEntry(root *os.Root, name string, retiring map[string]os.FileInfo) error {
    for component := name; component != "."; component = path.Dir(component) {
        expected := retiring[component]

        if expected == nil {
            continue
        }

        current, err := root.Lstat(component)

        if err != nil || !current.IsDir() || !os.SameFile(expected, current) {
            return fmt.Errorf("mount directory changed before removal: %q", component)
        }
    }

    if expected := retiring[name]; expected != nil {
        folder, err := files.removalFolder(root, name, expected)

        if err != nil {
            return err
        }

        if err := folder.Close(); err != nil {
            return err
        }
    }

    return root.Remove(name)
}

// syncRoot applies guest changes only through the caller's verified root.
// Keep the caller's entry policy for C: and its recovery copies. Each file
// replacement is atomic. An interrupted multi-file operation leaves the
// baseline and desired trees in the profile for recovery.
func syncRoot(
    root *os.Root,
    pending *Pending,
    snapshot func(*os.Root, fileGuards) (map[string][]byte, error),
) error {
    sources := make(fileGuards)
    current, err := snapshot(root, sources)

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

    if !pending.accepts(current, sources) {
        return fmt.Errorf("host folder changed since mounting; not overwriting it")
    }

    base, desired := canonicalTree(current), canonicalTree(pending.Desired)
    retiring := make(map[string]os.FileInfo)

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

        if _, keep := desired[name]; info.IsDir() && !keep {
            if e = pending.Guards.checkRemovalChildren(root, actual, info, names); e != nil {
                return e
            }

            retiring[actual] = info
        }

        if !info.IsDir() {
            if next, ok := desired[name]; !ok || !bytes.Equal(next, data) {
                if _, e = pending.Guards.checkFile(root, actual, data); e != nil {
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

        if belowReplacedFile(rel, base, desired) {
            continue
        }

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
            if _, err = pending.Guards.checkFile(root, actual, base[name]); err != nil {
                return err
            }
        } else if _, err = safeEntry(root, actual); err != nil {
            return err
        }

        if err = pending.Guards.removeTreeEntry(root, actual, retiring); err != nil {
            return err
        }
    }

    sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) < len(dirs[j]) })

    for _, name := range dirs {
        actual := hostPath(names, strings.TrimSuffix(name, "/"))

        if err = root.Mkdir(actual, privateDirectory); err != nil {
            return err
        }
    }

    sort.Strings(files)

    for _, name := range files {
        actual := hostPath(names, name)
        before, exists := base[name]

        if err = pending.Guards.replaceFile(root, actual, desired[name], before, exists); err != nil {
            return err
        }
    }

    //flush nested directories first, with original host spelling
    var folders []string

    for name := range desired {
        if strings.HasSuffix(name, "/") {
            folders = append(folders, hostPath(names, strings.TrimSuffix(name, "/")))
        }
    }

    sort.Sort(sort.Reverse(sort.StringSlice(folders)))

    for _, folder := range folders {
        if err := syncDirectory(root, folder); err != nil {
            return err
        }
    }

    return syncDirectory(root, ".")
}
