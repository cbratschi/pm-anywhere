package workspace

import (
    "os"
    "path/filepath"
    "testing"

    pm "pmanywhere/runtime"
)

// These test permissions keep the fixture files and directories private.
const (
    fixtureFileMode    = 0600
    fixtureFolderMode  = 0700
    fixtureApplication = "recovery-test"
)

// guardFixture opens a disposable workspace under its ordinary profile lock.
func guardFixture(t *testing.T, dir string) *Profile {
    t.Helper()

    p, err := Open(dir, fixtureApplication)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(p.Close)

    return p
}

// requireStep stops a recovery fixture at the operation that failed.
func requireStep(t *testing.T, err error) {
    t.Helper()

    if err != nil {
        t.Fatal(err)
    }
}

// checkHostDocument checks the actual file independently of the virtual drive.
func checkHostDocument(t *testing.T, name, want string) {
    t.Helper()

    data, err := os.ReadFile(name)

    if err != nil || string(data) != want {
        t.Fatalf("%s contains %q, want %q (%v)", name, data, want, err)
    }
}

// pendingFixture stops after SQLite has committed a two-document intent,
// before the first C drive file is replaced.
func pendingFixture(t *testing.T) (dir, drive, recovery string) {
    t.Helper()

    dir = t.TempDir()
    p := guardFixture(t, dir)
    d := pm.NewDrive()

    for _, contents := range []string{"original", "edited"} {
        for _, key := range []string{"C:\\A", "C:\\B"} {
            _, err := d.Put(key, []byte(contents))

            requireStep(t, err)
        }

        if contents == "original" {
            requireStep(t, p.Checkpoint(d, true))
        }
    }

    image, err := d.SnapshotVolume("C")

    requireStep(t, err)
    requireStep(t, p.prepareNative(image))
    requireStep(t, p.save())

    drive, err = p.NativeDirectory()

    requireStep(t, err)

    recovery = filepath.Join(dir, p.recovery["C"])

    p.Close()

    return dir, drive, recovery
}

// TestRecoveryManifest proves both halves of the journal are checked before
// a missing or modified copy can be treated as an intentional change.
func TestRecoveryManifest(t *testing.T) {
    for _, tree := range []string{"base", "desired"} {
        t.Run(tree, func(t *testing.T) {
            dir, drive, journal := pendingFixture(t)
            staged := filepath.Join(journal, tree, "A")

            if tree == "desired" {
                requireStep(t, os.Rename(staged, filepath.Join(dir, "removed")))
            } else {
                requireStep(t, os.WriteFile(staged, []byte("wrong"), fixtureFileMode))
            }

            p, err := OpenSaved(dir)

            if err == nil {
                p.Close()

                t.Fatal("damaged journal accepted")
            }

            checkHostDocument(t, filepath.Join(drive, "A"), "original")
            checkHostDocument(t, filepath.Join(drive, "B"), "original")
            checkHostDocument(t, filepath.Join(journal, "desired", "B"), "edited")
        })
    }
}

// TestRecoveryResume distinguishes a completed first operation from a real
// conflict. Neither an unrelated edit nor a missing document is overwritten.
func TestRecoveryResume(t *testing.T) {
    for _, variant := range []string{"partial", "concurrent", "missing", "replaced"} {
        t.Run(variant, func(t *testing.T) {
            dir, drive, journal := pendingFixture(t)
            a, b := filepath.Join(drive, "A"), filepath.Join(drive, "B")

            switch variant {
                case "partial":
                    requireStep(t, os.WriteFile(a, []byte("edited"), fixtureFileMode))

                case "concurrent":
                    requireStep(t, os.WriteFile(a, []byte("external"), fixtureFileMode))

                case "missing":
                    requireStep(t, os.Remove(a))

                case "replaced":
                    requireStep(t, os.Rename(drive, filepath.Join(dir, "moved")))
                    requireStep(t, os.Mkdir(drive, fixtureFolderMode))
                    requireStep(t, os.WriteFile(a, []byte("original"), fixtureFileMode))
                    requireStep(t, os.WriteFile(b, []byte("original"), fixtureFileMode))
            }

            p := guardFixture(t, dir)
            err := p.Restore(pm.NewDrive())

            if variant == "partial" {
                requireStep(t, err)
                checkHostDocument(t, a, "edited")
                checkHostDocument(t, b, "edited")

                if p.state.Native.Pending != nil {
                    t.Fatal("completed recovery is still pending")
                }

                return
            }

            if err == nil {
                t.Fatal("unexpected recovery into changed workspace")
            }

            checkHostDocument(t, b, "original")
            checkHostDocument(t, filepath.Join(journal, "desired", "B"), "edited")

            if variant == "concurrent" {
                checkHostDocument(t, a, "external")
            }
        })
    }
}

