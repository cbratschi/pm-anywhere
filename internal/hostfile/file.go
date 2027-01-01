// Package hostfile backs large native guest files with private, temporary
// storage. Only an explicit host selection may supply a source descriptor.
package hostfile

import (
    "bytes"
    "errors"
    "fmt"
    "io"
    "math"
    "os"
    "time"

    "pmanywhere/internal/drivequota"
)

// MemoryBytes is a threshold for switching to disk on native hosts.
// Targets without a private filesystem keep their original input budget.
const MemoryBytes = drivequota.FileBytes

// OnDisk reports whether to keep this many bytes outside the Go heap.
func OnDisk(size int) bool {
    return Native && size > MemoryBytes
}

// Space reports total volume bytes and the free bytes available to this
// process after any filesystem reservations or account quotas.
type Space struct {
    Total int
    Free  int
}

// New creates empty private storage, optionally with a sparse zero tail.
// There is no path derived from a guest name. The caller owns the file.
func New(size int) (*os.File, error) {
    f, err := temporary()

    if err != nil {
        return nil, err
    }

    if size > 0 {
        if err := f.Truncate(int64(size)); err != nil {
            f.Close()

            return nil, err
        }
    }

    return f, nil
}

// CopyAt copies size bytes from offset zero to the indicated destination
// offset. The target range must be empty or zero-filled. Preserve holes
// on filesystems that can enumerate source extents.
func CopyAt(dst *os.File, offset int, src io.ReaderAt, size int) error {
    if reader, ok := src.(*bytes.Reader); ok && OnDisk(size) {
        if reader.Size() < int64(size) {
            return io.ErrUnexpectedEOF
        }

        return copyBlocks(dst, offset, reader, size)
    }

    if f, ok := src.(*os.File); ok {
        if done, err := copySparse(dst, offset, f, size); done || err != nil {
            return err
        }
    }

    return copyRange(dst, int64(offset), src, 0, int64(size))
}

// copyBlocks skips zero-filled runs in a mapped snapshot when the source
// descriptor is no longer available. The destination was zero-initialized.
func copyBlocks(dst *os.File, offset int, src io.ReaderAt, size int) error {
    const block = 64 << 10 // Amortize syscalls without reading a complete file into memory.

    var zero [block]byte

    buffer := make([]byte, block)

    for pos := 0; pos < size; {
        chunk := buffer[:min(size - pos, len(buffer))]

        if _, err := src.ReadAt(chunk, int64(pos)); err != nil {
            return err
        }

        if !bytes.Equal(chunk, zero[:len(chunk)]) {
            if _, err := dst.WriteAt(chunk, int64(offset + pos)); err != nil {
                return err
            }
        }

        pos += len(chunk)
    }

    return nil
}

// Equal compares an open regular file with a complete frozen view. A
// length change or a concurrent write invalidates the comparison.
func Equal(file *os.File, expected []byte) (bool, error) {
    before, err := file.Stat()

    if err != nil {
        return false, err
    }

    if !before.Mode().IsRegular() || before.Size() != int64(len(expected)) {
        return false, nil
    }

    const block = 64 << 10 // Bounded comparison window for arbitrary file lengths.

    buffer := make([]byte, min(block, len(expected)))

    for pos := 0; pos < len(expected); {
        chunk := buffer[:min(len(expected) - pos, len(buffer))]

        if _, err := file.ReadAt(chunk, int64(pos)); err != nil {
            return false, err
        }

        if !bytes.Equal(expected[pos:pos + len(chunk)], chunk) {
            return false, nil
        }

        pos += len(chunk)
    }

    after, err := file.Stat()

    if err != nil {
        return false, err
    }

    return before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()), nil
}

// WriteSnapshot publishes a private byte snapshot to an empty staging
// file. Avoid materializing long zero runs in persistent recovery copies.
func WriteSnapshot(file *os.File, data []byte) error {
    if !OnDisk(len(data)) {
        _, err := file.Write(data)

        return err
    }

    if err := file.Truncate(int64(len(data))); err != nil {
        return err
    }

    return copyBlocks(file, 0, bytes.NewReader(data), len(data))
}

