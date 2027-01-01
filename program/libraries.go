package program

import (
    "archive/zip"
    "fmt"
    "io"
    "path"
    "strings"
    "time"

    "pmanywhere/internal/hostfile"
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

    const moduleLimit = 32 // Bound explicit guest modules independently of their size.

    if len(data) == 0 || !validImageSize(data) || !hostfile.Native && size > maxFile || len(libs) >= moduleLimit {
        return fmt.Errorf("invalid application DLL size or too many modules")
    }

    libs[key] = data

    return nil
}

// ArchiveLibraries collects application DLLs beside the executable selected
// by Decode. Subdirectories, system modules and links are never searched.
func ArchiveLibraries(archive []byte, member string) (Libraries, error) {
    libs, _, err := ArchiveModules(archive, member)

    return libs, err
}

// ModuleTimes contains ZIP modification times indexed by guest-relative
// path for selected modules and any private application files.
type ModuleTimes map[string]time.Time

// Apply records ZIP wall times after the modules have been staged.
// DOS timestamps are already local to their source system.
func (times ModuleTimes) Apply(dst interface{ SetModified(string, time.Time) }) {
    for name, modified := range times {
        dst.SetModified(name, modified)
    }
}

// ArchiveModules reads the same modules as ArchiveLibraries and retains
// their modification dates for the virtual drive. Raw inputs have no ZIP dates.
// It returns an error for unreadable ZIP data, invalid DLLs or an oversized set.
func ArchiveModules(archive []byte, member string) (Libraries, ModuleTimes, error) {
    z, folder, selected, err := applicationZIP(archive, member)

    if err != nil {
        return nil, nil, err
    }

    return siblingModules(z, folder, selected)
}

// siblingModules reads the selected program's DLLs and timestamps only.
// A raw executable has no ZIP and starts with an empty library map.
func siblingModules(z *zip.Reader, dir, selected string) (Libraries, ModuleTimes, error) {
    libs := Libraries{}

    if z == nil {
        return libs, nil, nil
    }

    times := ModuleTimes{}
    remaining := maxFile

    for _, f := range z.File {
        folder, file := path.Split(strings.ReplaceAll(f.Name, "\\", "/"))

        if !strings.EqualFold(folder, dir) || !f.Mode().IsRegular() {
            continue
        }

        if strings.EqualFold(file, selected) {
            times[file] = f.Modified

            continue
        }

        if !strings.EqualFold(path.Ext(file), ".dll") || systemModule(file) {
            continue
        }

        if f.UncompressedSize64 > uint64(remaining) {
            return nil, nil, fmt.Errorf("application DLLs exceed 16 MiB")
        }

        data, err := readLibrary(f, remaining)

        if err != nil {
            return nil, nil, err
        }

        if err := libs.Add(file, data); err != nil {
            return nil, nil, err
        }

        times[file] = f.Modified
        remaining -= len(data)
    }

    return libs, times, nil
}

// readLibrary reads one ZIP member through its checksum or returns an
// error. The caller rejects a result longer than limit before using it.
func readLibrary(f *zip.File, limit int) ([]byte, error) {
    r, err := f.Open()

    if err != nil {
        return nil, err
    }

    defer r.Close()

    return io.ReadAll(io.LimitReader(r, int64(limit) + 1))
}
