package pm

import (
    "errors"
    "maps"
    "path"
    "slices"
    "strings"

    "pmanywhere/internal/drivequota"
)

// ObjectSearch is a snapshot of virtual names for Workplace Shell Find.
// Folder is empty for all local drives. No path grants access to a file,
// a backing host directory or a program image.
type ObjectSearch struct {
    Folder  string
    Folders []string
    Files   []string
}

// startObjectSearch opens a folder search only during a reserved user action.
// The desktop's default scope is all drives visible to the caller.
func (m *Machine) startObjectSearch(folder string) bool {
    if m.process.sessionID < firstChildSession || m.process.sessionSlots <= noSessionSlots ||
        !m.Drive.dirs[folder] {
        return false
    }

    if folder == m.desktopDirectory() {
        folder = ""
    }

    search := &ObjectSearch{
        Folder:  folder,
        Folders: slices.Sorted(maps.Keys(m.Drive.dirs)),
        Files:   m.Drive.Names(),
    }

    m.reserveSession(&SessionStart{Find: search})

    return true
}

// validSearchPath accepts only canonical names inside a virtual drive. Roots
// are valid start folders but are never individual search results.
func validSearchPath(name string, directory bool) bool {
    const prefix = len("C:\\") // Drive letter, colon and root separator.

    if len(name) < prefix || name[0] < 'C' || name[0] > 'Z' ||
        name[1:prefix] != ":\\" || strings.Contains(name, "/") {
        return false
    }

    if len(name) == prefix {
        return directory
    }

    relative := strings.ReplaceAll(name[prefix:], "\\", "/")
    key, err := volumeName(relative, maxRelativePathUnits)

    return err == nil && relative == key
}

// valid verifies a transferred snapshot before presenting it, including
// the parent of every entry and the initial folder selected by the caller.
func (s ObjectSearch) valid() bool {
    if len(s.Folders) > maxDriveDirectories || len(s.Files) > maxDriveFiles ||
        !slices.IsSorted(s.Folders) || !slices.IsSorted(s.Files) {
        return false
    }

    dirs := make(map[string]bool, len(s.Folders))

    for _, folder := range s.Folders {
        if !validSearchPath(folder, true) || dirs[folder] ||
            parentDir(folder) != folder && !dirs[parentDir(folder)] {
            return false
        }

        dirs[folder] = true
    }

    for i, file := range s.Files {
        if !validSearchPath(file, false) || dirs[file] || !dirs[parentDir(file)] ||
            i > 0 && file == s.Files[i - 1] {
            return false
        }
    }

    return dirs["C:\\"] && (s.Folder == "" || dirs[s.Folder])
}

// Open creates an independent, CPU-free PM window or rejects a malformed
// name snapshot. The caller owns the returned machine and must close it.
func (s ObjectSearch) Open() (*Machine, error) {
    if !s.valid() {
        return nil, errors.New("invalid Find Objects snapshot")
    }

    s.Folders = slices.Clone(s.Folders)
    s.Files = slices.Clone(s.Files)
    m := &Machine{
        Presentation: newPresentation(),
        Drive:        NewDrive(),
        Image:        &Image{},
        ExitCode:     exitPending,
    }
    w := &findWindow{Machine: m, scope: s}

    w.prepare()

    return m, nil
}

// matches applies a case-insensitive OS/2 file mask to each leaf. As in
// DosFindFirst, *.* includes extensionless names and brackets are literal.
// A trailing separator distinguishes a matching folder from a file.
func (s ObjectSearch) matches(query, folder string, recursive bool) []string {
    if query == "" || strings.ContainsAny(query, "\\/:") {
        return nil
    }

    mask := strings.ReplaceAll(drivequota.PathKey(query), "[", "[[]")

    if mask == "*.*" {
        mask = "*"
    }

    var matches []string

    collect := func(names []string, directory bool) {
        for _, name := range names {
            parent := parentDir(name)
            root := folder

            if root == "" {
                root = name[:len("C:\\")]
            }

            if name == parent || parent != root &&
                (!recursive || !strings.HasPrefix(parent, strings.TrimSuffix(root, "\\") + "\\")) {
                continue
            }

            if ok, _ := path.Match(mask, fileLeaf(name)); !ok {
                continue
            }

            if directory {
                name += "\\"
            }

            matches = append(matches, name)
        }
    }

    collect(s.Files, false)
    collect(s.Folders, true)
    slices.Sort(matches)

    return matches
}
