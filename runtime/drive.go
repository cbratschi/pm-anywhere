package pm

import (
    "bytes"
    "fmt"
    "io"
    "os"
    "path"
    "sort"
    "strings"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
)

// maxRelativePathUnits excludes the drive prefix and leading slash.
// Session limits apply to guest files, startup documents and mounted trees.
const (
    maxRelativePathUnits = drivequota.RelativePathUnits
    maxDriveFiles        = drivequota.Files
    maxDriveDirectories  = drivequota.Directories
    systemDriveMask      = 1 << ('C' - 'A')       // C: is always a writable virtual drive.
    fixedCapacity        = drivequota.VolumeBytes // Base virtual capacity before optional scratch space.
)

// Drive contains a private C: and optional host-authorized snapshots.
// Native drives use unnamed scratch files for large contents. Guest names
// never reach host file APIs. Access is serialized across guest processes.
type Drive struct {
    // OutputClosed optionally observes the virtual path when a writable
    // open file loses its final handle and is nonempty. DosClose calls it synchronously.
    OutputClosed func(string)

    placements map[placementKey]windowPlacement // Window profile entries for this virtual drive only.
    borrowed   bool                             // Process views never own the volume backing, including after exit.
    peers      map[*Drive]struct{}              // Open handles across attached private workspace processes.
    desktop    *liveDesktop                     // Nil for independent workspaces.

    scratch      int                     // Extra volatile bytes reserved by LaunchProfile.ExtendedScratch.
    ea           map[string][]byte       // Packed FEA2 lists owned by the virtual C: drive.
    metadata     map[string]fileMetadata // OS/2 timestamps and DOS attributes by canonical name.
    systemImages map[string][]byte       // Borrowed read-only service images, excluded from volume snapshots.
    files        map[string][]byte       // File keys and in-memory data. Large file contents live in large.
    large        map[string]*diskFile
    filesystem   string                                  // Attachment name shared by regular virtual volumes.
    transfer     []byte                                  // Reused while streaming a native file between the disk and the CPU.
    space        map[byte]func() (hostfile.Space, error) // Capacity by drive letter, defaulting to the temporary volume.
    limit        int                                     // Optional shared byte budget for writable drives.
    staging      bool                                    // A tree copy owns only its new backing files until publication.
    dirs         map[string]bool
    current      byte
    mask         int
    writableMask int // Host-selected writable virtual volumes; C: is always writable.
    cwd          map[byte]string
    handles      map[int]*file
}

// file tracks one open file description. DosDupHandle aliases share its
// access mode, seek position and locks. Separate opens keep independent offsets.
type file struct {
    key   string
    pos   int
    mode  int
    state int        // DosQueryFHState mode and sharing flags, independent of access checks.
    locks []fileLock // Closing the last alias releases these guest byte ranges.
}

// fileLock describes a half-open byte range in an OS/2 FILELOCKL request.
type fileLock struct {
    start  uint64
    end    uint64
    shared bool
}

// fileRange reads a pair of 64-bit byte counts. A null pointer or a pair of
// zeros omits this part of the request. Invalid ranges return false.
func (m *Machine) fileRange(address int) (fileLock, bool) {
    if address == 0 {
        return fileLock{}, true
    }

    data := m.read(address, 16)
    start := le.Uint64(data)
    size := le.Uint64(data[8:])

    if start > 1 << 63 - 1 || size > 1 << 63 - 1 - start || size == 0 && start != 0 {
        return fileLock{}, false
    }

    return fileLock{start: start, end: start + size}, true
}

// setFileLocks applies a paired unlock and lock to a sandbox handle. Conflicts
// return ERROR_LOCK_VIOLATION immediately without blocking the guest CPU.
func (m *Machine) setFileLocks(p params) int {
    f := m.Drive.handles[p[0]]

    if f == nil {
        return rcInvalidHandle
    }

    release, valid := m.fileRange(p[1])
    next, ok := m.fileRange(p[2])

    if !valid || !ok || p[4] &^ 3 != 0 || release.end == 0 && next.end == 0 {
        return rcInvalidParameter
    }

    removed := -1

    if release.end != 0 {
        for i, held := range f.locks {
            if held.start == release.start && held.end == release.end {
                removed = i

                break
            }
        }

        if removed < 0 {
            return rcNotLocked
        }
    }

    if next.end != 0 {
        next.shared = p[4] & 1 != 0

        for other := range m.Drive.openFiles() {
            if other.key != f.key {
                continue
            }

            for i, held := range other.locks {
                if other == f && i == removed {
                    continue
                }

                if next.start < held.end && held.start < next.end &&
                    !(next.shared && held.shared) {
                    return rcLockViolation
                }
            }
        }

        if removed < 0 && len(f.locks) >= 1024 {
            return rcSharingBufferExceeded
        }
    }

    if removed >= 0 {
        f.locks = append(f.locks[:removed], f.locks[removed + 1:]...)
    }

    if next.end != 0 {
        f.locks = append(f.locks, next)
    }

    return 0
}

