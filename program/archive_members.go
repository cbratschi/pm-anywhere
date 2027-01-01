package program

import (
    "archive/zip"
    "bytes"
    "fmt"
    "path"
    "strings"
)

// maxArchivePrograms is the existing browser chooser limit. Bound both host
// lists before creating widgets, opening a workspace or decoding guest code.
const maxArchivePrograms = 128

// ValidArchiveProgram accepts relative EXE names using either ZIP separator.
func ValidArchiveProgram(name string) bool {
    return validImageName(name, false)
}

// validImageName accepts a RUN helper only when the caller selects it
// explicitly. Both executable formats must stay within the chosen archive.
func validImageName(name string, explicit bool) bool {
    extension := path.Ext(name)

    return (strings.EqualFold(extension, ".exe") || explicit && strings.EqualFold(extension, ".run")) &&
        validArchivePath(strings.ReplaceAll(name, "\\", "/"))
}

// validImageEntry checks the central directory record independently of
// the name. A link with an executable suffix cannot supply guest code.
func validImageEntry(entry *zip.File, explicit bool) bool {
    return entry.Mode().IsRegular() && validImageName(entry.Name, explicit)
}

// archiveProgramKey detects entries that share one virtual OS/2 path.
// The user selects the original ZIP spelling, including its separators.
func archiveProgramKey(name string) string {
    return strings.ToUpper(strings.ReplaceAll(name, "\\", "/"))
}

// selectedImage resolves the same regular ZIP entry for the executable,
// its libraries and its working directory. A raw image has no ZIP entry.
// Recheck the actual input even if a picker already inspected an earlier copy.
func selectedImage(data []byte, member string) (*zip.Reader, *zip.File, error) {
    if !validImageSize(data) {
        return nil, nil, fmt.Errorf("file too large")
    }

    explicit := member != ""

    if !bytes.HasPrefix(data, []byte("PK")) {
        if explicit {
            return nil, nil, fmt.Errorf("selected executable requires a ZIP archive")
        }

        return nil, nil, nil
    }

    archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

    if err != nil {
        return nil, nil, err
    }

    key := archiveProgramKey(member)

    var found *zip.File

    for _, entry := range archive.File {
        if explicit {
            if archiveProgramKey(entry.Name) != key {
                continue
            }

            if !strings.EqualFold(entry.Name, member) {
                return nil, nil, fmt.Errorf("invalid or ambiguous executable %q", member)
            }
        } else if !strings.EqualFold(path.Ext(entry.Name), ".exe") {
            continue
        }

        if !validImageEntry(entry, explicit) {
            return nil, nil, fmt.Errorf("invalid executable %q", entry.Name)
        }

        if found != nil {
            return nil, nil, fmt.Errorf("multiple executables, specify -member")
        }

        found = entry
    }

    if found == nil || found.UncompressedSize64 > maxFile {
        return nil, nil, fmt.Errorf("missing or oversized executable")
    }

    return archive, found, nil
}

// ArchivePrograms lists selectable executables in archive order. Both pickers
// display original ZIP names. Reject ambiguous names under OS/2 separator
// and case rules, even when the two central directory entries differ.
func ArchivePrograms(data []byte) ([]string, error) {
    if len(data) > maxFile {
        return nil, fmt.Errorf("file too large")
    }

    archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

    if err != nil {
        return nil, err
    }

    seen := make(map[string]bool)

    var names []string

    for _, entry := range archive.File {
        if !strings.EqualFold(path.Ext(entry.Name), ".exe") {
            continue
        }

        key := archiveProgramKey(entry.Name)

        if !validImageEntry(entry, false) || seen[key] {
            return nil, fmt.Errorf("invalid or ambiguous executable %q", entry.Name)
        }

        if len(names) >= maxArchivePrograms {
            return nil, fmt.Errorf("too many ZIP members")
        }

        seen[key] = true
        names = append(names, entry.Name)
    }

    if len(names) == 0 {
        return nil, fmt.Errorf("missing executable")
    }

    return names, nil
}
