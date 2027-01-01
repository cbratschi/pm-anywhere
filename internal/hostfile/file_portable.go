//go:build (!linux && !windows && !darwin) || (!amd64 && !arm64)

package hostfile

import "os"

// Native is false for browsers and hosts without private file mappings.
const Native = false

// Usage keeps portable guest drives independent of the host filesystem.
func Usage(directory string) (Space, error) {
    return Space{}, os.ErrInvalid
}

// temporary refuses to create host files on portable guests.
func temporary() (*os.File, error) {
    return nil, os.ErrInvalid
}

// copySparse is unavailable without native file storage.
func copySparse(dst *os.File, offset int, src *os.File, size int) (bool, error) {
    return false, os.ErrInvalid
}

// mapReadOnly is unreachable on targets with bounded in-memory files.
func mapReadOnly(file *os.File, size int) ([]byte, error) {
    return nil, os.ErrInvalid
}

// unmap has no valid views on portable targets.
func unmap(data []byte) error {
    return os.ErrInvalid
}
