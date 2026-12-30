package workspace

import (
    "os"
    "path/filepath"
    "sync"
    "testing"
)

// TestActivityReaders exercises a child publishing activity while its
// launcher polls the same file. Readers must see complete snapshots and
// must leave the writer free to replace a snapshot on Windows.
func TestActivityReaders(t *testing.T) {
    const (
        key           = "test"
        initialStarts = 1  // Publish the first complete snapshot before the reader starts.
        updates       = 64 // Exercise overlapping opens and renames on a fast local volume.
    )

    dir := t.TempDir()
    increment := func(entry ApplicationActivity) ApplicationActivity {
        entry.Starts++

        return entry
    }

    requireStep(t, UpdateLauncherActivity(dir, key, increment))

    var readers sync.WaitGroup

    ready := make(chan struct{})
    stop := make(chan struct{})

    observeSnapshots := func() {
        close(ready)

        last := uint64(initialStarts)

        for {
            select {
            case <-stop:
                return

            default:
            }

            records, err := ReadLauncherActivity(dir)

            if err != nil {
                t.Error(err)

                return
            }

            if n := records[key].Starts; n < last {
                t.Errorf("launch count went from %d to %d", last, n)

                return
            }

            last = records[key].Starts
        }
    }

    readers.Go(observeSnapshots)

    defer func() {
        close(stop)
        readers.Wait()
    }()

    <-ready

    for range updates {
        requireStep(t, UpdateLauncherActivity(dir, key, increment))
    }

    entries, err := ReadLauncherActivity(dir)

    requireStep(t, err)

    if got := entries[key].Starts; got != initialStarts + updates {
        t.Fatalf("recorded %d starts after the initial launch and %d updates", got, updates)
    }
}

// TestActivityOutsideProfile verifies that launcher reads cannot follow
// a substituted snapshot link outside the selected directory.
func TestActivityOutsideProfile(t *testing.T) {
    dir := t.TempDir()
    other := filepath.Join(t.TempDir(), "separate.json")

    requireStep(t, os.WriteFile(other, []byte(`{"test":{"Starts":4}}`), fixtureFileMode))

    if err := os.Symlink(other, filepath.Join(dir, launcherActivityFile)); err != nil {
        t.Skipf("file links unavailable: %v", err)
    }

    if records, err := ReadLauncherActivity(dir); err == nil || len(records) != 0 {
        t.Fatal("read a snapshot from outside the launcher directory")
    }
}
