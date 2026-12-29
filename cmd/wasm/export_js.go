package main

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io/fs"
    "path"
    "strings"
    "syscall/js"
    "unicode"

    pm "pmanywhere/runtime"
)

// exportSelection reads a snapshot of the selected session files. Only
// current documents on C: are eligible. Any error cancels the whole download.
func exportSelection(m *pm.Machine, selection js.Value) (string, []byte, error) {
    const (
        driveRoot   = "C:\\"
        singleFile  = 1
        archiveName = "PMAnywhere.zip"
    )

    documents := m.Documents()
    count := selection.Length()

    if count < singleFile || count > len(documents) {
        return "", nil, fmt.Errorf("select files on virtual C:")
    }

    available := make(map[string]bool, len(documents))

    for _, name := range documents {
        available[name] = true
    }

    var output bytes.Buffer
    var archive *zip.Writer

    if count > singleFile {
        archive = zip.NewWriter(&output)
    }

    for i := range count {
        name := selection.Index(i).String()
        relative, local := strings.CutPrefix(name, driveRoot)
        relative = strings.ReplaceAll(relative, "\\", "/")

        if !available[name] || !local || relative == "." || !fs.ValidPath(relative) ||
            strings.ContainsAny(relative, ":*?\"<>|") ||
            strings.IndexFunc(relative, unsafeExportCharacter) >= 0 {
            return "", nil, fmt.Errorf("invalid or unavailable export selection %q", name)
        }

        delete(available, name)

        data, err := m.Drive.CopyFile(name)

        if err != nil {
            return "", nil, err
        }

        if count == singleFile {
            return downloadName(path.Base(relative)), data, nil
        }

        //keep relative folders and avoid running a compressor on the UI thread
        member, err := archive.CreateHeader(&zip.FileHeader{Name: relative, Method: zip.Store})

        if err != nil {
            return "", nil, err
        }

        if _, err := member.Write(data); err != nil {
            return "", nil, err
        }
    }

    if err := archive.Close(); err != nil {
        return "", nil, err
    }

    return archiveName, output.Bytes(), nil
}

// unsafeExportCharacter rejects control characters that can hide an extension.
func unsafeExportCharacter(r rune) bool {
    return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
}

// downloadName preserves familiar document names while keeping an executable
// or unknown guest type from choosing the host's download extension.
func downloadName(base string) string {
    switch strings.ToLower(path.Ext(base)) {
        case ".bin", ".txt", ".log", ".pas", ".xml", ".bmp", ".bma", ".ico", ".png",
            ".gif", ".jpg", ".jpeg", ".tif", ".tiff", ".pcx", ".tga", ".met", ".sav", ".dsg":
            return base
    }

    return base + ".bin"
}
