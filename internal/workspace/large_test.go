package workspace

import (
    "bytes"
    "os"
    "path/filepath"
    "testing"

    "pmanywhere/internal/hostfile"
    pm "pmanywhere/runtime"
)

// TestLargeWorkspaceRestart exercises native C:, both mount modes and
// a failed writeback across profile lifetimes. A stale source must never
// discard a mapped pending copy when the original drive closes.
func TestLargeWorkspaceRestart(t *testing.T) {
    if !hostfile.Native {
        t.Skip("requires private native storage")
    }

    const (
        leaf       = "LARGE.DAT"
        saved      = "C:\\LARGE.DAT"
        locked     = "D:\\LARGE.DAT"
        editable   = "E:\\LARGE.DAT"
        readOnly   = false
        readWrite  = true
        syncMounts = true
        original   = "original"
        changed    = "edited in OS/2"
        outside    = "edited on host"
    )

    dir, ro, rw := t.TempDir(), t.TempDir(), t.TempDir()
    source := filepath.Join(ro, leaf)
    target := filepath.Join(rw, leaf)

    largeFixture(t, source, original)
    largeFixture(t, target, original)

    var views hostfile.Scope

    defer views.Close()

    initial, err := views.Open(source)

    requireStep(t, err)

    path := filepath.Join(t.TempDir(), leaf)

    largeFixture(t, path, changed)

    desired, err := views.Open(path)

    requireStep(t, err)

    first := guardFixture(t, dir)
    drive := pm.NewDrive()

    defer drive.Close()

    _, err = drive.PutReader(saved, bytes.NewReader(initial), len(initial))

    requireStep(t, err)
    requireStep(t, first.MountFolder(drive, "D", ro, readOnly))
    requireStep(t, first.MountFolder(drive, "E", rw, readWrite))
    requireStep(t, first.Checkpoint(drive, syncMounts))
    drive.Close()
    first.Close()

    second := guardFixture(t, dir)
    restored := pm.NewDrive()

    defer restored.Close()

    requireStep(t, second.Restore(restored))

    if warnings := second.RestoreMounts(restored); len(warnings) != 0 {
        t.Fatal(warnings)
    }

    if restored.Writable("D") || !restored.Writable("E") {
        t.Fatal("mount access mode changed")
    }

    for _, name := range []string{saved, locked, editable} {
        checkLargeFile(t, restored, name, initial)
    }

    //represent the guest's edited volume independently of the host mapping
    edited := pm.NewDrive()

    defer edited.Close()

    _, err = edited.Put(saved, desired)

    requireStep(t, err)
    requireStep(t, edited.Mount("D", map[string][]byte{leaf: initial}))
    requireStep(t, edited.MountMode("E", map[string][]byte{leaf: desired}, readWrite))
    requireStep(t, second.Checkpoint(edited, syncMounts))

    actual, err := views.Open(target)

    requireStep(t, err)

    if !bytes.Equal(actual, desired) {
        t.Fatal("lost the edited tail during writeback")
    }

    largeFixture(t, target, outside)

    if err := second.Checkpoint(restored, syncMounts); err == nil {
        t.Fatal("unexpectedly replaced a concurrent host change")
    }

    second.Close()
    restored.Close()
    edited.Close()

    third := guardFixture(t, dir)
    preview, warnings, err := third.Preview()

    requireStep(t, err)

    defer preview.Close()

    if len(warnings) == 0 || preview.Writable("E") {
        t.Fatal("missing pending writeback warning or writable conflict")
    }

    checkLargeFile(t, preview, editable, initial)

    unchanged, err := views.Open(target)

    requireStep(t, err)

    if !bytes.HasSuffix(unchanged, []byte(outside)) {
        t.Fatal("pending edit replaced the newer host file")
    }
}

// largeFixture creates a sparse file crossing the former 32 MiB native
// volume budget with a recognizable tail.
func largeFixture(t *testing.T, path, tail string) {
    t.Helper()

    const oldVolumeBytes = 32 << 20

    file, err := os.Create(path)

    requireStep(t, err)

    _, err = file.WriteAt([]byte(tail), oldVolumeBytes)

    requireStep(t, err)
    requireStep(t, file.Close())
}

// checkLargeFile compares the whole saved guest file without a heap copy.
func checkLargeFile(t *testing.T, d *pm.Drive, name string, want []byte) {
    t.Helper()

    var views hostfile.Scope

    defer views.Close()

    data, err := d.SnapshotFileIn(name, &views)

    requireStep(t, err)

    if !bytes.Equal(data, want) {
        t.Fatalf("wrong restored file %s, got %d bytes, want %d", name, len(data), len(want))
    }
}
