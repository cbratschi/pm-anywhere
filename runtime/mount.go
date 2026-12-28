package pm

import (
    "fmt"
    iofs "io/fs"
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

    files := make(map[string][]byte)
    dirs := map[string]string{root: ""}
    total := 0

    for _, data := range d.files {
        total += len(data)
    }

    for name, data := range entries {
        rel := strings.TrimSuffix(name, "/")

        if !iofs.ValidPath(rel) ||
            rel == "." ||
            strings.ContainsAny(rel, "\\:*?\"<>|") ||
            strings.IndexFunc(rel, unicode.IsControl) >= 0 {
            return fmt.Errorf("invalid OS/2 name %q", name)
        }

        upper := strings.ToUpper(rel)

        if _, err := charmap.CodePage850.NewEncoder().String(upper); err != nil || len(upper) > 230 {
            return fmt.Errorf("path too long or outside OS/2 code page 850: %q", name)
        }

        k := root + strings.ReplaceAll(upper, "/", "\\")

        if name == rel {
            if _, ok := files[k]; ok || dirs[k] != "" {
                return fmt.Errorf("duplicate OS/2 path %q", name)
            }

            total += len(data)

            if len(data) > maxFile || total > 2 * maxFile || len(files) + len(d.files) >= 128 {
                return fmt.Errorf("mount exceeds session limits (128 files, 16 MiB each, 32 MiB total)")
            }

            files[k] = data

            if !strings.Contains(rel, "/") {
                continue
            }

            rel = rel[:strings.LastIndexByte(rel, '/')]
        }

        for {
            dir := root + strings.ToUpper(strings.ReplaceAll(rel, "/", "\\"))

            if _, exists := files[dir]; exists || dirs[dir] != "" && dirs[dir] != rel {
                return fmt.Errorf("duplicate OS/2 path %q", rel)
            }

            dirs[dir] = rel

            if len(d.dirs) + len(dirs) > 256 {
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
        d.metadata[name] = newFileMetadata(fileReadOnly | fileArchived)
    }

    d.mask |= 1 << (letter[0] - 'A')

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
