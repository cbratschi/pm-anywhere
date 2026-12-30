package program

import (
    "archive/zip"
    "path"
    "strings"
)

// siblingPrograms collects candidates only beside a selected EXE. A
// duplicate or excessive set disables independent starts without changing
// the primary launch. Never resolve guest-supplied paths in a host folder.
func siblingPrograms(z *zip.Reader, folder, selected string) []*zip.File {
    const maxPrograms = 32 // Bound the number of ZIP decoders retained for one session.

    if z == nil || !strings.EqualFold(path.Ext(selected), ".exe") ||
        !validArchivePath(folder + selected) {
        return nil
    }

    seen := make(map[string]bool)
    remaining := uint64(maxFile)
    found := false

    var programs []*zip.File

    for _, entry := range z.File {
        name := strings.ReplaceAll(entry.Name, "\\", "/")
        dir, leaf := path.Split(name)

        if !strings.EqualFold(folder, dir) || !strings.EqualFold(path.Ext(leaf), ".exe") ||
            !entry.Mode().IsRegular() || !validArchivePath(name) {
            continue
        }

        key := strings.ToUpper(leaf)

        if seen[key] {
            return nil
        }

        seen[key] = true

        if strings.EqualFold(leaf, selected) {
            found = true

            continue
        }

        if len(programs) == maxPrograms || entry.UncompressedSize64 > remaining {
            return nil
        }

        remaining -= entry.UncompressedSize64
        programs = append(programs, entry)
    }

    if !found {
        return nil
    }

    return programs
}

// SessionImages reads the original sibling images in memory only. The
// runtime calls it during setup for programs that import DosStartSession.
// A damaged member cannot be a launch target.
func (c Companions) SessionImages() map[string][]byte {
    images := make(map[string][]byte, len(c.programs))

    for _, entry := range c.programs {
        data, err := readLibrary(entry, int(entry.UncompressedSize64))

        if err != nil || uint64(len(data)) != entry.UncompressedSize64 {
            continue
        }

        name := path.Base(strings.ReplaceAll(entry.Name, "\\", "/"))
        images[strings.ToUpper(name)] = data
    }

    return images
}
