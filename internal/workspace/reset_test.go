package workspace

import (
    "bytes"
    "os"
    "path/filepath"
    "testing"
    "time"

    pm "pmanywhere/runtime"
)

// TestResetAndRestore checks both directions on a real private SQLite drive.
// The remembered writable mount stays untouched even when its contents change.
func TestResetAndRestore(t *testing.T) {
    const (
        key      = "writer"
        document = "C:\\DRAFT.TXT"
        oldText  = "first draft"
        newText  = "new document"
        hostText = "external edit"
    )

    base, host := t.TempDir(), t.TempDir()
    dir := filepath.Join(base, key)
    file := filepath.Join(host, "HOST.TXT")

    save := func(content string, mount bool) {
        t.Helper()

        p, err := Open(dir, key)

        if err != nil {
            t.Fatal(err)
        }

        defer p.Close()

        if recovery, err := OpenRecovery(base, key); err == nil {
            recovery.Close()
            t.Fatal("reset could lock an open guest")
        }

        d := pm.NewDrive()

        defer d.Close()

        if mount {
            if err := p.MountFolder(d, "D", host, true); err != nil {
                t.Fatal(err)
            }
        }

        if _, err = d.Put(document, []byte(content)); err != nil {
            t.Fatal(err)
        }

        if err := p.Checkpoint(d, false); err != nil {
            t.Fatal(err)
        }
    }

    verify := func(content string, mount bool) {
        t.Helper()

        p, err := OpenSaved(dir)

        if err != nil {
            t.Fatal(err)
        }

        defer p.Close()

        d := pm.NewDrive()

        defer d.Close()

        if err := p.Restore(d); err != nil {
            t.Fatal(err)
        }

        data, err := d.CopyVolumeFile(document)

        if err != nil || string(data) != content {
            t.Fatalf("restored document %q: %v", data, err)
        }

        mounts := p.MountDescriptions()

        if mount && (len(mounts) != 1 || !mounts[0].ReadWrite || mounts[0].Folder != host) ||
            !mount && len(mounts) != 0 {
            t.Fatalf("restored mount settings %+v", mounts)
        }
    }

    save(oldText, true)

    recovery, err := OpenRecovery(base, key)

    if err != nil {
        t.Fatal(err)
    }

    if err := recovery.Reset(); err != nil {
        t.Fatal(err)
    }

    recovery.Close()

    if ProfileExists(dir) || ProfileInitialized(dir) {
        t.Fatal("reset kept the active drive")
    }

    if err := os.WriteFile(file, []byte(hostText), privateFile); err != nil {
        t.Fatal(err)
    }

    save(newText, false)
    verify(newText, false)

    for _, want := range []string{oldText, newText} {
        recovery, err = OpenRecovery(base, key)

        if err != nil {
            t.Fatal(err)
        }

        if len(recovery.Saved) != 1 || recovery.Restore(time.Time{}) == nil {
            t.Fatalf("expected a single selectable restore point: %v", recovery.Saved)
        }

        if err := recovery.Restore(recovery.Saved[0]); err != nil {
            t.Fatal(err)
        }

        recovery.Close()
        verify(want, want == oldText)

        if got, err := os.ReadFile(file); err != nil || string(got) != hostText {
            t.Fatalf("workspace operation touched host files: %q, %v", got, err)
        }
    }
}

// TestInterruptedReset simulates abrupt shutdown between renaming the
// database and moving C:. A damaged database must not prevent recovery.
func TestInterruptedReset(t *testing.T) {
    const key = "sample"

    base := t.TempDir()
    dir := filepath.Join(base, key)
    original := []byte("not a database")
    pending := filepath.Join(dir, savingDirectory)
    c := filepath.Join(dir, nativeDriveDirectory)

    for _, path := range []string{pending, c} {
        if err := os.MkdirAll(path, privateDirectory); err != nil {
            t.Fatal(err)
        }
    }

    if err := os.WriteFile(filepath.Join(pending, databaseFile), original, privateFile); err != nil {
        t.Fatal(err)
    }

    if p, err := Open(dir, key); err == nil {
        p.Close()
        t.Fatal("launch mixed partial and new saves")
    }

    recovery, err := OpenRecovery(base, key)

    if err != nil {
        t.Fatal(err)
    }

    if !recovery.Interrupted() {
        t.Fatal("missing pending operation")
    }

    if err := recovery.Finish(); err != nil {
        t.Fatal(err)
    }

    recovery.Close()

    recovery, err = OpenRecovery(base, key)

    if err != nil {
        t.Fatal(err)
    }

    defer recovery.Close()

    if len(recovery.Saved) != 1 || recovery.Current {
        t.Fatalf("unfinished backup: %+v", recovery)
    }

    if err := recovery.Restore(recovery.Saved[0]); err != nil {
        t.Fatal(err)
    }

    got, err := os.ReadFile(filepath.Join(dir, databaseFile))

    if err != nil || !bytes.Equal(got, original) || !ProfileInitialized(dir) {
        t.Fatalf("recovery changed the original save: %q, %v", got, err)
    }
}

// TestResetBoundaries rejects shared or indirect workspaces and leaves
// unexpected entries untouched, including symlinks on a private drive.
func TestResetBoundaries(t *testing.T) {
    base := t.TempDir()
    key := "private"
    dir := filepath.Join(base, key)

    for _, name := range []string{SharedDirectory, key} {
        if err := os.Mkdir(filepath.Join(base, name), privateDirectory); err != nil {
            t.Fatal(err)
        }
    }

    for _, name := range []string{SharedDirectory, ".", "..", "../private", ".sessions", "a/b", "a\\b"} {
        if r, err := OpenRecovery(base, name); err == nil {
            r.Close()
            t.Fatalf("accepted unsafe workspace %q", name)
        }
    }

    link := filepath.Join(dir, nativeDriveDirectory)

    if err := os.Symlink(t.TempDir(), link); err != nil {
        t.Skipf("cannot create symlink: %v", err)
    }

    r, err := OpenRecovery(base, key)

    if err != nil {
        t.Fatal(err)
    }

    defer r.Close()

    if r.Reset() == nil || r.Interrupted() {
        t.Fatal("unsafe entry started a reset")
    }

    if _, err := os.Readlink(link); err != nil {
        t.Fatal(err)
    }
}
