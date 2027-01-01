//go:build (darwin || linux) && (amd64 || arm64)

package vp

import (
    "errors"
    "fmt"
    "os"
    "strings"
    "testing"

    "golang.org/x/sys/unix"
    "pmanywhere/internal/hostfile"
    pm "pmanywhere/runtime"
)

// TestPromptLargeFiles exercises the high word of FILEFINDBUF4L, a carry
// in DIR's running total and a free-space result above one unsigned ULONG.
// Require a sparse source so the test never streams gigabytes of zeros.
func TestPromptLargeFiles(t *testing.T) {
    const (
        limit    = 12 << 30 // Leave more than 4 GiB free after both files.
        boundary = 1 << 32  // First length that needs the high ULONG.
        carry    = 1 << 16  // Adding the second file carries into the next 16-bit word.
        length   = boundary + carry - 1
        other    = "x"
        unit     = 4096 // Default JFS allocation unit in bytes.
    )

    space, err := hostfile.Usage(os.TempDir())

    if err != nil {
        t.Fatal(err)
    }

    if space.Free < limit {
        t.Skip("DIR quota check needs 12 GiB of reported free space")
    }

    source, err := hostfile.New(length)

    if err != nil {
        t.Fatal(err)
    }

    defer source.Close()

    if _, err := unix.Seek(int(source.Fd()), 0, unix.SEEK_DATA); !errors.Is(err, unix.ENXIO) {
        t.Skip("temporary filesystem cannot verify an empty sparse extent")
    }

    m, err := pm.New("PMCMD.EXE", compilePrompt(t), "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Drive.Close()
    defer m.Close()

    if err := m.EnableWindowedTerminal(); err != nil {
        t.Fatal(err)
    }

    if err := m.EnableCommandSession(); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Drive.SetDiskLimit(limit); err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put("OTHER.BIN", []byte(other)); err != nil {
        t.Fatal(err)
    }

    before, err := m.Drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    //the output file is still empty when DIR calls DosQueryFSInfo
    free := limit - (length + unit - 1) / unit * unit

    for _, data := range before.Entries {
        free -= (len(data) + unit - 1) / unit * unit
    }

    if _, err := m.Drive.PutReader("SPARSE.BIN", source, length); err != nil {
        t.Fatal(err)
    }

    enterCommand(t, m, "dir *.bin > sizes.txt")

    data, err := m.Drive.CopyFile("SIZES.TXT")
    output := string(data)

    if err != nil ||
        !strings.Contains(output, fmt.Sprintf(" %d           0  SPARSE.BIN\r\n", length)) ||
        !strings.Contains(output, fmt.Sprintf(" %d bytes used\r\n", length + len(other))) ||
        !strings.HasSuffix(output, fmt.Sprintf(" %d bytes free\r\n\r\n", free)) {
        t.Fatalf("large DIR output %q, expected %d free: %v", output, free, err)
    }
}
