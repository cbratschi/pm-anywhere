package catalog

import (
    "crypto/rand"
    "fmt"
    "os"
    "path/filepath"
    "runtime"
)

// cacheFolder is the private archive directory inside the user's cache.
const cacheFolder = "pm-anywhere"

// saveRoot opens an explicit apps directory or, for a read-only distribution,
// the private cache. The caller closes the root after verifying the saved file.
func saveRoot(apps string) (*os.Root, error) {
    if apps != "" {
        return os.OpenRoot(apps)
    }

    base, err := os.UserCacheDir()

    if err != nil {
        return nil, err
    }

    root := openCache(base, true)

    if root == nil {
        return nil, fmt.Errorf("cannot open a private archive cache in %s", base)
    }

    return root, nil
}

// openCache opens the private archive directory or returns nil if unsafe or
// unavailable. Previewing metadata never creates a cache directory.
func openCache(base string, create bool) *os.Root {
    const privateDirectory = 0700

    if !filepath.IsAbs(base) || create && os.MkdirAll(base, privateDirectory) != nil {
        return nil
    }

    parent, _ := os.OpenRoot(base)

    if parent == nil {
        return nil
    }

    defer parent.Close()

    if create {
        if err := parent.Mkdir(cacheFolder, privateDirectory); err != nil && !os.IsExist(err) {
            return nil
        }
    }

    info, err := parent.Lstat(cacheFolder)

    if err != nil || !info.IsDir() ||
        runtime.GOOS != "windows" && info.Mode().Perm() & 0077 != 0 {
        return nil
    }

    root, _ := parent.OpenRoot(cacheFolder)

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

// CacheDirectory reports the actual fixed native archive cache directory.
// Merely inspecting the settings does not create the cache.
func CacheDirectory() (string, error) {
    base, err := os.UserCacheDir()

    if err != nil {
        return "", err
    }

    return filepath.Join(base, cacheFolder), nil
}
