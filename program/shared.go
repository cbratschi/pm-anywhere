package program

import (
    "fmt"
    "io"
    "maps"
    "os"
    "slices"
    "strings"

    "pmanywhere/internal/hostfile"
)

// SharedLibraries reads only statically referenced DLLs from one explicit
// directory. The scanner supplies canonical LX leaf names. Explicit modules
// take precedence and the returned map is independent of the input map.
// The guest never sees the directory and cannot open additional host files.
func SharedLibraries(
    dir string,
    executable []byte,
    local Libraries,
    scan func([]byte) ([]string, error),
) (Libraries, error) {
    return SharedLibrariesIn(dir, executable, local, scan, nil)
}

// SharedLibrariesIn uses the given scope for large DLLs on native hosts.
// The loader must finish reading the returned modules before closing it.
func SharedLibrariesIn(
    dir string,
    executable []byte,
    local Libraries,
    scan func([]byte) ([]string, error),
    views *hostfile.Scope,
) (Libraries, error) {
    root, err := os.OpenRoot(dir)

    if err != nil {
        return nil, err
    }

    defer root.Close()

    index, err := sharedIndex(root)

    if err != nil {
        return nil, err
    }

    libs := make(Libraries, len(local))
    pending := [][]byte{executable}

    for _, name := range slices.Sorted(maps.Keys(local)) {
        if err := libs.Add(name, local[name]); err != nil {
            return nil, err
        }

        pending = append(pending, local[name])
    }

    for len(pending) > 0 {
        imports, err := scan(pending[0])

        if err != nil {
            return nil, err
        }

        pending = pending[1:]

        for _, name := range imports {
            key := strings.ToUpper(name)
            files := index[key]

            if len(files) == 0 || libs[key] != nil || systemModule(key) {
                continue
            }

            if len(files) != 1 {
                return nil, fmt.Errorf("ambiguous shared guest DLL %q", key)
            }

            data, err := readSharedLibrary(root, files[0], views)

            if err != nil {
                return nil, err
            }

            if err := libs.Add(key, data); err != nil {
                return nil, err
            }

            pending = append(pending, data)
        }
    }

    return libs, nil
}

// sharedIndex retains only leaf spellings from the selected directory.
// Cap enumeration so accidentally selecting a large tree remains bounded.
func sharedIndex(root *os.Root) (map[string][]string, error) {
    const maxEntries = 4096 // Generous allowance for unrelated runtime packages in one directory.

    dir, err := root.Open(".")

    if err != nil {
        return nil, err
    }

    defer dir.Close()

    entries, err := dir.ReadDir(maxEntries + 1)

    if err != nil && err != io.EOF {
        return nil, err
    }

    if len(entries) > maxEntries {
        return nil, fmt.Errorf("shared DLL directory exceeds %d entries", maxEntries)
    }

    index := make(map[string][]string)

    for _, entry := range entries {
        key := strings.ToUpper(entry.Name())

        if strings.HasSuffix(key, ".DLL") && !strings.ContainsAny(key, "/\\:\x00") {
            index[key] = append(index[key], entry.Name())
        }
    }

    return index, nil
}

// readSharedLibrary checks the file identity across the confined open.
// Reject symlinks and device files even if their target is inside the store.
func readSharedLibrary(root *os.Root, name string, views *hostfile.Scope) ([]byte, error) {
    before, err := root.Lstat(name)

    if err != nil {
        return nil, err
    }

    if !before.Mode().IsRegular() {
        return nil, fmt.Errorf("shared DLL %q must be a regular file", name)
    }

    file, err := root.Open(name)

    if err != nil {
        return nil, err
    }

    defer file.Close()

    after, err := file.Stat()

    if err != nil {
        return nil, err
    }

    if !os.SameFile(before, after) {
        return nil, fmt.Errorf("shared DLL %q changed during open", name)
    }

    if views != nil {
        data, _, err := views.Read(file)

        return data, err
    }

    data, _, err := readBoundedFile(file)

    return data, err
}
