package main

import (
    "archive/zip"
    "fmt"
    "io/fs"
    "os"
    "path"
    "strings"
    "unicode"

    "pmanywhere/internal/hostfile"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// singleExportFile keeps raw exports and single-file ZIPs flat.
const singleExportFile = 1

// exportVolumeFile preserves the command line's explicit raw or ZIP mode.
func exportVolumeFile(d *pm.Drive, name, target string, asZIP bool) error {
    return exportVolumeFiles(d, []string{d.VolumeFile(name)}, target, asZIP)
}

// exportVolumeFiles sends one file directly or streams a ZIP for a selection.
// The picker supplies a new host destination. Each archived member retains
// its own OS/2 attributes. A failed member cancels the entire transfer.
func exportVolumeFiles(d *pm.Drive, names []string, target string, asZIP bool) error {
    if len(names) < singleExportFile {
        return fmt.Errorf("select a file to export")
    }

    if len(names) == singleExportFile && !asZIP {
        var views hostfile.Scope

        defer views.Close()

        data, err := d.SnapshotFileIn(names[0], &views)

        if err != nil {
            return err
        }

        return exportLauncherFile(target, data)
    }

    members, err := exportMemberNames(names)

    if err != nil {
        return err
    }

    return createExport(target, func(file *os.File) error {
        archive := zip.NewWriter(file)

        for i, name := range names {
            if err := exportMember(archive, d, name, members[i]); err != nil {
                return err
            }
        }

        return archive.Close()
    })
}

// exportMemberNames keeps a lone file at the ZIP root. Multiple files
// retain their relative paths. Add drive-letter folders only when the
// selection spans volumes, so identical paths never replace one another.
func exportMemberNames(names []string) ([]string, error) {
    const driveLetter = 1 // One ASCII letter precedes the OS/2 volume separator.

    members := make([]string, len(names))
    seen := make(map[string]bool, len(names))
    firstDrive := ""
    mixed := false

    for i, name := range names {
        drive, relative, ok := strings.Cut(name, ":\\")
        relative = strings.ReplaceAll(relative, "\\", "/")
        key := drive + "/" + strings.ToUpper(relative)

        if !ok || len(drive) != driveLetter || drive < "A" || drive > "Z" ||
            relative == "." || !fs.ValidPath(relative) || strings.ContainsAny(relative, ":*?\"<>|") ||
            strings.IndexFunc(relative, unsafeArchiveRune) >= 0 || seen[key] {
            return nil, fmt.Errorf("invalid or duplicate archive path %q", name)
        }

        seen[key] = true
        members[i] = relative

        if firstDrive == "" {
            firstDrive = drive
        } else if firstDrive != drive {
            mixed = true
        }
    }

    if mixed {
        for i, name := range names {
            members[i] = name[:driveLetter] + "/" + members[i]
        }
    } else if len(names) == singleExportFile {
        members[0] = path.Base(members[0])
    }

    return members, nil
}

// unsafeArchiveRune rejects control characters that could hide an extension.
func unsafeArchiveRune(r rune) bool {
    return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
}

// exportMember releases each native mapping as soon as WriteZIPFile has
// consumed its bytes, even when the next selected file cannot be opened.
func exportMember(archive *zip.Writer, d *pm.Drive, name, member string) error {
    var views hostfile.Scope

    defer views.Close()

    data, err := d.SnapshotFileIn(name, &views)

    if err != nil {
        return err
    }

    return program.WriteZIPFile(archive, member, data, d.ExtendedAttributes(name))
}
