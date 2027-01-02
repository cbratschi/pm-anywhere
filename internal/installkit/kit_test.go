package installkit

import (
    "bytes"
    "os"
    "path/filepath"
    "testing"

    pm "pmanywhere/runtime"
)

// TestInstallerBoundary keeps a catalog download separate from executing a
// guest or overwriting an earlier download with the same filename.
func TestInstallerBoundary(t *testing.T) {
    drive, err := pm.NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    item, err := Next(drive)

    if err != nil || !item.Setup() || item != bootstrap {
        t.Fatal("expected the original setup archive", item, err)
    }

    for _, key := range []string{"../warpin-setup", "4os2-wpi", "warpin-setup"} {
        if _, err := Stage(drive, key, make([]byte, item.Size)); err == nil || drive.HasPath(item.path()) {
            t.Fatal("invalid archive staged", key)
        }
    }

    const path = "C:\\TEST.WPI"

    data := []byte("existing user file")

    if _, err := stageFile(drive, path, data); err != nil {
        t.Fatal(err)
    }

    if name, err := stageFile(drive, path, data); err != nil || name != path {
        t.Fatal("failed to reuse identical file", name, err)
    }

    if _, err := stageFile(drive, path, bytes.Repeat([]byte{'x'}, len(data))); err == nil {
        t.Fatal("replaced a different file of the same size")
    }

    if kept, err := drive.CopyFile(path); err != nil || !bytes.Equal(kept, data) {
        t.Fatal("conflict changed an existing file", err)
    }
}

// TestOriginalSetup uses a private fixture to verify extraction of only
// the original installer. It does not run the installer or accept a license.
func TestOriginalSetup(t *testing.T) {
    dir := os.Getenv("PMANYWHERE_TEST_WARPIN")

    if dir == "" {
        t.Skip("set PMANYWHERE_TEST_WARPIN to the verified private fixture directory")
    }

    data, err := os.ReadFile(filepath.Join(dir, bootstrap.File))

    if os.IsNotExist(err) {
        t.Skip("optional WarpIN setup ZIP unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    drive, err := pm.NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    name, err := Stage(drive, bootstrap.Key, data)

    if err != nil || name != "C:\\WARPIN-1-0-26.EXE" {
        t.Fatal(name, err)
    }

    const setupBytes = 1263164 // Original member size in the WarpIN 1.0.26 distribution.

    if drive.FileSizes()[name] != setupBytes {
        t.Fatal("unexpected setup executable size")
    }
}
