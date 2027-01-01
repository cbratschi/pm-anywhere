// Package program reads user-selected host files. Guest paths must never be
// passed to this package. A ZIP member stays in memory throughout loading.
package program

import (
    "bytes"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "strings"
    "time"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/hostlib"
)

// maxFile bounds portable files, in-memory archives and expanded ZIP inputs.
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

// ReadFileInRoot reads a bounded regular file below dir. The confined open
// allows a concurrent publisher to replace the file on Windows while this
// reader finishes reading the previous snapshot.
func ReadFileInRoot(dir, name string) ([]byte, error) {
    f, err := os.OpenInRoot(dir, name)

    if err != nil {
        return nil, err
    }

    defer f.Close()

    data, _, err := readBoundedFile(f)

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

    return readBoundedFile(f)
}

// readBoundedFile reads the contents and timestamp of an open regular
// file, enforcing the size limit even when the file grows during the read.
// The caller owns the file and closes it.
func readBoundedFile(f *os.File) ([]byte, time.Time, error) {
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

// DataRoot finds application data in a macOS app's Resources directory,
// next to an unpacked host, or above a local release build in a checkout.
func DataRoot(exe string) string {
    if contents := hostlib.BundleContents(exe); contents != "" {
        return filepath.Join(contents, "Resources")
    }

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

// validImageSize permits a large raw executable or DLL on native hosts.
// Only the LX decoder accepts the actual tables. An MZ stub cannot
// bypass the separate ZIP limits or the trial installer verification.
func validImageSize(data []byte) bool {
    return len(data) <= maxFile || hostfile.Native &&
        (bytes.HasPrefix(data, []byte("MZ")) || bytes.HasPrefix(data, []byte("LX")))
}

// Decode returns the display name and executable data from a local buffer.
// ZIP auto-selection considers only EXEs. Callers can select a RUN helper
// explicitly. A selected member requires a regular, unambiguous ZIP path.
// Reject invalid or oversized inputs before reading any executable data.
func Decode(name string, b []byte, member string) (string, []byte, error) {
    if !validImageSize(b) || len(b) > maxFile && strings.EqualFold(name, PMViewInstaller) {
        return "", nil, fmt.Errorf("file too large")
    }

    if strings.EqualFold(name, PMViewInstaller) {
        data, err := pmViewTrial(b)

        if err != nil {
            return "", nil, err
        }

        return "PMVIEW.EXE", data, nil
    }

    _, found, err := selectedImage(b, member)

    if err != nil {
        return "", nil, err
    }

    if found == nil {
        if strings.EqualFold(filepath.Ext(name), ".zip") {
            return "", nil, fmt.Errorf("expected a ZIP archive")
        }

        return strings.ToUpper(name), b, nil
    }

    b, err = readLibrary(found, maxFile)

    if err != nil {
        return "", nil, err
    }

    if len(b) > maxFile {
        return "", nil, fmt.Errorf("oversized EXE")
    }

    name = filepath.Base(strings.ReplaceAll(found.Name, "\\", "/"))

    return strings.ToUpper(name), b, nil
}
