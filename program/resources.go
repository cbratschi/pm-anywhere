package program

import (
    "archive/zip"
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
    Libraries       Libraries
    Times           ModuleTimes
    Attributes      map[string][]byte // Original FEA2LIST bytes by relative ZIP member.
    Directory       map[string][]byte
    WorkspaceMember string      // Original ZIP path only when a leaf cannot identify a profile.
    programs        []*zip.File // Regular sibling executables from the same selected ZIP folder.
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

        attributes, err := archiveAttributes(archive, z, folder, nil, times)

        if err != nil {
            return Companions{}, err
        }

        return Companions{
            Attributes:      attributes,
            Libraries:       libs,
            Times:           times,
            WorkspaceMember: workspaceMember(z, member),
            programs:        siblingPrograms(z, folder, selected),
        }, nil
    }

    return folderInputs(archive, z, folder, selected, member)
}

// ArchiveFolder selects a complete ZIP subtree even without a WAD. The
// executable and eligible DLLs are installed separately in the same virtual
// working directory. Non-ZIP inputs and missing selections are errors.
func ArchiveFolder(archive []byte, member string) (Companions, error) {
    z, folder, selected, err := applicationZIP(archive, member)

    if err != nil {
        return Companions{}, err
    }

    if z == nil {
        return Companions{}, fmt.Errorf("select a ZIP containing an OS/2 program")
    }

    return folderInputs(archive, z, folder, selected, member)
}

// ArchiveSnapshot reads the selected executable's directory, including
// the executable itself. Plain LX programs have no archive to expose.
// The same bounds and path checks apply as for Open as folder.
func ArchiveSnapshot(archive []byte, member string) (map[string][]byte, ModuleTimes, error) {
    tree, err := ApplicationTree(archive, member)

    return tree.Entries, tree.Times, err
}

// folderInputs validates the selected program and the complete resource
// tree before returning any files. Never search a parent for dependencies.
func folderInputs(archive []byte, z *zip.Reader, folder, selected, member string) (Companions, error) {
    tree, err := archiveTree(archive, z, folder)

    if err != nil {
        return Companions{}, err
    }

    files := tree.Entries
    key := strings.ToUpper(selected)

    if _, found := files[key]; !found {
        return Companions{}, fmt.Errorf("missing executable in ZIP folder")
    }

    delete(files, key)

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

    return Companions{
        Libraries:       libs,
        Times:           tree.Times,
        Attributes:      tree.Attributes,
        Directory:       files,
        WorkspaceMember: workspaceMember(z, member),
        programs:        siblingPrograms(z, folder, selected),
    }, nil
}

// workspaceMember disambiguates executables with the same leaf in one ZIP.
// Keep the existing identity of unambiguous profiles. Use the original
// spelling so case differences in a caller's selection have no effect.
func workspaceMember(z *zip.Reader, member string) string {
    if z == nil || member == "" {
        return ""
    }

    _, selected := path.Split(strings.ReplaceAll(member, "\\", "/"))
    ambiguous := false

    var original string

    for _, entry := range z.File {
        if strings.EqualFold(entry.Name, member) {
            original = entry.Name

            continue
        }

        _, leaf := path.Split(strings.ReplaceAll(entry.Name, "\\", "/"))

        if strings.EqualFold(leaf, selected) && entry.Mode().IsRegular() {
            ambiguous = true
        }
    }

    if ambiguous {
        return original
    }

    return ""
}

// applicationZIP resolves the same executable as Decode. A raw program
// returns a nil reader. Invalid archives and member selections return an error.
func applicationZIP(archive []byte, member string) (*zip.Reader, string, string, error) {
    z, entry, err := selectedImage(archive, member)

    if err != nil || entry == nil {
        return nil, "", "", err
    }

    dir, selected := path.Split(strings.ReplaceAll(entry.Name, "\\", "/"))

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
