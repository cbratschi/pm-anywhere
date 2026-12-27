package catalog

import (
    "crypto/rand"
    "os"
    "path/filepath"
    "runtime"
)

// openCache opens a private directory below the host's user cache. It returns
// nil if the host has no usable cache or the application folder is unsafe.
func openCache(base string) *os.Root {
    const folder = "pm-anywhere"

    if !filepath.IsAbs(base) || os.MkdirAll(base, 0700) != nil {
        return nil
    }

    parent, _ := os.OpenRoot(base)

    if parent == nil {
        return nil
    }

    defer parent.Close()

    if err := parent.Mkdir(folder, 0700); err != nil && !os.IsExist(err) {
        return nil
    }

    info, err := parent.Lstat(folder)

    if err != nil || !info.IsDir() ||
        runtime.GOOS != "windows" && info.Mode().Perm() & 0077 != 0 {
        return nil
    }

    root, _ := parent.OpenRoot(folder)

    if root == nil {
        return nil
    }

    if opened, err := root.Stat("."); err != nil || !os.SameFile(info, opened) {
        root.Close()

        return nil
    }

    return root
}

// read ignores missing, replaced, nonregular and unverifiable files. A cache
// hit must pass the same size and SHA-256 checks as an HTTPS response.
func (e entry) read(root *os.Root) []byte {
    info, err := root.Lstat(e.file)

    if err != nil || !info.Mode().IsRegular() || info.Size() != e.size {
        return nil
    }

    if file, err := root.Open(e.file); err == nil {
        defer file.Close()

        if opened, err := file.Stat(); err == nil && os.SameFile(info, opened) {
            data, _ := e.verify(file)

            return data
        }
    }

    return nil
}

// store publishes a complete file with a hard link so a racing launch or an
// existing user file cannot be overwritten. Filesystems without hard links
// can still run the verified copy in memory.
func store(root *os.Root, name string, data []byte) {
    const flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL

    temporary := ".download-" + rand.Text()

    if file, err := root.OpenFile(temporary, flags, 0600); err == nil {
        defer root.Remove(temporary)

        _, err = file.Write(data)

        if closeErr := file.Close(); err == nil && closeErr == nil {
            _ = root.Link(temporary, name)
        }
    }
}
