package workspace

import (
    "bytes"
    "compress/gzip"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "testing"

    "pmanywhere/internal/drivequota"
    pm "pmanywhere/runtime"
)

// TestManagerImportQuota checks the session file limit against both a
// remembered read-only folder and an offline writable folder with edits.
func TestManagerImportQuota(t *testing.T) {
    t.Run("read-only", func(t *testing.T) {
        checkManagerImportQuota(t, false)
    })

    t.Run("pending", func(t *testing.T) {
        checkManagerImportQuota(t, true)
    })
}

// checkManagerImportQuota reserves the final slot for a new C: file and
// verifies that the next import cannot hide an E: file from preview or launch.
func checkManagerImportQuota(t *testing.T, pending bool) {
    t.Helper()

    const (
        startup = "C:\\PROGRAM"
        last    = "C:\\IMPORT\\LAST"
        extra   = "C:\\IMPORT\\EXTRA"
        mounted = "E:\\ORIGINAL"
        saved   = "unchanged"
        edited  = "guest edit"
    )

    dir, filler, parent := t.TempDir(), t.TempDir(), t.TempDir()
    folder := filepath.Join(parent, "selected")
    host := filepath.Join(folder, "ORIGINAL")
    p := guardFixture(t, dir)
    d := pm.NewDrive()

    requireStep(t, os.Mkdir(folder, fixtureFolderMode))
    requireStep(t, os.WriteFile(host, []byte(saved), fixtureFileMode))

    const reserved = 3 // The startup file, the mounted document and the final valid import.

    for index := 0; index < drivequota.Files - reserved; index++ {
        file := filepath.Join(filler, fmt.Sprintf("FILE%d", index))

        requireStep(t, os.WriteFile(file, []byte(saved), fixtureFileMode))
    }

    _, err := d.Put(startup, []byte(saved))

    requireStep(t, err)
    requireStep(t, p.MountFolder(d, "D", filler, false))
    requireStep(t, p.MountFolder(d, "E", folder, pending))

    expected := saved

    if pending {
        volume, err := d.SnapshotVolume("E")

        requireStep(t, err)

        expected = edited
        volume.Entries["ORIGINAL"] = []byte(expected)
        mapping := p.state.Mounts["E"]
        mapping.Pending = &Pending{Base: p.baseline["E"], Desired: volume.Entries, Guards: mapping.sources}
        p.state.Mounts["E"] = mapping

        requireStep(t, p.save())

        folder = filepath.Join(parent, "offline")

        requireStep(t, os.Rename(filepath.Dir(host), folder))
    }

    p.Close()

    manager := guardFixture(t, dir)

    requireStep(t, manager.ImportFile(last, []byte(saved)))

    if err = manager.ImportFile(extra, []byte(saved)); err == nil {
        t.Error("import displaced a saved drive")
    }

    manager.Close()

    reopened := guardFixture(t, dir)
    view, warnings, err := reopened.Preview()

    requireStep(t, err)

    for name, want := range map[string]string{last: saved, mounted: expected} {
        data, err := view.CopyVolumeFile(name)

        if err != nil || string(data) != want {
            t.Errorf("%s = %q, want %q (%v, %v)", name, data, want, warnings, err)
        }
    }

    if _, err := view.CopyFile(extra); err == nil {
        t.Error("rejected import persisted")
    }

    checkHostDocument(t, filepath.Join(folder, "ORIGINAL"), saved)

    if pending {
        requireStep(t, os.Rename(folder, filepath.Dir(host)))
    }

    guest := pm.NewDrive()

    requireStep(t, reopened.Restore(guest))

    if failures := reopened.RestoreMounts(guest); len(failures) != 0 {
        t.Fatal(failures)
    }

    data, err := guest.CopyVolumeFile(mounted)

    if err != nil || string(data) != expected || guest.Writable("E") != pending {
        t.Errorf("reopened %s = %q, writable = %t (%v)", mounted, data, guest.Writable("E"), err)
    }

    checkHostDocument(t, host, saved)
}

