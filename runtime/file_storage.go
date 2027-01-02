package pm

import (
    "bytes"
    "fmt"
    "io"
    "math"
    "os"
    "strings"

    "pmanywhere/internal/hostfile"
)

// diskFile is the private backing of a large virtual file. Its directory
// entry remains in Drive.files, with no corresponding Go byte array.
type diskFile struct {
    stream *os.File
    length int
}

// fileExtent describes the part of one source copied to a new guest file.
// File resize and append may leave the rest as an unallocated zero tail.
type fileExtent struct {
    source io.ReaderAt
    length int
}

// fileSize returns the logical length without reading the file's pages.
func (d *Drive) fileSize(key string) int {
    if file := d.large[key]; file != nil {
        return file.length
    }

    return len(d.fileData(key))
}

// extent borrows the current contents for a synchronous read or copy.
func (d *Drive) extent(key string) fileExtent {
    if file := d.large[key]; file != nil {
        return fileExtent{file.stream, file.length}
    }

    data := d.fileData(key)

    return fileExtent{bytes.NewReader(data), len(data)}
}

// fileView returns ordinary guest bytes or a private, read-only snapshot
// of a disk-backed file. The caller owns the lifetime of any mapping.
func (d *Drive) fileView(key string, views *hostfile.Scope) ([]byte, error) {
    if file := d.large[key]; file != nil {
        return views.Snapshot(file.stream, file.length)
    }

    return d.fileData(key), nil
}

// releaseStorage closes only files not retained by the next table. A
// directory copy stages replacements without disturbing the original tree.
func releaseStorage(previous, next map[string]*diskFile) {
    for key, file := range previous {
        if next[key] != file {
            file.stream.Close()
        }
    }
}

// Close releases temporary native files after the last process using this
// drive exits. Guest processes sharing the same disk do not own it.
func (d *Drive) Close() {
    if d.borrowed {
        return
    }

    releaseStorage(d.large, nil)
    clear(d.large)
}

// dropBacking releases a replaced large file unless a transaction still
// needs its original bytes for rollback.
func (d *Drive) dropBacking(key string) {
    if file := d.large[key]; file != nil {
        if !d.staging {
            file.stream.Close()
        }

        delete(d.large, key)
    }
}

// replaceContents prepares a complete replacement before publishing it.
// Source descriptors can include the old destination. Unwritten bytes
// read as zero, even after truncating and extending a previous file.
func (d *Drive) replaceContents(key string, size int, sources ...fileExtent) error {
    data, backing, err := stageContents(size, sources)

    if err != nil {
        return err
    }

    d.publishContents(key, data, backing)

    return nil
}

// publishContents takes ownership of an already verified replacement.
// An entry has either in-memory bytes or a private backing file.
func (d *Drive) publishContents(key string, data []byte, backing *diskFile) {
    d.dropBacking(key)

    if backing != nil {
        d.large[key] = backing
    }

    d.files[key] = data
}

// stageContents copies all source extents without affecting the current
// file. The caller must either publish or close a returned backing file.
func stageContents(size int, sources []fileExtent) ([]byte, *diskFile, error) {
    if hostfile.OnDisk(size) {
        stream, err := hostfile.New(size)

        if err != nil {
            return nil, nil, err
        }

        offset := 0

        for _, part := range sources {
            if err := hostfile.CopyAt(stream, offset, part.source, part.length); err != nil {
                stream.Close()

                return nil, nil, err
            }

            offset += part.length
        }

        return nil, &diskFile{stream: stream, length: size}, nil
    }

    data := make([]byte, size)
    offset := 0

    for _, part := range sources {
        reader := io.NewSectionReader(part.source, 0, int64(part.length))

        if _, err := io.ReadFull(reader, data[offset:offset + part.length]); err != nil {
            if err == io.EOF {
                err = io.ErrUnexpectedEOF
            }

            return nil, nil, err
        }

        offset += part.length
    }

    return data, nil, nil
}

// resize changes a regular file's logical length, promoting to native
// storage when needed. A truncation that fits in memory releases its file.
func (d *Drive) resize(key string, size int) int {
    if !d.fits(key, size) {
        return rcDiskFull
    }

    if file := d.large[key]; file != nil {
        if !hostfile.OnDisk(size) {
            if err := d.replaceContents(key, size, fileExtent{file.stream, size}); err != nil {
                return rcReadFault
            }

            return rcOK
        }

        if file.length != size {
            if err := file.stream.Truncate(int64(size)); err != nil {
                return rcDiskFull
            }

            file.length = size
        }

        return rcOK
    }

    if hostfile.OnDisk(size) {
        if err := d.replaceContents(key, size, d.extent(key)); err != nil {
            return rcDiskFull
        }

        return rcOK
    }

    const shrinkRatio = 2 // Release the backing array after a substantial truncation.

    data := d.files[key]

    if size > len(data) {
        data = append(data, make([]byte, size - len(data))...)
    } else if size < len(data) / shrinkRatio {
        data = bytes.Clone(data[:size])
    }

    d.files[key] = data[:size]

    return rcOK
}

