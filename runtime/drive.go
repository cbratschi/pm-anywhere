package pm

import (
    "fmt"
    "path"
    "sort"
    "strings"
    "time"
)

// Drive is a writable, in-memory C: and optional read-only snapshots. Paths never
// reach os.Open. A drive belongs to a single machine and is not concurrent.
type Drive struct {
    // OutputClosed optionally observes the virtual path when a writable
    // handle closes a nonempty file. It runs synchronously after DosClose.
    OutputClosed func(string)

    scratch int               // Extra volatile bytes reserved for sessions with virtual benchmark media.
    ea      map[string][]byte // Packed FEA2 lists owned by the virtual C: drive.
    files   map[string][]byte
    dirs    map[string]bool
    current byte
    mask    int
    cwd     map[byte]string
    handles map[int]*file
}

// file tracks the access mode and seek position of a single open handle.
// Two opens of the same name share storage and keep independent offsets.
type file struct {
    key   string
    pos   int
    mode  int
    locks []fileLock // Closing the handle also releases these guest byte ranges.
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

        for _, other := range m.Drive.handles {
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

// NewDrive creates an empty, volatile C: drive with no host mounts.
func NewDrive() *Drive {
    return &Drive{
        files:   make(map[string][]byte),
        dirs:    map[string]bool{"C:\\": true},
        current: 'C',
        mask:    4,
        cwd:     make(map[byte]string),
        handles: make(map[int]*file),
    }
}

// systemFiles describes the volatile boot drive. The host never executes
// guest startup scripts or imports configuration from the host system.
var systemFiles = map[string]string{
    "C:\\CONFIG.SYS":   "REM PM Anywhere\r\nSET PATH=C:\\\r\n",
    "C:\\STARTUP.CMD":  "@ECHO OFF\r\nREM PM Anywhere\r\n",
    "C:\\AUTOEXEC.BAT": "@ECHO OFF\r\nREM PM Anywhere DOS startup\r\n",
}

// Documents lists selectable paths in the host picker, excluding this
// executable and unchanged startup files. Guest enumeration sees all files.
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

    if len(s) > 231 {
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

// fits checks both the individual file limit and the whole-drive quota.
// Replacing a file must only charge its new size once.
func (d *Drive) fits(name string, n int) bool {
    if n < 0 || n > max(maxFile, d.scratch) {
        return false
    }

    if _, ok := d.files[name]; !ok && len(d.files) >= 128 {
        return false
    }

    for k, b := range d.files {
        if k != name {
            n += len(b)
        }
    }

    return n <= 2 * maxFile + d.scratch
}

// Put copies b into the drive and returns its canonical OS/2 path.
// It refuses to replace an open file. Callers retain ownership of b.
func (d *Drive) Put(name string, b []byte) (string, error) {
    k := d.resolve(name)

    if k == "" || k[0] != 'C' || d.dirs[k] || len(b) > maxFile || !d.fits(k, len(b)) {
        return "", fmt.Errorf("invalid virtual path or drive limit exceeded")
    }

    for _, f := range d.handles {
        if f.key == k {
            return "", fmt.Errorf("guest file busy")
        }
    }

    for p := parentDir(k); !d.dirs[p]; p = parentDir(p) {
        if _, exists := d.files[p]; exists {
            return "", fmt.Errorf("file already occupies %s", p)
        }
    }

    for p := parentDir(k); !d.dirs[p]; p = parentDir(p) {
        d.dirs[p] = true
    }

    delete(d.ea, k)

    d.files[k] = append([]byte{}, b...)

    return k, nil
}

// CopyFile snapshots a named virtual C: file for explicit host export. The
// copy has no write access to the drive, including after a guest exits.
func (d *Drive) CopyFile(name string) ([]byte, error) {
    key := d.resolve(name)
    data, ok := d.files[key]

    if !ok || !strings.HasPrefix(key, "C:\\") {
        return nil, fmt.Errorf("file unavailable on virtual C: %q", name)
    }

    return append([]byte{}, data...), nil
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
    if p[1] == 0 || p[2] == 0 {
        return rcInvalidParameter
    }

    mode := p[6]
    share := mode & openShareMask

    if mode & openAccessMask > openAccessReadWrite ||
        share < openShareDenyReadWrite || share > openShareDenyNone {
        m.words(p[1], 0)

        return rcInvalidAccess
    }

    rc, handle, action := m.Drive.openSized(name, p[5], mode, p[3])

    if rc == rcPathNotFound || rc == rcOpenFailed {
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
    k := d.resolve(name)

    if k == "" || d.dirs[k] ||
        k[0] != 'C' && (mode & fileAccessBits != 0 || flags & openActionReplaceIfExists != 0) {
        return rcAccessDenied, 0, 0
    }

    if len(d.handles) >= maxOpenFiles {
        return rcTooManyOpenFiles, 0, 0
    }

    action := fileExisted

    if _, ok := d.files[k]; !ok {
        if !d.dirs[parentDir(k)] {
            return rcPathNotFound, 0, 0
        }

        if flags & openActionCreateIfNew == 0 {
            //callers use ERROR_OPEN_FAILED to retry with OPEN_ACTION_CREATE_IF_NEW
            return rcOpenFailed, 0, 0
        }

        if k[0] != 'C' {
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

    if action != fileExisted {
        if !d.fits(k, size) {
            return rcDiskFull, 0, 0
        }

        d.files[k] = make([]byte, size)
    }

    h := firstFileHandle

    for d.handles[h] != nil {
        h++
    }

    d.handles[h] = &file{key: k, mode: mode & fileAccessBits}

    return 0, h, action
}

// fileAPI translates OS/2 handle operations into bounded byte-slice operations.
// Only handles 1 and 2 redirect writes to the guest console buffer.
func (m *Machine) fileAPI(api string, handle, buffer, count, actual int) int {
    if api == "DosWrite" && (handle == 1 || handle == 2) {
        m.output(m.read(buffer, count))
        m.words(actual, count)

        return 0
    }

    drive := m.Drive
    f := drive.handles[handle]

    if f == nil {
        return rcInvalidHandle
    }

    buf := drive.files[f.key]

    switch api {
        case "DosClose":
            delete(drive.handles, handle)

            if drive.OutputClosed != nil && f.mode != openAccessReadOnly && len(buf) != 0 {
                drive.OutputClosed(f.key)
            }

        case "DosSetFilePtr":
            offset, origin := int(int32(buffer)), count

            if origin > 2 {
                return rcInvalidParameter
            }

            pos := [3]int{0, f.pos, len(buf)}[origin] + offset

            if pos < 0 || pos > max(maxFile, drive.scratch) {
                return rcInvalidParameter
            }

            f.pos = pos

            m.words(actual, pos)

        case "DosRead":
            if f.mode == openAccessWriteOnly {
                return rcAccessDenied
            }

            n := min(count, max(0, len(buf) - f.pos))

            if n > 0 {
                m.write(buffer, buf[f.pos:f.pos + n])

                if m.readAllowance > 0 {
                    m.useAllowance(time.Now(), &m.readAllowance)
                }
            }

            f.pos += n

            m.words(actual, n)

        case "DosWrite", "DosSetFileSize":
            if f.mode == openAccessReadOnly {
                return rcAccessDenied
            }

            size := buffer

            if api == "DosWrite" {
                if count < 0 || count > maxFile || count > max(maxFile, drive.scratch) - f.pos {
                    return rcDiskFull
                }

                size = max(len(buf), f.pos + count)
            }

            if !drive.fits(f.key, size) {
                return rcDiskFull
            }

            growing := size > len(buf)

            if growing {
                buf = append(buf, make([]byte, size - len(buf))...)
            } else if size < len(buf) / 2 {
                //a truncated file must release its previous allocation against the drive quota
                buf = append([]byte(nil), buf[:size]...)
            }

            if api == "DosWrite" {
                if count > 0 {
                    uc(memRead(m.handle, uint64(buffer), &buf[f.pos], uintptr(count)))
                }

                f.pos += count

                m.words(actual, count)

                if growing && count > 0 && m.outputWait > 0 {
                    m.extendOutputDeadline(time.Now())
                }
            }

            drive.files[f.key] = buf[:size]
    }

    return 0
}

// resizedFile returns a buffer of the requested length without modifying
// the file table. A large truncation releases backing storage against the
// drive quota. Callers publish the buffer only after a successful transfer.
func (d *Drive) resizedFile(f *file, size int) ([]byte, int) {
    const shrinkRatio = 2 // Copy only when truncation releases more than half the file.

    if !d.fits(f.key, size) {
        return nil, rcDiskFull
    }

    data := d.files[f.key]

    if size > len(data) {
        data = append(data, make([]byte, size - len(data))...)
    } else if size < len(data) / shrinkRatio {
        data = append([]byte(nil), data[:size]...)
    }

    return data[:size], rcOK
}

// changeFile renames or deletes a closed file on virtual C: only. Mounted
// snapshots are immutable, and no OS/2 path can reach a host operation.
func (d *Drive) changeFile(name, dest string, move bool) int {
    key := d.resolve(name)

    if key == "" || key[0] != 'C' || d.dirs[key] {
        return rcAccessDenied
    }

    b, ok := d.files[key]

    if !ok {
        return rcFileNotFound
    }

    for _, f := range d.handles {
        if f.key == key {
            return rcSharingViolation
        }
    }

    if move {
        target := d.resolve(dest)

        if target == "" || target[0] != 'C' || d.dirs[target] {
            return rcAccessDenied
        }

        if !d.dirs[parentDir(target)] {
            return rcPathNotFound
        }

        if _, exists := d.files[target]; exists {
            return rcAccessDenied
        }

        d.files[target] = b

        if attributes := d.ea[key]; attributes != nil {
            d.ea[target] = attributes
        }
    }

    delete(d.ea, key)
    delete(d.files, key)

    return 0
}
