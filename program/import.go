package program

import (
    "path/filepath"
    "time"
)

// Destination receives a private copy of a selected file under its base name.
type Destination interface {
    Put(string, []byte) (string, error)
}

// putDated supplies source metadata to drives that retain it. Data-only
// destinations still receive exactly the original bytes. It returns the
// destination key on success or the error from Put.
func putDated(dst Destination, name string, data []byte, modified time.Time) (string, error) {
    key, err := dst.Put(name, data)

    if err != nil {
        return "", err
    }

    if drive, ok := dst.(interface{ SetModified(string, time.Time) }); ok {
        drive.SetModified(key, modified)
    }

    return key, nil
}

// Import only accepts a host-selected path, never a path obtained from a guest.
func Import(dst Destination, path string) (string, error) {
    data, modified, err := readDatedFile(path)

    if err != nil {
        return "", err
    }

    return putDated(dst, filepath.Base(path), data, modified)
}