// TestRememberedMountIdentity verifies permissions across a process restart.
// A replacement with identical bytes still requires a new user selection.
func TestRememberedMountIdentity(t *testing.T) {
    for _, variant := range []string{"replacement", "symlink", "legacy"} {
        t.Run(variant, func(t *testing.T) {
            dir, parent := t.TempDir(), t.TempDir()
            folder := filepath.Join(parent, "selected")
            host := filepath.Join(folder, "KEEP.TXT")

            requireStep(t, os.Mkdir(folder, fixtureFolderMode))
            requireStep(t, os.WriteFile(host, []byte("original"), fixtureFileMode))

            p := guardFixture(t, dir)

            requireStep(t, p.MountFolder(pm.NewDrive(), "D", folder, true))

            if variant == "legacy" {
                _, err := p.database.Exec("DROP TABLE volume_guard")

                requireStep(t, err)
            } else {
                mount := p.state.Mounts["D"]
                mount.Pending = &Pending{
                    Guards:  mount.sources,
                    Base:    map[string][]byte{"KEEP.TXT": []byte("original")},
                    Desired: map[string][]byte{"KEEP.TXT": []byte("edited")},
                }
                p.state.Mounts["D"] = mount

                requireStep(t, p.save())
            }

            p.Close()

            if variant != "legacy" {
                moved := filepath.Join(parent, "moved")

                requireStep(t, os.Rename(folder, moved))

                if variant == "symlink" {
                    if err := os.Symlink(moved, folder); err != nil {
                        t.Skipf("directory symlinks unavailable: %v", err)
                    }
                } else {
                    requireStep(t, os.Mkdir(folder, fixtureFolderMode))
                    requireStep(t, os.WriteFile(host, []byte("original"), fixtureFileMode))
                }
            }

            p = guardFixture(t, dir)
            d := pm.NewDrive()

            requireStep(t, p.Restore(d))

            if warnings := p.RestoreMounts(d); len(warnings) == 0 || d.Letters() != "C" || d.Writable("D") {
                t.Fatalf("unverified mount accepted: %q %v", d.Letters(), warnings)
            }

            requireStep(t, p.Checkpoint(d, true))
            checkHostDocument(t, host, "original")

            if variant == "legacy" {
                requireStep(t, p.MountFolder(d, "D", folder, false))

                if d.Writable("D") {
                    t.Fatal("read-only relink retained write access")
                }
            } else if p.state.Mounts["D"].Pending == nil {
                t.Fatal("unresolved drive lost pending files")
            }
        })
    }
}

// TestManagerPreview keeps an interrupted native save out of the host
// directory while allowing the pending guest bytes to be exported.
func TestManagerPreview(t *testing.T) {
    dir, drive, journal := pendingFixture(t)
    external := filepath.Join(drive, "A")

    requireStep(t, os.WriteFile(external, []byte("external"), fixtureFileMode))

    p := guardFixture(t, dir)
    view, notices, err := p.Preview()

    requireStep(t, err)

    data, err := view.CopyVolumeFile("C:\\A")

    if err != nil || len(notices) == 0 || string(data) != "edited" {
        t.Fatalf("guest preview %q, notices %v, error %v", data, notices, err)
    }

    if p.ImportFile("C:\\NEW", data) == nil {
        t.Fatal("manager import accepted a conflicted workspace")
    }

    checkHostDocument(t, external, "external")
    checkHostDocument(t, filepath.Join(drive, "B"), "original")
    checkHostDocument(t, filepath.Join(journal, "desired", "A"), "edited")
}

