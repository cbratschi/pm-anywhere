// Package program reads user-selected host files. Guest paths must never be
// passed to this package. A ZIP member stays in memory throughout loading.
package program

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "strings"
    "time"

    "pmanywhere/internal/drivequota"
)

// maxFile caps each archive and the selected uncompressed executable.
const maxFile = drivequota.FileBytes

// IsHelpFile identifies a selected OS/2 book by its file extension. The
// IPF reader validates its contents before the host opens a window.
func IsHelpFile(name string) bool {
    ext := filepath.Ext(name)

    return strings.EqualFold(ext, ".hlp") || strings.EqualFold(ext, ".inf")
}

// ReadFile reads a bounded regular file for import into a private drive.
func ReadFile(path string) ([]byte, error) {
    data, _, err := readDatedFile(path)

    return data, err
}

// readDatedFile takes the modification time from the same open descriptor
// as the imported bytes. No other host metadata is passed to the drive.
// It reports open, stat and read errors and rejects nonregular or oversized files.
func readDatedFile(path string) ([]byte, time.Time, error) {
    f, err := os.Open(path)

    if err != nil {
        return nil, time.Time{}, err
    }

    defer f.Close()

    st, err := f.Stat()

    if err != nil {
        return nil, time.Time{}, err
    }

    if !st.Mode().IsRegular() || st.Size() > maxFile {
        return nil, time.Time{}, fmt.Errorf("expected a regular file up to 16 MiB")
    }

    b, err := io.ReadAll(io.LimitReader(f, maxFile + 1))

    if len(b) > maxFile {
        return nil, time.Time{}, fmt.Errorf("file too large")
    }

    return b, st.ModTime().Local(), err
}

// DataRoot finds application data next to an installed executable or one
// directory above a local release build in a PM Anywhere source checkout.
func DataRoot(exe string) string {
    dir := filepath.Dir(exe)
    parent := filepath.Dir(dir)

    if strings.EqualFold(filepath.Base(dir), "release") {
        if _, err := os.Stat(filepath.Join(parent, "go.mod")); err == nil {
            return parent
        }
    }

    return dir
}

// Read accepts a raw executable or a ZIP file with one selected executable.
func Read(path, member string) (string, []byte, error) {
    b, err := ReadFile(path)

    if err != nil {
        return "", nil, err
    }

    return Decode(filepath.Base(path), b, member)
}

// Decode returns the display name and executable data from a local buffer.
// ZIP auto-selection considers only EXEs. Callers can select a RUN helper
// explicitly. Ambiguous, missing or oversized inputs return an error.
func Decode(name string, b []byte, member string) (string, []byte, error) {
    if len(b) > maxFile {
        return "", nil, fmt.Errorf("file too large")
    }

    if strings.EqualFold(name, PMViewInstaller) {
        data, err := pmViewTrial(b)

        if err != nil {
            return "", nil, err
        }

        return "PMVIEW.EXE", data, nil
    }

    if bytes.HasPrefix(b, []byte("PK")) {
        z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))

        if err != nil {
            return "", nil, err
        }

        var found *zip.File

        for _, f := range z.File {
            ext := strings.ToUpper(filepath.Ext(f.Name))

            if ext != ".EXE" && (member == "" || ext != ".RUN") {
                continue
            }

            if member != "" && !strings.EqualFold(f.Name, member) {
                continue
            }

            if found != nil {
                return "", nil, fmt.Errorf("multiple executables, specify -member")
            }

            found = f
        }

        if found == nil || found.UncompressedSize64 > maxFile {
            return "", nil, fmt.Errorf("missing or oversized executable")
        }

        r, err := found.Open()

        if err != nil {
            return "", nil, err
        }

        defer r.Close()

        b, err = io.ReadAll(io.LimitReader(r, maxFile + 1))

        if err != nil {
            return "", nil, err
        }

        if len(b) > maxFile {
            return "", nil, fmt.Errorf("oversized EXE")
        }

        name = filepath.Base(strings.ReplaceAll(found.Name, "\\", "/"))
    }

    return strings.ToUpper(name), b, nil
}
