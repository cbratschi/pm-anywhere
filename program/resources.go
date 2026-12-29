package program

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io/fs"
    "path"
    "strings"
    "unicode"

    "pmanywhere/internal/drivequota"
)

// Companions holds private inputs for the selected program. Directory
// excludes the executable and its eligible DLLs, which the loader installs
// separately. A nil directory keeps the normal drive-root layout.
type Companions struct {
    Libraries Libraries
    Times     ModuleTimes
    Directory map[string][]byte
}

// DocumentArgument gives the first imported document a path relative to
// the application's private directory. Programs installed at the root
// can rely on an absolute path when constructing a file picker mask.
// Keep a name containing whitespace together as one OS/2 argument.
func (c Companions) DocumentArgument(name string) string {
    if c.Directory == nil {
        name = "C:\\" + name
    }

    if strings.ContainsAny(name, " \t") {
        return "\"" + name + "\""
    }

    return name
}

// ArchiveInputs selects the directory containing the chosen executable
// when it ships with a sibling WAD. Other programs keep their explicit
// document lists. Files never leave memory. A trailing slash denotes an
// empty directory. An invalid member rejects the whole selection.
func ArchiveInputs(archive []byte, member string) (Companions, error) {
    z, folder, selected, err := applicationZIP(archive, member)

    if err != nil {
        return Companions{}, err
    }

    if z == nil || !hasDataFiles(z, folder, selected) {
        libs, times, err := siblingModules(z, folder, selected)

        if err != nil {
            return Companions{}, err
        }

        return Companions{Libraries: libs, Times: times}, nil
    }

    files, times, err := readDirectory(z, folder)

    if err != nil {
        return Companions{}, err
    }

    delete(files, strings.ToUpper(selected))

    libs := Libraries{}

    for name, data := range files {
        if strings.Contains(name, "/") || path.Ext(name) != ".DLL" || systemModule(name) {
            continue
        }

        if err := libs.Add(name, data); err != nil {
            return Companions{}, err
        }

        delete(files, name)
    }

    return Companions{Libraries: libs, Times: times, Directory: files}, nil
}

// applicationZIP resolves the member selected by Decode. It returns a nil
// reader for non-ZIP inputs and an error for an unreadable archive.
func applicationZIP(archive []byte, member string) (*zip.Reader, string, string, error) {
    if !bytes.HasPrefix(archive, []byte("PK")) {
        return nil, "", "", nil
    }

    z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))

    if err != nil {
        return nil, "", "", err
    }

    if member == "" {
        for _, f := range z.File {
            if strings.EqualFold(path.Ext(f.Name), ".exe") {
                member = f.Name

                break
            }
        }
    }

    dir, selected := path.Split(strings.ReplaceAll(member, "\\", "/"))

    return z, dir, selected, nil
}

// hasDataFiles recognizes a self-contained WAD installation without
// searching other directories or using a specific program name.
func hasDataFiles(z *zip.Reader, folder, selected string) bool {
    found, hasData := false, false

    for _, file := range z.File {
        dir, leaf := path.Split(strings.ReplaceAll(file.Name, "\\", "/"))

        if strings.EqualFold(dir, folder) && file.Mode().IsRegular() {
            found = found || strings.EqualFold(leaf, selected)
            hasData = hasData || strings.EqualFold(path.Ext(leaf), ".wad")
        }
    }

    return found && hasData
}

// readDirectory checks the whole selected subtree before a drive is created.
// A corrupt member, link, duplicate or unsafe name rejects the selection.
// The expanded directory shares the single guest input budget.
func readDirectory(z *zip.Reader, folder string) (map[string][]byte, ModuleTimes, error) {
    const maxEntries = drivequota.Files + drivequota.Directories

    if folder != "" && !validArchivePath(strings.TrimSuffix(folder, "/")) {
        return nil, nil, fmt.Errorf("invalid archive directory %q", folder)
    }

    files := make(map[string][]byte)
    times := make(ModuleTimes)
    remaining := maxFile

    for _, file := range z.File {
        name := strings.ReplaceAll(file.Name, "\\", "/")

        if len(name) <= len(folder) || !strings.EqualFold(name[:len(folder)], folder) {
            continue
        }

        rel := name[len(folder):]
        leaf := strings.TrimSuffix(rel, "/")
        key := strings.ToUpper(leaf)

        if !validArchivePath(leaf) || len(files) >= maxEntries {
            return nil, nil, fmt.Errorf("invalid archive entry or too many entries at %q", name)
        }

        if _, exists := files[key]; exists {
            return nil, nil, fmt.Errorf("duplicate archive member %q", name)
        }

        if _, exists := files[key + "/"]; exists {
            return nil, nil, fmt.Errorf("duplicate archive directory %q", name)
        }

        if file.Mode().IsDir() {
            files[key + "/"] = nil

            continue
        }

        if !file.Mode().IsRegular() || file.UncompressedSize64 > uint64(remaining) {
            return nil, nil, fmt.Errorf("unsupported or oversized archive member %q", name)
        }

        data, err := readLibrary(file, remaining)

        if err != nil {
            return nil, nil, err
        }

        if len(data) > remaining {
            return nil, nil, fmt.Errorf("oversized archive member %q", name)
        }

        files[key] = data
        times[key] = file.Modified
        remaining -= len(data)
    }

    return files, times, nil
}

// validArchivePath rejects absolute paths, parent components, device
// prefixes, wildcards and control characters before reading a ZIP entry.
func validArchivePath(name string) bool {
    return name != "." && fs.ValidPath(name) &&
        !strings.ContainsAny(name, ":*?\"<>|") && strings.IndexFunc(name, unicode.IsControl) < 0
}