// TestManagerRelink verifies a pending write is exportable while the folder
// is missing and may follow only the user's original selection after a move.
func TestManagerRelink(t *testing.T) {
    dir, parent := t.TempDir(), t.TempDir()
    selected := filepath.Join(parent, "selected")
    moved := filepath.Join(parent, "moved")
    p := guardFixture(t, dir)

    requireStep(t, os.Mkdir(selected, fixtureFolderMode))
    requireStep(t, os.WriteFile(filepath.Join(selected, "A"), []byte("first"), fixtureFileMode))
    requireStep(t, p.MountFolder(pm.NewDrive(), "E", selected, true))

    saved := p.state.Mounts["E"]
    saved.Pending = &Pending{
        Guards:  saved.sources,
        Base:    map[string][]byte{"A": []byte("first")},
        Desired: map[string][]byte{"A": []byte("second")},
    }
    p.state.Mounts["E"] = saved

    requireStep(t, p.save())
    p.Close()
    requireStep(t, os.Rename(selected, moved))

    p = guardFixture(t, dir)
    preview, notices, err := p.Preview()

    requireStep(t, err)

    data, err := preview.CopyVolumeFile("E:\\A")

    if err != nil || len(notices) == 0 || string(data) != "second" || preview.Writable("E") {
        t.Fatalf("unavailable mount preview %q, notices %v, error %v", data, notices, err)
    }

    if _, err = p.MountDirectory("E"); err == nil {
        t.Fatal("would reveal a missing directory")
    }

    if p.RememberMount("E", t.TempDir(), true) == nil || p.RememberMount("E", moved, false) == nil {
        t.Fatal("pending data redirected or silently downgraded")
    }

    requireStep(t, p.RememberMount("E", moved, true))
    checkHostDocument(t, filepath.Join(moved, "A"), "first")
    p.Close()

    p = guardFixture(t, dir)
    d := pm.NewDrive()

    requireStep(t, p.Restore(d))

    if failures := p.RestoreMounts(d); len(failures) != 0 {
        t.Fatal(failures)
    }

    requireStep(t, p.Checkpoint(d, true))
    checkHostDocument(t, filepath.Join(moved, "A"), "second")
}

// TestWorkspaceImportNames verifies rejected host names leave a usable C
// and cannot persist a mount that will fail on its first guest launch.
func TestWorkspaceImportNames(t *testing.T) {
    dir, folder := t.TempDir(), t.TempDir()

    requireStep(t, os.WriteFile(filepath.Join(folder, "file\u202etxt.bin"), []byte("test"), fixtureFileMode))

    prepared, err := OpenPrepared(dir)

    requireStep(t, err)

    defer prepared.Close()

    for _, invalid := range []string{folder, dir, filepath.Dir(dir)} {
        if err := prepared.RememberMount("D", invalid, false); err == nil {
            t.Fatalf("unusable mapping saved: %s", invalid)
        }
    }

    prepared.Close()

    p := guardFixture(t, dir)
    d := pm.NewDrive()
    _, err = d.Put("C:\\KEEP", []byte("original"))

    requireStep(t, err)
    requireStep(t, p.Checkpoint(d, true))

    if err = p.ImportFile("C:\\IMPORT\\file\u202etxt.bin", []byte("unsupported")); err == nil {
        t.Fatal("accepted a name that disguises its extension")
    }

    p.Close()

    reopened := guardFixture(t, dir)

    requireStep(t, reopened.Restore(pm.NewDrive()))
    checkHostDocument(t, filepath.Join(dir, nativeDriveDirectory, "KEEP"), "original")
}