// HasPath reports whether a guest file or directory already occupies a path.
func (d *Drive) HasPath(name string) bool {
    key := d.resolve(name)
    _, file := d.files[key]

    return file || d.dirs[key]
}

// NewDrive creates an empty, volatile C: drive with no host mounts.
func NewDrive() *Drive {
    return &Drive{
        filesystem:   JFS,
        files:        make(map[string][]byte),
        large:        make(map[string]*diskFile),
        space:        make(map[byte]func() (hostfile.Space, error)),
        dirs:         map[string]bool{"C:\\": true},
        metadata:     map[string]fileMetadata{"C:\\": newFileMetadata(fileDirectory)},
        current:      'C',
        mask:         systemDriveMask,
        writableMask: systemDriveMask,
        cwd:          make(map[byte]string),
        handles:      make(map[int]*file),
    }
}

// startupConfig keeps the current directory and system DLL search paths
// explicit. An installer extending LIBPATH must preserve the original
// search order after restarting the virtual system.
const startupConfig = "REM PM Anywhere\r\n" +
    "LIBPATH=.;C:\\OS2\\DLL;C:\\;\r\n" +
    "SET PATH=" + defaultProgramPath + "\r\n" +
    "SET DPATH=" + defaultDataPath + "\r\n" +
    "SET TMP=" + guestTemp + "\r\n" +
    "SET TEMP=" + guestTemp + "\r\n" +
    "SET DESKTOP=" + desktopFolder + "\r\n" +
    "SET USER_INI=" + userProfilePath + "\r\n" +
    "SET SYSTEM_INI=" + systemProfilePath + "\r\n"

// systemFiles describes the virtual boot drive. The host never executes
// guest startup scripts or imports configuration from the host system.
var systemFiles = map[string]string{
    userProfilePath:    bootProfile(defaultUserProfile()),
    systemProfilePath:  bootProfile(defaultSystemProfile()),
    "C:\\CONFIG.SYS":   startupConfig,
    "C:\\STARTUP.CMD":  "@ECHO OFF\r\nREM PM Anywhere\r\n",
    "C:\\AUTOEXEC.BAT": "@ECHO OFF\r\nREM PM Anywhere DOS startup\r\n",
}

// Documents lists selectable paths in the host picker, excluding this
// executable and unchanged startup files. Guest pickers also check encoding.
func (m *Machine) Documents() []string {
    var names []string

    for _, name := range m.Drive.Names() {
        if contents, ok := systemFiles[name]; ok && string(m.Drive.files[name]) == contents {
            continue
        }

        if name != m.Name {
            names = append(names, name)
        }
    }

    return names
}

// installSystemFiles seeds a new machine with private, editable startup
// files and returns the first drive error before any guest code can run.
func (d *Drive) installSystemFiles() error {
    for name, contents := range systemFiles {
        if _, err := d.Put(name, []byte(contents)); err != nil {
            return err
        }
    }

    return nil
}

// canonical receives a validated drive letter and slash-separated path.
func canonical(letter byte, s string) string {
    s = path.Clean("/" + s)

    if drivequota.PathUnits(s) > maxRelativePathUnits + len("/") {
        return ""
    }

    return string(letter) + ":" + strings.ReplaceAll(s, "/", "\\")
}

// parentDir returns a canonical path's parent, keeping drive roots intact.
func parentDir(k string) string {
    i := strings.LastIndexByte(k, '\\')

    if i <= 2 {
        return k[:3]
    }

    return k[:i]
}

// writableAllocationExcept sums the rounded file allocations charged to
// the common writable capacity. An empty name includes all writable files.
func (d *Drive) writableAllocationExcept(name string) int {
    used := 0

    for key := range d.files {
        if key != name && d.writablePath(key) {
            used += d.allocatedBytes(d.fileSize(key))
        }
    }

    return used
}

// Put copies b into the drive and returns its canonical OS/2 path.
// It refuses to replace an open file. Callers retain ownership of b.
func (d *Drive) Put(name string, b []byte) (string, error) {
    return d.PutReader(name, bytes.NewReader(b), len(b))
}

