package program

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io"
    "path"
    "strings"
)

// Libraries maps explicitly supplied OS/2 module names to private LX bytes.
// Only leaf names enter the guest linker. No module lookup opens a host path.
type Libraries map[string][]byte

// systemModule reports whether the host supplies this API directly.
func systemModule(name string) bool {
    switch strings.ToUpper(name) {
        case "DOSCALLS.DLL", "DOSCALL1.DLL", "HELPMGR.DLL", "PMWIN.DLL",
            "PMGPI.DLL", "PMMERGE.DLL", "DIVE.DLL", "PMCTLS.DLL", "PMSHAPI.DLL":
            return true
    }

    return false
}

// Add validates a selected DLL and charges it against the virtual file budget.
// Duplicate names are rejected before any guest code can run.
func (libs Libraries) Add(name string, data []byte) error {
    key := strings.ToUpper(name)

    if len(key) <= 4 || len(key) > 255 || !strings.HasSuffix(key, ".DLL") ||
        strings.ContainsAny(key, "/\\:\x00") || libs[key] != nil || systemModule(key) {
        return fmt.Errorf("invalid or duplicate application DLL %q", name)
    }

    size := len(data)

    for _, b := range libs {
        size += len(b)
    }

    if len(data) == 0 || len(data) > maxFile || size > maxFile || len(libs) >= 32 {
        return fmt.Errorf("application DLLs must fit in 16 MiB and 32 modules")
    }

    libs[key] = data

    return nil
}

// ArchiveLibraries collects application DLLs beside the executable selected
// by Decode. Subdirectories, system modules and links are never searched.
func ArchiveLibraries(archive []byte, member string) (Libraries, error) {
    libs := Libraries{}

    if !bytes.HasPrefix(archive, []byte("PK")) {
        return libs, nil
    }

    z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))

    if err != nil {
        return nil, err
    }

    if member == "" {
        for _, f := range z.File {
            if strings.EqualFold(path.Ext(f.Name), ".exe") {
                member = f.Name

                break
            }
        }
    }

    dir, _ := path.Split(strings.ReplaceAll(member, "\\", "/"))
    remaining := maxFile

    for _, f := range z.File {
        folder, file := path.Split(strings.ReplaceAll(f.Name, "\\", "/"))

        if !strings.EqualFold(folder, dir) ||
            !strings.EqualFold(path.Ext(file), ".dll") ||
            !f.Mode().IsRegular() {
            continue
        }

        if systemModule(file) {
            continue
        }

        if f.UncompressedSize64 > uint64(remaining) {
            return nil, fmt.Errorf("application DLLs exceed 16 MiB")
        }

        data, err := readLibrary(f, remaining)

        if err != nil {
            return nil, err
        }

        if err := libs.Add(file, data); err != nil {
            return nil, err
        }

        remaining -= len(data)
    }

    return libs, nil
}

// readLibrary verifies an application module's ZIP checksum before linking.
func readLibrary(f *zip.File, limit int) ([]byte, error) {
    r, err := f.Open()

    if err != nil {
        return nil, err
    }

    defer r.Close()

    return io.ReadAll(io.LimitReader(r, int64(limit)+1))
}
