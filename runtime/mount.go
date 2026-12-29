package pm

import (
    "fmt"
    iofs "io/fs"
    "path"
    "strings"
    "unicode"

    "golang.org/x/text/encoding/charmap"
)

// Letters lists the mounted drive letters in OS/2 drive order, including C.
// The virtual machine owns all bytes. No drive contains a host path.
func (d *Drive) Letters() string {
    var letters strings.Builder

    for letter := byte('C'); letter <= 'Z'; letter++ {
        if d.mask & (1 << (letter - 'A')) != 0 {
            letters.WriteByte(letter)
        }
    }

    return letters.String()
}

// Mount installs a read-only snapshot at a free drive letter D through Z.
// Entries are slash-separated paths relative to the selected directory.
// A trailing slash denotes a directory. Files imply all parent directories.
// Reject the whole mount on errors, including collisions after case folding.
func (d *Drive) Mount(letter string, entries map[string][]byte) error {
    letter = strings.ToUpper(strings.TrimSuffix(letter, ":"))

    if len(letter) != 1 || letter[0] < 'D' || letter[0] > 'Z' {
        return fmt.Errorf("choose a drive letter from D to Z")
    }

    root := letter + ":\\"

    if d.dirs[root] {
        return fmt.Errorf("drive %s: is already mounted", letter)
    }

    if err := d.installTree(root, entries, fileReadOnly | fileArchived); err != nil {
        return err
    }

    d.mask |= 1 << (letter[0] - 'A')

    return nil
}

// installApplication creates a writable, process-private C: directory named
// after the selected executable. A working copy can change its own settings
// without writing back to the source ZIP or to a cached download.
func (d *Drive) installApplication(name string, entries map[string][]byte) error {
    const volume = 'C' // The only writable guest volume.

    upper := strings.ToUpper(name)
    folder := strings.TrimSuffix(upper, path.Ext(upper))

    if !validTreePath(name) || strings.Contains(name, "/") || !validTreePath(folder) ||
        len(upper) + len("/") + len(folder) > maxRelativePathBytes {
        return fmt.Errorf("invalid application name %q", name)
    }

    if _, err := charmap.CodePage850.NewEncoder().String(upper); err != nil {
        return fmt.Errorf("application name outside OS/2 code page 850: %q", name)
    }

    root := "C:\\" + folder

    if _, exists := d.files[root]; exists || d.dirs[root] {
        return fmt.Errorf("application directory %q already exists", folder)
    }

    if err := d.installTree(root, entries, fileArchived); err != nil {
        return err
    }

    d.cwd[volume] = folder

    return nil
}

// validTreePath accepts relative slash-separated names with no OS/2
// wildcards, control characters, volume prefix or parent components.
func validTreePath(name string) bool {
    return name != "." && iofs.ValidPath(name) &&
        !strings.ContainsAny(name, "\\:*?\"<>|") && strings.IndexFunc(name, unicode.IsControl) < 0
}

// installTree validates an entire snapshot before adding either files or
// directories. Root is a fresh volume or a private application directory.
func (d *Drive) installTree(root string, entries map[string][]byte, attributes int) error {
    if len(d.dirs) >= maxDriveDirectories {
        return fmt.Errorf("too many directories in this session")
    }

    prefix := strings.TrimSuffix(root, "\\") + "\\"
    maxRelative := maxRelativePathBytes - (len(prefix) - len("C:\\"))
    files := make(map[string][]byte)
    dirs := map[string]string{root: ""}
    total := 0

    for _, data := range d.files {
        total += len(data)
    }

    for name, data := range entries {
        rel := strings.TrimSuffix(name, "/")

        if !validTreePath(rel) {
            return fmt.Errorf("invalid OS/2 name %q", name)
        }

        upper := strings.ToUpper(rel)

        if _, err := charmap.CodePage850.NewEncoder().String(upper); err != nil ||
            len(upper) > maxRelative {
            return fmt.Errorf("path too long or outside OS/2 code page 850: %q", name)
        }

        k := prefix + strings.ReplaceAll(upper, "/", "\\")

        if name == rel {
            if _, ok := files[k]; ok || dirs[k] != "" {
                return fmt.Errorf("duplicate OS/2 path %q", name)
            }

            total += len(data)

            if len(data) > maxFile || total > fixedCapacity ||
                len(files) + len(d.files) >= maxDriveFiles {
                return fmt.Errorf("mount exceeds session limits (128 files, 16 MiB each, 32 MiB total)")
            }

            files[k] = data

            if !strings.Contains(rel, "/") {
                continue
            }

            rel = rel[:strings.LastIndexByte(rel, '/')]
        }

        for {
            dir := prefix + strings.ToUpper(strings.ReplaceAll(rel, "/", "\\"))

            if _, exists := files[dir]; exists || dirs[dir] != "" && dirs[dir] != rel {
                return fmt.Errorf("duplicate OS/2 path %q", rel)
            }

            dirs[dir] = rel

            if len(d.dirs) + len(dirs) > maxDriveDirectories {
                return fmt.Errorf("too many directories in this session")
            }

            i := strings.LastIndexByte(rel, '/')

            if i < 0 {
                break
            }

            rel = rel[:i]
        }
    }

    for dir := range dirs {
        d.dirs[dir] = true
        d.metadata[dir] = newFileMetadata(fileDirectory)
    }

    for name, data := range files {
        d.files[name] = append([]byte(nil), data...)
        d.metadata[name] = newFileMetadata(attributes)
    }

    return nil
}

// unmountedDrive is the missing drive letter returned by disk for unavailable volumes.
const unmountedDrive byte = 0

// disk resolves the one-based DOS drive number. Zero means the default drive.
func (d *Drive) disk(number int) byte {
    if number == 0 {
        return d.current
    }

    if number < 3 || number > 26 || d.mask & (1 << (number - 1)) == 0 {
        return unmountedDrive
    }

    return byte(number - 1) + 'A'
}

// resolve handles drive-relative paths and per-drive working directories.
// Only mounted letters are valid. Never clean away a parent traversal.
func (d *Drive) resolve(name string) string {
    if name == "" {
        return ""
    }

    s := strings.ToUpper(strings.ReplaceAll(name, "\\", "/"))
    letter := d.current

    if len(s) >= 2 && s[1] == ':' {
        letter = d.disk(int(s[0]) - 'A' + 1)

        if letter == 0 || letter != s[0] {
            return ""
        }

        s = s[2:]
    }

    if strings.HasPrefix(s, "//") ||
        strings.ContainsAny(s, ":\x00") ||
        strings.Contains("/" + s + "/", "/../") {
        return ""
    }

    if !strings.HasPrefix(s, "/") && d.cwd[letter] != "" {
        s = d.cwd[letter] + "/" + s
    }

    return canonical(letter, s)
}

// Mount attaches a read-only snapshot to this session without sending
// commands to any PM window. The guest observes the new drive mask on
// its next query. Invalid entries leave the virtual drive unchanged.
func (m *Machine) Mount(letter string, entries map[string][]byte) error {
    return m.Drive.Mount(letter, entries)
}
