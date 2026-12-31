package main

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io/fs"
    "path"
    "strings"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// exportArchive wraps a previously authorized document in an OS/2 ZIP.
// A native single-file export includes only the leaf, never the drive or
// its host backing path. Raw copies retain their original behavior.
func exportArchive(d *pm.Drive, name string, data []byte) ([]byte, error) {
    leaf := path.Base(strings.ReplaceAll(name, "\\", "/"))

    if leaf == "." || !fs.ValidPath(leaf) || strings.ContainsAny(leaf, ":*?\"<>|") {
        return nil, fmt.Errorf("invalid archive member name %q", leaf)
    }

    var out bytes.Buffer

    archive := zip.NewWriter(&out)

    if err := program.WriteZIPFile(archive, leaf, data, d.ExtendedAttributes(name)); err != nil {
        return nil, err
    }

    if err := archive.Close(); err != nil {
        return nil, err
    }

    return out.Bytes(), nil
}
