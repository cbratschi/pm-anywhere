package program

import (
    "path/filepath"
)

// Destination receives a private copy of a selected file under its base name.
type Destination interface {
    Put(string, []byte) (string, error)
}

// Import only accepts a host-selected path, never a path obtained from a guest.
func Import(dst Destination, path string) (string, error) {
    data, err := ReadFile(path)

    if err != nil {
        return "", err
    }

    return dst.Put(filepath.Base(path), data)
}