// copyRange streams a known extent and fails on short reads or writes.
// Neither descriptor's current offset participates in the transfer.
func copyRange(dst *os.File, offset int64, src io.ReaderAt, start, size int64) error {
    n, err := io.Copy(io.NewOffsetWriter(dst, offset), io.NewSectionReader(src, start, size))

    if err == nil && n != size {
        return io.ErrUnexpectedEOF
    }

    return err
}

// Scope holds read-only mappings for one host operation. Close it only
// after the last consumer of every borrowed slice has finished. A scope
// is single-threaded and its zero value is ready for use.
type Scope struct {
    views [][]byte
}

// Close releases all address ranges and invalidates every borrowed slice.
func (s *Scope) Close() error {
    var result error

    for _, view := range s.views {
        if err := unmap(view); err != nil {
            result = errors.Join(result, err)
        }
    }

    s.views = nil

    return result
}

// Retain removes views absent from every live snapshot after a checkpoint.
// Tables must contain whole views. A retained mapping's storage is private
// and cannot be shared by another snapshot except through a slice copy.
func (s *Scope) Retain(tables ...map[string][]byte) {
    if len(s.views) == 0 {
        return
    }

    live := make(map[*byte]bool)

    for _, table := range tables {
        for _, data := range table {
            if OnDisk(len(data)) {
                live[&data[0]] = true
            }
        }
    }

    kept := s.views[:0]

    for _, view := range s.views {
        if live[&view[0]] || unmap(view) != nil {
            kept = append(kept, view)
        }
    }

    clear(s.views[len(kept):])

    s.views = kept
}

// Snapshot freezes exactly size bytes before mapping them. A later host
// truncate cannot invalidate the mapping or fault the guest process.
func (s *Scope) Snapshot(src io.ReaderAt, size int) ([]byte, error) {
    if size < 0 || (!Native || s == nil) && size > MemoryBytes {
        return nil, fmt.Errorf("file exceeds the portable input budget")
    }

    if !OnDisk(size) {
        data := make([]byte, size)
        _, err := io.ReadFull(io.NewSectionReader(src, 0, int64(size)), data)

        return data, err
    }

    f, err := New(size)

    if err != nil {
        return nil, err
    }

    defer f.Close()

    if err := CopyAt(f, 0, src, size); err != nil {
        return nil, err
    }

    view, err := mapReadOnly(f, size)

    if err != nil {
        return nil, err
    }

    s.views = append(s.views, view)

    return view, nil
}

// Read captures a regular file, checking for length or timestamp changes
// while copying. The caller owns the descriptor and must close it.
func (s *Scope) Read(f *os.File) ([]byte, time.Time, error) {
    info, err := f.Stat()

    if err != nil {
        return nil, time.Time{}, err
    }

    if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > math.MaxInt {
        return nil, time.Time{}, fmt.Errorf("expected a regular file addressable on this host")
    }

    data, err := s.Snapshot(f, int(info.Size()))

    if err != nil {
        return nil, time.Time{}, err
    }

    if err := CheckSource(f, info); err != nil {
        return nil, time.Time{}, err
    }

    return data, info.ModTime().Local(), nil
}

// CheckSource rejects a change in file size or timestamp between the
// original stat and the completion of an immutable guest snapshot.
func CheckSource(f *os.File, info os.FileInfo) error {
    after, err := f.Stat()

    if err != nil {
        return err
    }

    if info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
        return fmt.Errorf("file changed during capture")
    }

    return nil
}

// Open reads a host-selected regular file into this scope.
func (s *Scope) Open(path string) ([]byte, error) {
    f, err := os.Open(path)

    if err != nil {
        return nil, err
    }

    defer f.Close()

    data, _, err := s.Read(f)

    return data, err
}