// interruptedLegacySave leaves a native JSON profile with the guest edit
// recorded in its journal while the original document remains on disk.
func interruptedLegacySave(t *testing.T) (string, []byte) {
    t.Helper()

    const document = "C:\\DOC.TXT"

    dir := t.TempDir()
    p := guardFixture(t, dir)
    p.state.Version = nativeJSONVersion
    d := pm.NewDrive()
    _, err := d.Put(document, []byte("original"))

    requireStep(t, err)
    requireStep(t, p.Checkpoint(d, true))

    _, err = d.Put(document, []byte("edited"))

    requireStep(t, err)

    image, err := d.SnapshotVolume("C")

    requireStep(t, err)
    requireStep(t, p.prepareNative(image))
    requireStep(t, p.save())
    p.Close()

    raw, err := os.ReadFile(filepath.Join(dir, profileFile))

    requireStep(t, err)

    return dir, raw
}

// TestMigrationReplayRestart simulates closing the converter after C: has
// caught up but before SQLite publication. The next attempt must recognize
// both the original legacy bytes and the already synchronized guest file.
func TestMigrationReplayRestart(t *testing.T) {
    dir, original := interruptedLegacySave(t)
    p := guardFixture(t, dir)

    requireStep(t, p.createLegacyBackup(original, false))
    requireStep(t, p.restoreNative(pm.NewDrive(), false))
    p.Close()

    actual, err := os.ReadFile(filepath.Join(dir, profileFile))

    if err != nil || !bytes.Equal(actual, original) {
        t.Fatalf("recovery rewrote the active legacy file before publication: %v", err)
    }

    retry := guardFixture(t, dir)

    requireStep(t, retry.MigrateNative())
    checkHostDocument(t, filepath.Join(dir, nativeDriveDirectory, "DOC.TXT"), "edited")
}

// TestLegacyPendingMigration checks recovery cannot rewrite the legacy
// source before verifying its identity and preserving the exact backup.
func TestLegacyPendingMigration(t *testing.T) {
    t.Run("backup", func(t *testing.T) {
        dir, original := interruptedLegacySave(t)
        p := guardFixture(t, dir)

        requireStep(t, p.MigrateNative())
        checkHostDocument(t, filepath.Join(dir, nativeDriveDirectory, "DOC.TXT"), "edited")

        backup, err := os.ReadFile(filepath.Join(dir, legacyBackupFile))

        requireStep(t, err)

        reader, err := gzip.NewReader(bytes.NewReader(backup))

        requireStep(t, err)

        restored, err := io.ReadAll(reader)

        requireStep(t, err)
        requireStep(t, reader.Close())

        if !bytes.Equal(restored, original) {
            t.Fatal("backup did not preserve the pending JSON")
        }
    })

    for _, variant := range []string{"changed source", "changed document", "existing backup"} {
        t.Run(variant, func(t *testing.T) {
            dir, original := interruptedLegacySave(t)
            p := guardFixture(t, dir)
            source := filepath.Join(dir, profileFile)
            document := filepath.Join(dir, nativeDriveDirectory, "DOC.TXT")
            backup := filepath.Join(dir, legacyBackupFile)
            want := "original"

            switch variant {
                case "changed source":
                    original = append(original, '\n')

                    requireStep(t, os.WriteFile(source, original, fixtureFileMode))

                case "changed document":
                    want = "external"

                    requireStep(t, os.WriteFile(document, []byte(want), fixtureFileMode))

                case "existing backup":
                    requireStep(t, os.WriteFile(backup, []byte("previous"), fixtureFileMode))
            }

            if err := p.MigrateNative(); err == nil {
                t.Error("migration ignored a conflict")
            }

            checkHostDocument(t, document, want)

            actual, err := os.ReadFile(source)

            if err != nil || !bytes.Equal(actual, original) {
                t.Fatal("legacy source was overwritten", err)
            }

            if variant == "existing backup" {
                checkHostDocument(t, backup, "previous")
            }

            if _, err := os.Lstat(filepath.Join(dir, databaseFile)); !os.IsNotExist(err) {
                t.Fatal("migration created a database despite a conflict", err)
            }

            if variant == "changed document" {
                //the conflict left the original backup in place for a verified retry
                p.Close()
                requireStep(t, os.WriteFile(document, []byte("original"), fixtureFileMode))

                retry := guardFixture(t, dir)

                requireStep(t, retry.MigrateNative())
                checkHostDocument(t, document, "edited")
            }
        })
    }
}
