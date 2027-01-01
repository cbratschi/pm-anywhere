package hostfile

import (
    "bytes"
    "io"
    "testing"
)

// TestSnapshotLifetime verifies that a caller can close and replace the
// input without changing a single byte in an outstanding read-only view.
func TestSnapshotLifetime(t *testing.T) {
    const (
        marker = "retained tail"
        size   = MemoryBytes + len(marker)
    )

    var views Scope

    defer views.Close()

    if !Native {
        if _, err := views.Snapshot(bytes.NewReader(nil), size); err == nil {
            t.Fatal("portable snapshot exceeded its memory budget")
        }

        return
    }

    file, err := New(size)

    if err != nil {
        t.Fatal(err)
    }

    defer file.Close()

    if _, err := file.WriteAt([]byte(marker), MemoryBytes); err != nil {
        t.Fatal(err)
    }

    data, _, err := views.Read(file)

    if err != nil {
        t.Fatal(err)
    }

    if position, err := file.Seek(0, io.SeekCurrent); err != nil || position != 0 {
        t.Fatal(position, err)
    }

    if err := file.Truncate(0); err != nil {
        t.Fatal(err)
    }

    if len(views.views) == 0 || len(data) != size || data[0] != 0 || string(data[MemoryBytes:]) != marker {
        t.Fatal("snapshot changed after source truncation")
    }

    if _, err := views.Snapshot(file, size); err == nil {
        t.Fatal("accepted a short source")
    }

    if err := views.Close(); err != nil || len(views.views) != 0 {
        t.Fatal("unreleased views", err)
    }
}

// TestVolumeSpace checks that the allocation report describes the selected
// filesystem and stays private on targets without host-backed storage.
func TestVolumeSpace(t *testing.T) {
    if !Native {
        return
    }

    space, err := Usage(t.TempDir())

    if err != nil || space.Total <= 0 || space.Free <= 0 || space.Free > space.Total {
        t.Fatal(space, err)
    }
}
