package program

import (
    "archive/zip"
    "bytes"
    "fmt"
    "strings"
    "time"
)

// ArchiveTree keeps the bytes, local modification times and OS/2 FEA2LISTs
// of a ZIP subtree together. Relative names use forward slashes.
type ArchiveTree struct {
    Entries    map[string][]byte
    Times      ModuleTimes
    Attributes map[string][]byte
}

// ArchiveTarget installs only new private directories on a virtual drive.
type ArchiveTarget interface {
    AddArchiveFolder(string, map[string][]byte, map[string][]byte) (string, error)
    SetModified(string, time.Time)
}

// Install adds a validated tree below a fresh C: directory. An empty result
// with no error indicates that the destination was already occupied.
func (tree ArchiveTree) Install(dst ArchiveTarget, name string) (string, error) {
    root, err := dst.AddArchiveFolder(name, tree.Entries, tree.Attributes)

    if err != nil || root == "" {
        return root, err
    }

    for path, modified := range tree.Times {
        dst.SetModified(root + "\\" + strings.ReplaceAll(path, "/", "\\"), modified)
    }

    return root, nil
}

// ReadZIPFolder reads a data-only or application ZIP as a directory without
// selecting or executing a program. Reject malformed entries as a unit.
func ReadZIPFolder(data []byte) (ArchiveTree, error) {
    if len(data) > maxFile {
        return ArchiveTree{}, fmt.Errorf("ZIP exceeds the guest input limit")
    }

    reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

    if err != nil {
        return ArchiveTree{}, err
    }

    return archiveTree(data, reader, "")
}

// ApplicationTree returns the directory containing the selected executable.
// A standalone LX has no archive tree.
func ApplicationTree(data []byte, member string) (ArchiveTree, error) {
    z, folder, _, err := applicationZIP(data, member)

    if err != nil || z == nil {
        return ArchiveTree{}, err
    }

    return archiveTree(data, z, folder)
}

// archiveTree validates the entire subtree before returning any entries.
func archiveTree(archive []byte, z *zip.Reader, folder string) (ArchiveTree, error) {
    files, times, err := readDirectory(z, folder)

    if err != nil {
        return ArchiveTree{}, err
    }

    attributes, err := archiveAttributes(archive, z, folder, files, times)

    if err != nil {
        return ArchiveTree{}, err
    }

    return ArchiveTree{Entries: files, Times: times, Attributes: attributes}, nil
}

// archiveAttributes decodes attributes only for selected members. A separate
// aggregate input limit prevents an archive of highly compressed lists from
// allocating up to 64 KiB for every otherwise empty entry.
func archiveAttributes(
    archive []byte,
    z *zip.Reader,
    folder string,
    files map[string][]byte,
    times ModuleTimes,
) (map[string][]byte, error) {
    if z == nil {
        return nil, nil
    }

    remaining := maxFile
    attributes := make(map[string][]byte)

    for _, file := range z.File {
        name := strings.ReplaceAll(file.Name, "\\", "/")

        if len(name) <= len(folder) || !strings.EqualFold(name[:len(folder)], folder) {
            continue
        }

        relative := name[len(folder):]

        if files == nil {
            if _, selected := times[relative]; !selected {
                continue
            }
        } else if _, selected := files[strings.ToUpper(relative)]; !selected {
            continue
        }

        list, err := readZIPAttributes(archive, file)

        if err != nil {
            return nil, fmt.Errorf("ZIP attributes for %q: %w", relative, err)
        }

        if len(list) == 0 {
            continue
        }

        key := strings.ToUpper(strings.TrimSuffix(relative, "/"))
        remaining -= len(list)

        if remaining < 0 || attributes[key] != nil {
            return nil, fmt.Errorf("duplicate or oversized ZIP attributes for %q", relative)
        }

        attributes[key] = list
    }

    return attributes, nil
}

// ApplyMetadata restores original timestamps and binary extended attributes
// after installing the working directory, executable and eligible libraries.
func (c Companions) ApplyMetadata(dst interface {
    ApplyArchiveAttributes(map[string][]byte) error
    SetModified(string, time.Time)
}) error {
    if err := dst.ApplyArchiveAttributes(c.Attributes); err != nil {
        return err
    }

    c.Times.Apply(dst)

    return nil
}

// ImportZIP expands one explicitly selected ZIP into a new C: folder
// matching the archive stem. A collision leaves the existing tree intact.
func ImportZIP(dst ArchiveTarget, name string, data []byte) (string, error) {
    const extension = ".zip"

    if len(name) <= len(extension) || !strings.EqualFold(name[len(name) - len(extension):], extension) ||
        strings.ContainsAny(name, "/\\:") {
        return "", fmt.Errorf("select a ZIP file with a folder name")
    }

    tree, err := ReadZIPFolder(data)

    if err != nil {
        return "", err
    }

    folder := name[:len(name) - len(extension)]
    root, err := tree.Install(dst, folder)

    if err != nil {
        return "", err
    }

    if root == "" {
        return "", fmt.Errorf("C:\\%s already exists", folder)
    }

    return root, nil
}
