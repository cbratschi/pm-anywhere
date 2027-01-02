package pm

import (
    "maps"
    "slices"
    "strings"
)

// DosCopy accepts only these three flags. Virtual C: stores extended
// attributes, so DCPY_FAILEAS needs no lossy fallback.
const (
    copyExisting = 1
    copyAppend   = 2
    copyFailEAs  = 4
)

// createDirectory adds one directory under an existing writable parent.
// Reject a malformed EA list before exposing the new directory to the guest.
func (m *Machine) createDirectory(name string, attributes int) int {
    if diskettePath(name) {
        return rcNotReady
    }

    d := m.Drive
    key := d.resolve(name)

    if key == "" || strings.ContainsAny(key, "*?") {
        return rcInvalidName
    }

    if _, file := d.files[key]; file || !d.writablePath(key) || d.dirs[key] {
        return rcAccessDenied
    }

    if !d.dirs[parentDir(key)] {
        return rcPathNotFound
    }

    if len(d.dirs) >= maxDriveDirectories {
        return rcDiskFull
    }

    d.dirs[key] = true

    if attributes != 0 {
        if rc := m.setFileInfo(key, params{0, 2, attributes, 12}); rc != 0 {
            delete(d.dirs, key)

            return rc
        }
    }

    d.metadata[key] = newFileMetadata(fileDirectory)

    return rcOK
}

// removeDirectory removes an empty directory and its extended attributes.
// A mounted snapshot, drive root or current directory cannot be removed.
func (d *Drive) removeDirectory(name string) int {
    if diskettePath(name) {
        return rcNotReady
    }

    key := d.resolve(name)

    if !d.dirs[key] {
        return rcPathNotFound
    }

    if len(key) <= len("C:\\") || !d.writablePath(key) || systemDirectory(key) {
        return rcAccessDenied
    }

    if key == canonical(key[0], d.cwd[key[0]]) {
        return rcCurrentDirectory
    }

    for file := range d.files {
        if parentDir(file) == key {
            return rcAccessDenied
        }
    }

    for folder := range d.dirs {
        if parentDir(folder) == key {
            return rcAccessDenied
        }
    }

    delete(d.dirs, key)
    delete(d.ea, key)
    delete(d.metadata, key)

    return 0
}

// copyAttributes preserves the source file status and gives a new or
// replaced entry its own copy of the packed FEA2 list.
func (d *Drive) copyAttributes(from, to string) {
    if d.systemImages[from] != nil {
        d.metadata[to] = systemStatus
    } else {
        d.metadata[to] = d.metadata[from]
    }

    if ea := d.ea[from]; ea != nil {
        d.ea[to] = slices.Clone(ea)
    } else {
        delete(d.ea, to)
    }
}

// copyVirtualFile copies a single file using resolved drive paths. All
// bounds and open handles are checked before replacing the destination.
func (d *Drive) copyVirtualFile(from, to string, flags int) int {
    _, ok := d.files[from]

    if !ok && d.systemImages[from] == nil {
        return rcFileNotFound
    }

    if from == to || to == "" || !d.writableFile(to) {
        return rcAccessDenied
    }

    if !d.dirs[parentDir(to)] {
        return rcPathNotFound
    }

    _, exists := d.files[to]

    if exists && (flags & (copyExisting | copyAppend) == 0 || d.metadata[to].attributes & fileReadOnly != 0) {
        return rcAccessDenied
    }

    for open := range d.openFiles() {
        if open.key == to {
            return rcSharingViolation
        }
    }

    appendData := exists && flags & copyAppend != 0
    size := d.fileSize(from)
    parts := []fileExtent{d.extent(from)}

    if appendData {
        size += d.fileSize(to)
        parts = []fileExtent{d.extent(to), d.extent(from)}
    }

    if !d.fits(to, size) || d.replaceContents(to, size, parts...) != nil {
        return rcDiskFull
    }

    if appendData {
        d.touchFile(to, true)
    } else {
        d.copyAttributes(from, to)
    }

    return 0
}

// copyPath implements DosCopy for files and directory trees. Both names are
// interpreted inside the guest. OS/2 wildcards are illegal in either path.
func (d *Drive) copyPath(source, target string, flags int) int {
    if flags &^ (copyExisting | copyAppend | copyFailEAs) != 0 {
        return rcInvalidParameter
    }

    if diskettePath(source) || diskettePath(target) {
        return rcNotReady
    }

    from, to := d.resolve(source), d.resolve(target)

    if from == "" || to == "" ||
        strings.ContainsAny(from, "*?") || strings.ContainsAny(to, "*?") {
        return rcInvalidName
    }

    if !d.writablePath(to) || from == to {
        return rcAccessDenied
    }

    if !d.dirs[parentDir(from)] || !d.dirs[parentDir(to)] {
        return rcPathNotFound
    }

    if d.dirs[from] {
        return d.copyTree(from, to, flags & copyExisting)
    }

    if d.dirs[to] {
        base := from[strings.LastIndexByte(from, '\\') + 1:]
        to = d.resolve(strings.TrimSuffix(to, "\\") + "\\" + base)
    }

    return d.copyVirtualFile(from, to, flags)
}

// copyTree stages the directory entries in shallow copies of the file
// tables. Only new file contents consume storage. A quota failure leaves
// the original drive intact, including any preexisting destination files.
func (d *Drive) copyTree(from, to string, flags int) int {
    prefix := strings.TrimSuffix(from, "\\") + "\\"

    //overlapping trees could overwrite unread entries in the staging table
    if strings.HasPrefix(to, prefix) || strings.HasPrefix(from, strings.TrimSuffix(to, "\\") + "\\") {
        return rcAccessDenied
    }

    next := *d
    next.dirs = maps.Clone(d.dirs)
    next.files = maps.Clone(d.files)
    next.large = maps.Clone(d.large)
    next.staging = true
    next.ea = maps.Clone(d.ea)
    next.metadata = maps.Clone(d.metadata)

    defer func() {
        releaseStorage(next.large, d.large)
    }()

    for dir := range d.dirs {
        if dir != from && !strings.HasPrefix(dir, prefix) {
            continue
        }

        dest := to

        if dir != from {
            dest = d.resolve(strings.TrimSuffix(to, "\\") + "\\" + dir[len(prefix):])
        }

        if dest == "" {
            return rcNameTooLong
        }

        if !next.writablePath(dest) {
            return rcAccessDenied
        }

        if _, occupied := d.files[dest]; occupied {
            return rcDirectory
        }

        if !next.dirs[dest] {
            if len(next.dirs) >= maxDriveDirectories {
                return rcDiskFull
            }

            next.dirs[dest] = true

            next.copyAttributes(dir, dest)
        }
    }

    for name := range d.files {
        if !strings.HasPrefix(name, prefix) {
            continue
        }

        dest := d.resolve(strings.TrimSuffix(to, "\\") + "\\" + name[len(prefix):])

        if dest == "" {
            return rcNameTooLong
        }

        if _, exists := d.files[dest]; exists && flags == 0 {
            continue
        }

        if rc := next.copyVirtualFile(name, dest, flags); rc != 0 {
            return rc
        }
    }

    //publish in place so other processes on this system drive see the copy
    releaseStorage(d.large, next.large)
    clear(d.large)
    maps.Copy(d.large, next.large)
    maps.Copy(d.dirs, next.dirs)
    maps.Copy(d.files, next.files)
    clear(d.ea)
    maps.Copy(d.ea, next.ea)
    maps.Copy(d.metadata, next.metadata)

    return 0
}