// PutReader imports exactly size bytes from an explicit host source into
// virtual C:. No file or parent directory is published on a short read.
func (d *Drive) PutReader(name string, source io.ReaderAt, size int) (string, error) {
    k := d.resolve(name)

    if k == "" || k[0] != 'C' || d.dirs[k] || protectedFileName(k) || source == nil || !d.fits(k, size) {
        return "", fmt.Errorf("invalid virtual path or drive limit exceeded")
    }

    rel := strings.ReplaceAll(k[len("C:\\"):], "\\", "/")

    if _, err := volumeName(rel, maxRelativePathUnits); err != nil {
        return "", err
    }

    for f := range d.openFiles() {
        if f.key == k {
            return "", fmt.Errorf("guest file busy")
        }
    }

    count := len(d.dirs)

    for p := parentDir(k); !d.dirs[p]; p = parentDir(p) {
        count++

        if count > maxDriveDirectories {
            return "", fmt.Errorf("too many directories in this session")
        }

        if _, exists := d.files[p]; exists || systemReserved(p) {
            return "", fmt.Errorf("file already occupies %s", p)
        }
    }

    file, _ := source.(*os.File)

    var stamp os.FileInfo

    if file != nil {
        info, err := file.Stat()

        if err != nil {
            return "", err
        }

        stamp = info
    }

    data, backing, err := stageContents(size, []fileExtent{{source, size}})

    if err != nil {
        return "", err
    }

    if file != nil {
        if err := hostfile.CheckSource(file, stamp); err != nil {
            if backing != nil {
                backing.stream.Close()
            }

            return "", err
        }
    }

    d.publishContents(k, data, backing)

    for p := parentDir(k); !d.dirs[p]; p = parentDir(p) {
        d.dirs[p] = true
        d.metadata[p] = newFileMetadata(fileDirectory)
    }

    delete(d.ea, k)

    d.metadata[k] = newFileMetadata(fileArchived)

    return k, nil
}

// CopyFile snapshots a named virtual C: file for explicit host export. The
// copy has no write access to the drive, including after a guest exits.
func (d *Drive) CopyFile(name string) ([]byte, error) {
    key := d.resolve(name)
    _, ok := d.files[key]

    if !ok || !strings.HasPrefix(key, "C:\\") {
        return nil, fmt.Errorf("file unavailable on virtual C: %q", name)
    }

    return d.CopyVolumeFile(key)
}

// CopyVolumeFile returns a read-only copy from C: or any explicitly
// mounted virtual drive. It never accesses a host pathname.
func (d *Drive) CopyVolumeFile(name string) ([]byte, error) {
    key := d.resolve(name)
    _, ok := d.files[key]

    if !ok {
        return nil, fmt.Errorf("virtual file unavailable: %q", name)
    }

    file := d.extent(key)
    data := make([]byte, file.length)
    _, err := io.ReadFull(io.NewSectionReader(file.source, 0, int64(file.length)), data)

    return data, err
}

// FileSizes returns named virtual files with byte counts for the host
// workspace browser. It does not copy or expose host files.
func (d *Drive) FileSizes() map[string]int64 {
    sizes := make(map[string]int64, len(d.files))

    for name := range d.files {
        sizes[name] = int64(d.fileSize(name))
    }

    return sizes
}

// Names returns a sorted snapshot of canonical paths for the virtual picker.
func (d *Drive) Names() []string {
    var names []string

    for name := range d.files {
        names = append(names, name)
    }

    sort.Strings(names)

    return names
}

// openRegularFile validates the access and sharing modes of DosOpen and DosOpenL.
// It writes the guest handle and action and returns the OS/2 status. A missing
// file or directory reports an invalid action and leaves no usable handle.
func (m *Machine) openRegularFile(name string, p params) int {
    if p[1] == nullPointer || p[2] == nullPointer {
        return rcInvalidParameter
    }

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) || !m.guestBuffer(p[2], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    mode := p[6]
    share := mode & openShareMask

    if mode & openAccessMask > openAccessReadWrite ||
        share < openShareDenyReadWrite || share > openShareDenyNone {
        m.words(p[1], 0)

        return rcInvalidAccess
    }

    slot := m.availableHandle(firstFileHandle)

    if slot == nullHandle {
        return rcTooManyOpenFiles
    }

    rc, handle, action := m.Drive.openSized(name, p[5], mode, p[3])

    if rc == rcOK && slot != handle {
        m.Drive.handles[slot] = m.Drive.handles[handle]

        delete(m.Drive.handles, handle)

        handle = slot
    }

    if rc == rcOK && (action == fileCreated || action == fileTruncated) {
        key := m.Drive.handles[handle].key
        entry := m.Drive.metadata[key]
        entry.attributes |= p[4] & fileMutable
        m.Drive.metadata[key] = entry
    }

    if rc == rcPathNotFound || rc == rcOpenFailed || rc == rcNotReady {
        action = fileActionFailed
    }

    m.words(p[1], handle)
    m.words(p[2], action)

    return rc
}

