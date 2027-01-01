package main

import (
    "archive/zip"
    "fmt"
    "io/fs"
    "os"
    "path"
    "strings"

    "pmanywhere/internal/hostfile"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// exportVolumeFile writes a private virtual file or its EA-preserving ZIP
// to an explicitly chosen destination. Archive output is streamed. A
// mapped input remains valid until the final CRC and header are written.
func exportVolumeFile(d *pm.Drive, name, target string, asZIP bool) error {
    var views hostfile.Scope

    defer views.Close()

    data, err := d.SnapshotFileIn(name, &views)

    if err != nil {
        return err
    }

    if !asZIP {
        return exportLauncherFile(target, data)
    }

    leaf := path.Base(strings.ReplaceAll(name, "\\", "/"))

    if leaf == "." || !fs.ValidPath(leaf) || strings.ContainsAny(leaf, ":*?\"<>|") {
        return fmt.Errorf("invalid archive member name %q", leaf)
    }

    return createExport(target, func(file *os.File) error {
        archive := zip.NewWriter(file)

        if err := program.WriteZIPFile(archive, leaf, data, d.ExtendedAttributes(name)); err != nil {
            return err
        }

        return archive.Close()
    })
}
