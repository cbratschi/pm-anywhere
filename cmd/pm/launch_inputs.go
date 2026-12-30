package main

import (
    "fmt"
    "image"
    "path/filepath"
    "strconv"
    "strings"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// parseClientSize validates a catalog or CLI drawing area in logical PM pels.
func parseClientSize(value string) (image.Point, error) {
    width, height, ok := strings.Cut(strings.ToLower(value), "x")
    x, xerr := strconv.Atoi(width)
    y, yerr := strconv.Atoi(height)
    extent := image.Pt(x, y)

    if !ok || xerr != nil || yerr != nil || !pm.ValidClientSize(extent) {
        return image.Point{}, fmt.Errorf("invalid client size %q, expected WIDTHxHEIGHT in PM pels", value)
    }

    return extent, nil
}

// supplyStarterFiles adds examples to a new or restored C: drive. Never
// replace saved documents or merge a ZIP into a user-created directory.
// The private working copy has no write path back to the source archive.
func supplyStarterFiles(d *pm.Drive, base string, archive []byte, member string) error {
    const (
        folder  = "APPS" // One program per launcher profile.
        root    = "C:\\"
        gallery = root + "GALLERY.BMP"
    )

    if !d.HasPath(root + folder) {
        entries, times, err := program.ArchiveSnapshot(archive, member)

        if err != nil {
            return err
        }

        if entries != nil {
            prefix, err := d.AddFolder(folder, entries)

            if err != nil {
                return err
            }

            if prefix != "" {
                for name, modified := range times {
                    d.SetModified(prefix + "\\" + strings.ReplaceAll(name, "/", "\\"), modified)
                }
            }
        }
    }

    spiral := filepath.Join(base, "apps", "SPIRAL.BMP")
    julia := filepath.Join(base, "apps", "JULIA.BMP")
    documents := []string{
        filepath.Join(base, "examples", "NOTES.TXT"),
        filepath.Join(base, "examples", "hello.xml"),
        spiral,
        julia,
    }

    for _, source := range documents {
        target := root + filepath.Base(source)

        if d.HasPath(target) {
            continue
        }

        data, err := program.ReadFile(source)

        if err != nil {
            return err
        }

        if _, err := d.Put(target, data); err != nil {
            return err
        }
    }

    if d.HasPath(gallery) {
        return nil
    }

    data, err := program.DemoGallery(spiral, julia)

    if err != nil {
        return err
    }

    _, err = d.Put(gallery, data)

    return err
}
