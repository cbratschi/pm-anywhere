package pm

import (
    "bytes"
    "fmt"
    iofs "io/fs"
    "path"
    "strings"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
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
    return d.MountMode(letter, entries, false)
}

// MountFolderSnapshot associates the capacity of an explicitly selected
// host folder with its virtual volume only if the entire mount succeeds.
// Any previous mapping and capacity source survive validation failures.
func (d *Drive) MountFolderSnapshot(letter, folder string, entries map[string][]byte, writable bool) error {
    letter = strings.ToUpper(strings.TrimSuffix(letter, ":"))

    if len(letter) != 1 || letter[0] < 'D' || letter[0] > 'Z' {
        return fmt.Errorf("choose a drive letter from D to Z")
    }

    previous := d.space[letter[0]]

    if err := d.SetVolumeDirectory(letter, folder); err != nil {
        return err
    }

    if err := d.MountMode(letter, entries, writable); err != nil {
        if previous == nil {
            delete(d.space, letter[0])
        } else {
            d.space[letter[0]] = previous
        }

        return err
    }

    return nil
}

// MountMode installs a virtual snapshot whose write permission is explicitly
// selected by the host. No guest operation can obtain or open a host path.
func (d *Drive) MountMode(letter string, entries map[string][]byte, writable bool) error {
    letter = strings.ToUpper(strings.TrimSuffix(letter, ":"))

    if len(letter) != 1 || letter[0] < 'D' || letter[0] > 'Z' {
        return fmt.Errorf("choose a drive letter from D to Z")
    }

    root := letter + ":\\"

    if d.dirs[root] {
        return fmt.Errorf("drive %s: is already mounted", letter)
    }

    attributes := fileReadOnly | fileArchived

    if writable {
        attributes = fileArchived
    }

    if err := d.installTree(root, entries, attributes); err != nil {
        return err
    }

    bit := 1 << (letter[0] - 'A')

    for view := range d.processViews() {
        view.mask |= bit

        if writable {
            view.writableMask |= bit
        }
    }

    return nil
}

// AddFolder installs a snapshot under a new top-level directory on C:.
// A file or folder already using the name wins, including a saved working
// copy with renamed or deleted members. The current directory stays put.
// It returns the absolute directory name only when the snapshot was added.
func (d *Drive) AddFolder(name string, entries map[string][]byte) (string, error) {
    folder, err := volumeName(name, maxRelativePathUnits)

    if err != nil || strings.Contains(folder, "/") {
        return "", fmt.Errorf("invalid virtual directory %q", name)
    }

    root := "C:\\" + folder

    if _, exists := d.files[root]; exists || d.dirs[root] {
        return "", nil
    }

    if err := d.installTree(root, entries, fileArchived); err != nil {
        return "", err
    }

    return root, nil
}