// open implements the existing-file and missing-file actions of DosOpen.
// Results are the OS/2 status, handle and action taken. Handles 0–2 are reserved.
func (d *Drive) open(name string, flags, mode int) (int, int, int) {
    return d.openSized(name, flags, mode, 0)
}

// openSized returns the OS/2 status, handle and action for a private file.
// Only creation and replacement apply the initial byte count. A failed open
// leaves the existing data and handle ownership unchanged.
func (d *Drive) openSized(name string, flags, mode, size int) (int, int, int) {
    if diskettePath(name) {
        return rcNotReady, nullHandle, fileActionFailed
    }

    k := d.resolve(name)

    serviceImage := d.systemImages[k] != nil

    if protectedFileName(k) && !serviceImage {
        return rcAccessDenied, nullHandle, fileActionFailed
    }

    readOnly := k != "" && (!d.writablePath(k) || d.metadata[k].attributes & fileReadOnly != 0)

    if k == "" || d.dirs[k] ||
        readOnly && (mode & fileAccessBits != openAccessReadOnly || flags & openActionReplaceIfExists != 0) {
        return rcAccessDenied, 0, 0
    }

    if len(d.handles) >= maxOpenFiles {
        return rcTooManyOpenFiles, 0, 0
    }

    action := fileExisted

    if _, ok := d.files[k]; !ok && !serviceImage {
        if !d.dirs[parentDir(k)] {
            return rcPathNotFound, 0, 0
        }

        if flags & openActionCreateIfNew == 0 {
            //callers use ERROR_OPEN_FAILED to retry with OPEN_ACTION_CREATE_IF_NEW
            return rcOpenFailed, 0, 0
        }

        if !d.writablePath(k) {
            return rcAccessDenied, 0, 0
        }

        action = fileCreated
    } else if flags & openActionReplaceIfExists != 0 {
        if mode & fileAccessBits == 0 {
            return rcAccessDenied, 0, 0
        }

        action = fileTruncated
    } else if flags & openActionOpenIfExists == 0 {
        return rcOpenFailed, 0, 0
    }

    //check both directions of sharing before truncating existing data
    if action != fileCreated {
        for existing := range d.openFiles() {
            if existing.key == k && (deniesAccess(existing.state, mode) || deniesAccess(mode, existing.state)) {
                return rcSharingViolation, nullHandle, fileActionFailed
            }
        }
    }

    if action != fileExisted {
        if !d.fits(k, size) {
            return rcDiskFull, 0, 0
        }

        if err := d.replaceContents(k, size); err != nil {
            return rcDiskFull, 0, 0
        }

        d.metadata[k] = newFileMetadata(fileArchived)
    }

    h := firstFileHandle

    for d.handles[h] != nil {
        h++
    }

    d.handles[h] = &file{key: k, mode: mode & fileAccessBits, state: mode}

    return 0, h, action
}

// changeFile renames or deletes a closed file on virtual C: only. Mounted
// snapshots are immutable, and no OS/2 path can reach a host operation.
func (d *Drive) changeFile(name, dest string, move bool) int {
    if diskettePath(name) || move && diskettePath(dest) {
        return rcNotReady
    }

    key := d.resolve(name)

    if !d.writablePath(key) || d.dirs[key] ||
        !move && d.metadata[key].attributes & fileReadOnly != 0 {
        return rcAccessDenied
    }

    b, ok := d.files[key]

    if !ok {
        return rcFileNotFound
    }

    for f := range d.openFiles() {
        if f.key == key {
            return rcSharingViolation
        }
    }

    if move {
        target := d.resolve(dest)

        if !d.writableFile(target) || target[0] != key[0] {
            return rcAccessDenied
        }

        if !d.dirs[parentDir(target)] {
            return rcPathNotFound
        }

        if _, exists := d.files[target]; exists {
            return rcAccessDenied
        }

        d.files[target] = b

        if file := d.large[key]; file != nil {
            d.large[target] = file

            delete(d.large, key)
        }

        d.metadata[target] = d.metadata[key]

        if attributes := d.ea[key]; attributes != nil {
            d.ea[target] = attributes
        }
    }

    d.dropBacking(key)
    delete(d.ea, key)
    delete(d.metadata, key)
    delete(d.files, key)

    return 0
}
