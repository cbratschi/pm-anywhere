//go:build (darwin || linux) && (amd64 || arm64)

package hostfile

import (
    "errors"
    "io"
    "math"
    "os"

    "golang.org/x/sys/unix"
)

// Native enables file-backed storage on supported 64-bit hosts.
const Native = true

// Usage queries the volume containing an explicitly selected host directory.
func Usage(directory string) (Space, error) {
    var stat unix.Statfs_t

    if err := unix.Statfs(directory, &stat); err != nil {
        return Space{}, err
    }

    unit := uint64(stat.Bsize)

    if unit == 0 {
        return Space{}, os.ErrInvalid
    }

    limit := math.MaxInt / unit
    total := min(stat.Blocks, limit)
    free := min(stat.Bavail, total)

    return Space{Total: int(total * unit), Free: int(free * unit)}, nil
}

// temporary removes the private file's name before writing guest data.
// The kernel reclaims it when the last descriptor and mapping close.
func temporary() (*os.File, error) {
    f, err := os.CreateTemp("", "pm-drive-*")

    if err != nil {
        return nil, err
    }

    if err := os.Remove(f.Name()); err != nil {
        f.Close()

        return nil, err
    }

    return f, nil
}

// copySparse copies allocated extents of a regular file. An unsupported
// extent query falls back to a streamed copy. Restore the caller's offset.
func copySparse(dst *os.File, offset int, src *os.File, size int) (bool, error) {
    before, err := src.Seek(0, io.SeekCurrent)

    if err != nil {
        return false, nil
    }

    defer src.Seek(before, io.SeekStart)

    end := int64(size)

    for pos := int64(0); pos < end; {
        start, err := src.Seek(pos, unix.SEEK_DATA)

        if errors.Is(err, unix.ENXIO) {
            info, statErr := src.Stat()

            if statErr != nil {
                return false, statErr
            }

            if info.Size() < end {
                return false, io.ErrUnexpectedEOF
            }

            return true, nil
        }

        if err != nil || start < pos {
            return false, nil
        }

        if start >= end {
            return true, nil
        }

        hole, err := src.Seek(start, unix.SEEK_HOLE)

        if err != nil || hole <= start {
            return false, nil
        }

        pos = min(hole, end)

        if err := copyRange(dst, int64(offset) + start, src, start, pos - start); err != nil {
            return false, err
        }
    }

    return true, nil
}

// mapReadOnly maps a complete private snapshot with no execute permission.
func mapReadOnly(file *os.File, size int) ([]byte, error) {
    return unix.Mmap(int(file.Fd()), 0, size, unix.PROT_READ, unix.MAP_PRIVATE)
}

// unmap releases one complete mapped range.
func unmap(data []byte) error {
    return unix.Munmap(data)
}
