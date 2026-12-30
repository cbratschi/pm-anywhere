package workspace

import (
    "os"
    "path/filepath"
    "testing"

    pm "pmanywhere/runtime"
)

// TestPendingMountIdentity checks two complete restarts with identical file
// contents and a new file identity. The original guest edit remains available
// for export without granting the replacement the old file's authorization.
func TestPendingMountIdentity(t *testing.T) {
    const (
        drive     = "D"
        leaf      = "NOTE.TXT"
        guestPath = "D:\\NOTE.TXT"
        original  = "initial note"
        revised   = "pending guest note"
        writable  = true
    )

    dir, folder := t.TempDir(), t.TempDir()
    target := filepath.Join(folder, leaf)
    initial := guardFixture(t, dir)
    guest := pm.NewDrive()

    requireStep(t, os.WriteFile(target, []byte(original), fixtureFileMode))
    requireStep(t, initial.MountFolder(guest, drive, folder, writable))

    edited := pm.NewDrive()
    desired := map[string][]byte{leaf: []byte(revised)}

    requireStep(t, edited.MountMode(drive, desired, writable))
    requireStep(t, initial.Checkpoint(edited, false))
    initial.Close()

    //keep the original alive so the file system cannot recycle its identifier
    prior := filepath.Join(t.TempDir(), leaf)

    requireStep(t, os.Rename(target, prior))
    requireStep(t, os.WriteFile(target, []byte(original), fixtureFileMode))

    for _, stage := range []string{"restart", "retry"} {
        reopened := guardFixture(t, dir)
        session := pm.NewDrive()

        requireStep(t, reopened.Restore(session))

        if warnings := reopened.RestoreMounts(session); len(warnings) == 0 {
            t.Fatal(stage, "accepted a host replacement")
        }

        if err := reopened.Checkpoint(session, true); err == nil {
            t.Fatal(stage, "authorized an overwrite on retry")
        }

        reopened.Close()

        manager := guardFixture(t, dir)
        preview, warnings, err := manager.Preview()

        requireStep(t, err)

        saved, err := preview.CopyVolumeFile(guestPath)

        requireStep(t, err)

        if string(saved) != revised || len(warnings) == 0 || preview.Writable(drive) {
            t.Fatalf("%s lost read-only guest data: %q, %v", stage, saved, warnings)
        }

        manager.Close()
        checkHostDocument(t, target, original)
    }

    //restoring the exact source allows normal progress without forcing a save
    requireStep(t, os.Rename(target, filepath.Join(t.TempDir(), leaf)))
    requireStep(t, os.Rename(prior, target))

    recovered := guardFixture(t, dir)
    session := pm.NewDrive()

    requireStep(t, recovered.Restore(session))

    if failures := recovered.RestoreMounts(session); len(failures) != 0 {
        t.Fatal("refused the original host file", failures)
    }

    requireStep(t, recovered.Checkpoint(session, true))
    checkHostDocument(t, target, revised)
}

// TestRecoveryIdentityLoss proves that losing one SQLite guard cannot
// downgrade a protected journal to a byte-only comparison.
func TestRecoveryIdentityLoss(t *testing.T) {
    dir, folder, journal := pendingFixture(t)
    profile := guardFixture(t, dir)

    const oneRow = 1 // Only A lost its persistent identity.

    result, err := profile.database.Exec("DELETE FROM file_guard WHERE volume='C' AND name='A'")

    requireStep(t, err)

    removed, err := result.RowsAffected()

    requireStep(t, err)

    if removed != oneRow {
        t.Fatalf("removed %d file guards", removed)
    }

    profile.Close()

    reopened, err := OpenSaved(dir)

    if err == nil {
        reopened.Close()
        t.Fatal("opened an unverifiable journal")
    }

    for _, name := range []string{"A", "B"} {
        checkHostDocument(t, filepath.Join(folder, name), "original")
        checkHostDocument(t, filepath.Join(journal, "desired", name), "edited")
    }
}

// TestRecoveryWithoutIdentities models an old verified journal with only
// file content hashes. The manager can export its data without replaying it.
func TestRecoveryWithoutIdentities(t *testing.T) {
    dir, folder, _ := pendingFixture(t)
    profile := guardFixture(t, dir)
    baseline := treeDigest(profile.state.Native.Pending.Base)

    _, err := profile.database.Exec("UPDATE volume_guard SET base_hash=? WHERE volume='C'", baseline)

    requireStep(t, err)

    _, err = profile.database.Exec("DROP TABLE file_guard")

    requireStep(t, err)
    profile.Close()

    reopened := guardFixture(t, dir)

    if err := reopened.Restore(pm.NewDrive()); err == nil {
        t.Fatal("old journal replaced a file without its identity")
    }

    preview, warnings, err := reopened.Preview()

    requireStep(t, err)

    data, err := preview.CopyFile("C:\\A")

    if err != nil || string(data) != "edited" || len(warnings) == 0 {
        t.Fatal("pending copy unavailable", err, warnings)
    }

    checkHostDocument(t, filepath.Join(folder, "A"), "original")
    checkHostDocument(t, filepath.Join(folder, "B"), "original")
}

// TestWritableMountFolderChange uses a real profile and an initially
// empty drive. There is no file guard to catch the replaced directory.
func TestWritableMountFolderChange(t *testing.T) {
    const (
        drive    = "D"
        writable = true
        name     = "NEW.TXT"
        text     = "guest edit"
    )

    profile := guardFixture(t, t.TempDir())
    parent := t.TempDir()
    original := filepath.Join(parent, "original")
    selected := filepath.Join(parent, "selected")
    edited := pm.NewDrive()
    entries := map[string][]byte{name: []byte(text)}

    requireStep(t, os.Mkdir(selected, fixtureFolderMode))
    requireStep(t, profile.MountFolder(pm.NewDrive(), drive, selected, writable))
    requireStep(t, edited.MountMode(drive, entries, writable))
    requireStep(t, os.Rename(selected, original))
    requireStep(t, os.Mkdir(selected, fixtureFolderMode))

    if err := profile.Checkpoint(edited, true); err == nil {
        t.Fatal("wrote a new document to a replacement directory")
    }

    for _, folder := range []string{original, selected} {
        if _, err := os.Lstat(filepath.Join(folder, name)); !os.IsNotExist(err) {
            t.Fatal("unexpected document after conflict", err)
        }
    }

    pending := profile.state.Mounts[drive].Pending

    if pending == nil || string(pending.Desired[name]) != text {
        t.Fatal("the conflict lost the guest edit")
    }

    requireStep(t, os.Rename(selected, filepath.Join(parent, "unrelated")))
    requireStep(t, os.Rename(original, selected))
    requireStep(t, profile.Checkpoint(edited, true))
    checkHostDocument(t, filepath.Join(selected, name), text)
}