// installApplication creates a writable, process-private C: directory named
// after the selected executable. A working copy can change its own settings
// without writing back to the source ZIP or to a cached download.
func (d *Drive) installApplication(name string, entries map[string][]byte) error {
    const volume = 'C' // Private volume for the application working copy.

    upper := drivequota.PathKey(name)
    folder := strings.TrimSuffix(upper, path.Ext(upper))

    if !validTreePath(name) || strings.Contains(name, "/") || !validTreePath(folder) ||
        drivequota.PathUnits(upper) + len("/") + drivequota.PathUnits(folder) > maxRelativePathUnits {
        return fmt.Errorf("invalid application name %q", name)
    }

    if !guestPathFits(upper) {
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
        !strings.ContainsAny(name, "\\:*?\"<>|") && drivequota.SafeText(name)
}

// treeName also requires byte-addressable names for process images and
// named pipes. Their paths cross the guest ABI during initialization.
func treeName(rel string, limit int) (string, error) {
    key, err := volumeName(rel, limit)

    if err != nil {
        return "", err
    }

    if !guestPathFits(key) {
        return "", fmt.Errorf("path outside OS/2 code page 850: %q", rel)
    }

    return key, nil
}

// volumeName validates a relative Unicode path at import and restore.
// Host snapshots and guest lookups must agree on case-insensitive aliases.
func volumeName(rel string, limit int) (string, error) {
    if !validTreePath(rel) {
        return "", fmt.Errorf("invalid OS/2 name %q", rel)
    }

    upper := drivequota.PathKey(rel)

    if drivequota.PathUnits(upper) > limit {
        return "", fmt.Errorf("path too long for the virtual drive: %q", rel)
    }

    return upper, nil
}

// installTree validates an entire snapshot before adding either files or
// directories. Root is a fresh volume or a private application directory.
func (d *Drive) installTree(root string, entries map[string][]byte, attributes int) error {
    if len(d.dirs) >= maxDriveDirectories {
        return fmt.Errorf("too many directories in this session")
    }

    if systemReserved(root) {
        return fmt.Errorf("protected system path %q", root)
    }

    prefix := strings.TrimSuffix(root, "\\") + "\\"
    maxRelative := maxRelativePathUnits - (drivequota.PathUnits(prefix) - len("C:\\"))
    files := make(map[string][]byte)
    dirs := map[string]string{root: ""}
    total := 0
    available := 0

    if attributes & fileReadOnly == 0 {
        space, err := d.volumeSpace(root[0])

        if err != nil {
            return err
        }

        available = space.Free

        if d.limit != NoDiskLimit && !d.Writable(string(root[0])) {
            available = min(available, d.limit - d.writableAllocationExcept(""))
        }
    }

    if !hostfile.Native {
        for _, data := range d.files {
            total += len(data)
        }
    }

    for name, data := range entries {
        rel := strings.TrimSuffix(name, "/")

        upper, err := volumeName(rel, maxRelative)

        if err != nil {
            return err
        }

        k := prefix + strings.ReplaceAll(upper, "/", "\\")

        if systemReserved(k) || name == rel && systemDirectory(k) {
            return fmt.Errorf("protected system path %q", k)
        }

        if name == rel {
            if _, ok := files[k]; ok || dirs[k] != "" {
                return fmt.Errorf("duplicate OS/2 path %q", name)
            }

            if len(files) + len(d.files) >= maxDriveFiles {
                return fmt.Errorf("mount exceeds the session file count")
            }

            if !hostfile.Native {
                total += len(data)

                if len(data) > maxFile || total > fixedCapacity {
                    return fmt.Errorf("mount exceeds the portable byte budget")
                }
            }

            if attributes & fileReadOnly == 0 {
                available -= d.allocatedBytes(len(data))

                if available < 0 {
                    return fmt.Errorf("writable virtual volumes exceed the session capacity")
                }
            }

            files[k] = data

            if !strings.Contains(rel, "/") {
                continue
            }

            rel = rel[:strings.LastIndexByte(rel, '/')]
        }

        for {
            dir := prefix + drivequota.PathKey(strings.ReplaceAll(rel, "/", "\\"))

            if _, exists := files[dir]; exists || systemReserved(dir) || dirs[dir] != "" && dirs[dir] != rel {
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

    staged := NewDrive()

    for name, data := range files {
        if err := staged.replaceContents(name, len(data), fileExtent{bytes.NewReader(data), len(data)}); err != nil {
            staged.Close()

            return err
        }
    }

    for dir := range dirs {
        d.dirs[dir] = true
        d.metadata[dir] = newFileMetadata(fileDirectory)
    }

    for name, data := range staged.files {
        d.files[name] = data

        if backing := staged.large[name]; backing != nil {
            d.large[name] = backing
        }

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
    if name == "" || !drivequota.SafeText(name) {
        return ""
    }

    s := drivequota.PathKey(strings.ReplaceAll(name, "\\", "/"))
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

// writablePath reports whether a resolved path belongs to a host-authorized writable virtual volume.
func (d *Drive) writablePath(key string) bool {
    return len(key) >= len("C:\\") && key[0] >= 'C' && key[0] <= 'Z' &&
        d.writableMask & (1 << (key[0] - 'A')) != 0 && !systemReserved(key)
}

// writableFile checks a destination for a regular file, including before
// the initial boot has created the system directories.
func (d *Drive) writableFile(key string) bool {
    return d.writablePath(key) && !d.dirs[key] && !systemDirectory(key)
}

// Writable reports the guest volume mode without exposing its host mapping.
func (d *Drive) Writable(letter string) bool {
    return len(letter) == 1 && d.writablePath(letter + ":\\")
}

// SavePath validates an explicitly selected writable guest filename. The
// host UI cannot use an arbitrary host path as an OS/2 Save As destination.
func (d *Drive) SavePath(name string) string {
    if !strings.ContainsAny(name, "\\/:") {
        name = "C:\\" + name
    }

    key := d.resolve(name)

    if !d.writableFile(key) || !d.dirs[parentDir(key)] || strings.ContainsAny(key, "*?") {
        return ""
    }

    return key
}
