package workspace

import (
    "os"
    "path/filepath"
    "testing"

    pm "pmanywhere/runtime"
)

// savedSources reads the selected disposable folder as a writable guest volume.
func savedSources(t *testing.T, folder string) fileGuards {
    t.Helper()

    root, err := os.OpenRoot(folder)

    requireStep(t, err)

    defer root.Close()

    return fixtureGuards(t, root)
}

// TestWorkspaceTypeChange turns a file into a nonempty folder and back
// on a writable mount. The existing host component retains its spelling.
func TestWorkspaceTypeChange(t *testing.T) {
    folder := t.TempDir()
    name := filepath.Join(folder, "Node")
    child := filepath.Join(name, "INNER", "DOC")
    file := map[string][]byte{"NODE": []byte("original")}
    tree := map[string][]byte{
        "NODE/":          nil,
        "NODE/INNER/":    nil,
        "NODE/INNER/DOC": []byte("nested"),
    }

    requireStep(t, os.WriteFile(name, file["NODE"], fixtureFileMode))
    requireStep(t, syncTree(folder, &Pending{Base: file, Desired: tree, Guards: savedSources(t, folder)}))
    checkHostDocument(t, child, "nested")
    requireStep(t, syncTree(folder, &Pending{Base: tree, Desired: file, Guards: savedSources(t, folder)}))
    checkHostDocument(t, name, "original")
}

// TestWorkspaceTypeChangeRecovery validates a pending native C change
// before the first write and after publishing just its new directory.
func TestWorkspaceTypeChangeRecovery(t *testing.T) {
    for _, stage := range []string{"staged", "directory"} {
        t.Run(stage, func(t *testing.T) {
            dir := t.TempDir()
            p := guardFixture(t, dir)
            before, after := pm.NewDrive(), pm.NewDrive()
            _, err := before.Put("C:\\NODE", []byte("old"))

            requireStep(t, err)
            requireStep(t, p.Checkpoint(before, true))

            _, err = after.Put("C:\\NODE\\DOC", []byte("nested"))

            requireStep(t, err)

            image, err := after.SnapshotVolume("C")

            requireStep(t, err)
            requireStep(t, p.prepareNative(image))
            requireStep(t, p.save())
            p.Close()

            node := filepath.Join(dir, nativeDriveDirectory, "NODE")

            if stage == "directory" {
                requireStep(t, os.Rename(node, filepath.Join(dir, "prior")))
                requireStep(t, os.Mkdir(node, fixtureFolderMode))
            }

            reopened := guardFixture(t, dir)
            preview, warnings, err := reopened.Preview()

            requireStep(t, err)

            data, err := preview.CopyFile("C:\\NODE\\DOC")

            if err != nil || string(data) != "nested" || len(warnings) == 0 {
                t.Fatalf("unexpected pending preview %q, %v, %v", data, warnings, err)
            }

            if stage == "staged" {
                checkHostDocument(t, node, "old")
            } else if _, err = os.Lstat(filepath.Join(node, "DOC")); !os.IsNotExist(err) {
                t.Fatal("preview published a pending child")
            }

            requireStep(t, reopened.Restore(pm.NewDrive()))
            checkHostDocument(t, filepath.Join(node, "DOC"), "nested")
        })
    }
}

// TestWorkspaceTypeChangeHiddenChild protects unrepresented host entries.
// Refuse the entire removal before touching even the visible siblings.
func TestWorkspaceTypeChangeHiddenChild(t *testing.T) {
    for _, kind := range []string{"symlink", "finder"} {
        t.Run(kind, func(t *testing.T) {
            folder := t.TempDir()
            node := filepath.Join(folder, "Node")
            document := filepath.Join(node, "DOC")
            marker := filepath.Join(node, ".DS_Store")
            profile := &Profile{}
            snapshot := profile.snapshotNativeFiles

            defer profile.Close()

            requireStep(t, os.Mkdir(node, fixtureFolderMode))
            requireStep(t, os.WriteFile(document, []byte("original"), fixtureFileMode))

            if kind == "symlink" {
                marker = filepath.Join(t.TempDir(), "outside")
                snapshot = snapshotFiles

                if err := os.Symlink(marker, filepath.Join(node, "LINK")); err != nil {
                    t.Skipf("file symlinks unavailable: %v", err)
                }
            }

            requireStep(t, os.WriteFile(marker, []byte("host"), fixtureFileMode))

            pending := &Pending{
                Guards:  savedSources(t, folder),
                Base:    map[string][]byte{"NODE/": nil, "NODE/DOC": []byte("original")},
                Desired: map[string][]byte{"NODE": []byte("replacement")},
            }

            if err := syncTreeUsing(folder, pending, snapshot); err == nil {
                t.Fatal("accepted a folder containing a hidden host entry")
            }

            checkHostDocument(t, document, "original")
            checkHostDocument(t, marker, "host")
        })
    }
}

// TestWorkspaceTypeChangeLateEdit simulates a host mutation between
// snapshotting and preflight. A planned directory cannot waive the check
// of the file it would replace.
func TestWorkspaceTypeChangeLateEdit(t *testing.T) {
    folder := t.TempDir()
    name := filepath.Join(folder, "Node")
    pending := &Pending{
        Base:    map[string][]byte{"NODE": []byte("original")},
        Desired: map[string][]byte{"NODE/": nil, "NODE/DOC": []byte("new")},
    }

    requireStep(t, os.WriteFile(name, []byte("original"), fixtureFileMode))

    pending.Guards = savedSources(t, folder)
    snapshot := func(root *os.Root, files fileGuards) (map[string][]byte, error) {
        current, err := snapshotFiles(root, files)

        if err != nil {
            return nil, err
        }

        return current, os.WriteFile(name, []byte("new host data"), fixtureFileMode)
    }

    if err := syncTreeUsing(folder, pending, snapshot); err == nil {
        t.Fatal("late host edit overwritten")
    }

    checkHostDocument(t, name, "new host data")
}

// TestWorkspaceTypeChangeLateDirectory swaps the retiring directory after
// preflight. Both a replacement file and another folder's child must survive.
func TestWorkspaceTypeChangeLateDirectory(t *testing.T) {
    const component = "Node"

    for _, kind := range []string{"file", "directory"} {
        t.Run(kind, func(t *testing.T) {
            folder := t.TempDir()
            node := filepath.Join(folder, component)

            requireStep(t, os.Mkdir(node, fixtureFolderMode))

            root, err := os.OpenRoot(folder)

            requireStep(t, err)

            defer root.Close()

            proofs := savedSources(t, folder)
            original, err := safeEntry(root, component)

            requireStep(t, err)
            requireStep(t, os.Rename(node, filepath.Join(folder, "prior")))

            retiring := map[string]os.FileInfo{component: original}
            target := component

            if kind == "directory" {
                requireStep(t, os.Mkdir(node, fixtureFolderMode))

                target += "/DOC"
            }

            document := filepath.Join(folder, target)

            requireStep(t, os.WriteFile(document, []byte("host"), fixtureFileMode))

            if err := proofs.removeTreeEntry(root, target, retiring); err == nil {
                t.Fatal("accepted a changed directory after preflight")
            }

            checkHostDocument(t, document, "host")
        })
    }
}