// VolumeFile resolves an existing file to its absolute guest name.
// A directory or absent file returns an empty string.
func (d *Drive) VolumeFile(name string) string {
    key := d.resolve(name)

    if _, ok := d.files[key]; !ok {
        return ""
    }

    return key
}

// SnapshotFileIn returns a private copy for a host preview, comparison
// or archive. Large files use a read-only mapping valid until views closes.
func (d *Drive) SnapshotFileIn(name string, views *hostfile.Scope) ([]byte, error) {
    key := d.VolumeFile(name)

    if key == "" {
        return nil, fmt.Errorf("virtual file unavailable: %q", name)
    }

    source := d.extent(key)

    return views.Snapshot(source.source, source.length)
}

// WriteFileTo exports a selected file without allocating a second image.
// No guest path is ever used as a host filename.
func (d *Drive) WriteFileTo(name string, dst io.Writer) error {
    key := d.resolve(name)

    if _, exists := d.files[key]; !exists {
        return fmt.Errorf("virtual file unavailable: %q", name)
    }

    file := d.extent(key)
    length := int64(file.length)
    written, err := io.Copy(dst, io.NewSectionReader(file.source, 0, length))

    if err == nil && written != length {
        return io.ErrUnexpectedEOF
    }

    return err
}

// SetFileSystem selects the OS/2 attachment name and allocation units
// before execution. It does not format, convert or relabel a host disk.
func (d *Drive) SetFileSystem(name string) error {
    name = strings.ToUpper(name)

    switch name {
        case JFS, HPFS:
            previous := d.filesystem
            d.filesystem = name

            if d.limit != NoDiskLimit && d.writableAllocationExcept("") > d.limit {
                d.filesystem = previous

                return fmt.Errorf("allocation units exceed the disk limit")
            }

            return nil

        default:
            return fmt.Errorf("expected JFS or HPFS, got %q", name)
    }
}

// NoDiskLimit leaves the writable capacity at the host or portable default.
// The zero value is independent of whether a host option uses bytes or MiB.
const NoDiskLimit = 0

// SetDiskLimit sets an optional shared byte budget for writable volumes.
// Zero leaves native storage limited by the available host space. Changing
// the limit never discards existing data or enlarges the browser budget.
func (d *Drive) SetDiskLimit(limit int) error {
    if limit < 0 || limit != NoDiskLimit && limit < d.writableAllocationExcept("") {
        return fmt.Errorf("disk limit is smaller than the writable guest files")
    }

    d.limit = limit

    return nil
}

// SetVolumeDirectory selects the host filesystem used for a volume's
// capacity queries. Only trusted host code can set this directory. The
// guest cannot access the path or use it to open files.
func (d *Drive) SetVolumeDirectory(letter, directory string) error {
    if !hostfile.Native || len(letter) != 1 || letter[0] < 'C' || letter[0] > 'Z' || directory == "" {
        return fmt.Errorf("invalid host volume selection")
    }

    if _, err := hostfile.Usage(directory); err != nil {
        return err
    }

    d.space[letter[0]] = func() (hostfile.Space, error) {
        return hostfile.Usage(directory)
    }

    return nil
}

// volumeSpace uses bytes available to this account, never privileged
// reserved blocks. A quota is shared across C: and writable mounts.
func (d *Drive) volumeSpace(letter byte) (hostfile.Space, error) {
    writable := d.Writable(string(letter))

    var space hostfile.Space

    if hostfile.Native {
        query := d.space[letter]

        if query == nil {
            query = temporarySpace
        }

        measured, err := query()

        if err != nil {
            return hostfile.Space{}, err
        }

        space = measured
    } else {
        used := d.writableAllocationExcept("")

        if !writable {
            used = 0

            for key, data := range d.files {
                if key[0] == letter {
                    used += d.allocatedBytes(len(data))
                }
            }
        }

        space.Total = fixedCapacity + d.scratch
        space.Free = max(0, space.Total - used)
    }

    if writable && d.limit != NoDiskLimit {
        space.Total = min(space.Total, d.limit)
        space.Free = min(space.Free, max(0, d.limit - d.writableAllocationExcept("")))
    }

    return space, nil
}

// temporarySpace describes the filesystem used for a transient session.
func temporarySpace() (hostfile.Space, error) {
    return hostfile.Usage(os.TempDir())
}

// fits checks logical growth in guest allocation units. Replacing existing
// data only consumes the extra units and shrinking works even on a full disk.
func (d *Drive) fits(name string, n int) bool {
    const maxLength = math.MaxInt - (diskBlockBytes - 1) // Leave room to round up a partial allocation unit.

    if n < 0 || n > maxLength || !hostfile.Native && n > max(maxFile, d.scratch) {
        return false
    }

    if _, ok := d.files[name]; !ok && len(d.files) >= maxDriveFiles {
        return false
    }

    growth := d.allocatedBytes(n) - d.allocatedBytes(d.fileSize(name))

    if growth <= 0 {
        return true
    }

    space, err := d.volumeSpace(name[0])

    return err == nil && growth <= space.Free
}
