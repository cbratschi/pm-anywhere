package program

import (
    "fmt"
    "io"
    "math"
    "os"
    "path/filepath"
    "strings"
    "time"

    "pmanywhere/internal/hostfile"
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
    return ImportInto(dst, path, "")
}

// ImportPath joins a selected document's base name with an optional
// directory on the virtual drive. Only a relative guest directory is
// accepted. A blank directory preserves the program's usual location.
func ImportPath(directory, name string) (string, error) {
    if directory == "" {
        return name, nil
    }

    relative := strings.ReplaceAll(directory, "\\", "/")

    if !validArchivePath(relative) || !validArchivePath(name) || strings.ContainsAny(name, "/\\") {
        return "", fmt.Errorf("invalid virtual import directory or file name")
    }

    return strings.ReplaceAll(relative, "/", "\\") + "\\" + name, nil
}

// ImportInto copies a host-selected file to the given relative guest
// directory and preserves its timestamp. The directory is used exclusively
// on the virtual drive and never participates in the host file lookup.
func ImportInto(dst Destination, path, directory string) (string, error) {
    name, err := ImportPath(directory, filepath.Base(path))

    if err != nil {
        return "", err
    }

    if target, ok := dst.(streamDestination); ok && hostfile.Native {
        return importRegular(target, path, name)
    }

    data, modified, err := readDatedFile(path)

    if err != nil {
        return "", err
    }

    return putDated(dst, name, data, modified)
}

// streamDestination accepts a snapshot from the explicitly selected file
// descriptor. It retains no host pathname or live view of the source.
type streamDestination interface {
    PutReader(string, io.ReaderAt, int) (string, error)
    SetModified(string, time.Time)
}

// importRegular keeps the source open from stat through the final read.
func importRegular(dst streamDestination, path, name string) (string, error) {
    file, err := os.Open(path)

    if err != nil {
        return "", err
    }

    defer file.Close()

    info, err := file.Stat()

    if err != nil {
        return "", err
    }

    if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > math.MaxInt {
        return "", fmt.Errorf("expected a regular file addressable on this host")
    }

    key, err := dst.PutReader(name, file, int(info.Size()))

    if err != nil {
        return "", err
    }

    dst.SetModified(key, info.ModTime().Local())

    return key, nil
}
