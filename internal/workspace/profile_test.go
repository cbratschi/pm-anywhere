package workspace

import (
    "bytes"
    "os"
    "path/filepath"
    "testing"

    "pmanywhere/program"

    pm "pmanywhere/runtime"
)

// TestWorkspaceRestart proves both saved guest bytes and a remembered
// read-only mapping across closing/reopening the profile.
func TestWorkspaceRestart(t *testing.T) {
    folder := t.TempDir()
    dir := t.TempDir()
    host := filepath.Join(folder, "ReadMe.txt")

    if err := os.WriteFile(host, []byte("first"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    p, err := Open(dir, "test-app")

    if err != nil {
        t.Fatal(err)
    }

    d := pm.NewDrive()

    if _, err = d.Put("C:\\DOC.TXT", []byte("saved bytes")); err != nil {
        t.Fatal(err)
    }

    if err = p.MountFolder(d, "D", folder, false); err != nil {
        t.Fatal(err)
    }

    if _, err = Open(dir, "test-app"); err == nil {
        t.Fatal("concurrent profile admitted")
    }

    if err = p.Checkpoint(d, true); err != nil {
        t.Fatal(err)
    }

    p.Close()

    if err = os.WriteFile(host, []byte("second"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    p, err = Open(dir, "test-app")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    d = pm.NewDrive()

    if err = p.Restore(d); err != nil {
        t.Fatal(err)
    }

    if errs := p.RestoreMounts(d); len(errs) > 0 {
        t.Fatal(errs)
    }

    data, err := d.CopyFile("C:\\DOC.TXT")

    if err != nil || !bytes.Equal(data, []byte("saved bytes")) {
        t.Fatal("guest document did not survive", err)
    }

    image, err := d.SnapshotVolume("D")

    if err != nil || !bytes.Equal(image.Entries["README.TXT"], []byte("second")) || d.Writable("D") {
        t.Fatal("mount restart mismatch", err)
    }
}

// syncTree exercises writeback on a temporary folder selected for this test.
func syncTree(folder string, pending *Pending) error {
    return syncTreeUsing(folder, pending, snapshotFiles)
}

// syncTreeUsing binds a disposable test root before invoking a snapshot
// callback that can deliberately change the host between checks.
func syncTreeUsing(
    folder string,
    pending *Pending,
    snapshot func(*os.Root, fileGuards) (map[string][]byte, error),
) error {
    root, _, err := openMount(&Mount{Folder: folder, ReadWrite: true}, true)

    if err != nil {
        return err
    }

    defer root.Close()

    return syncRoot(root, pending, snapshot)
}

// TestWorkspaceWriteback uses only disposable data and independently checks
// file creation, replacement, deletion, nested directories and conflicts.
func TestWorkspaceWriteback(t *testing.T) {
    folder := t.TempDir()

    for name, data := range map[string]string{"Mixed.txt": "one", "Remove.txt": "obsolete"} {
        if err := os.WriteFile(filepath.Join(folder, name), []byte(data), fixtureFileMode); err != nil {
            t.Fatal(err)
        }
    }

    root, err := os.OpenRoot(folder)

    requireStep(t, err)

    defer root.Close()

    delta := &Pending{
        Guards:  fixtureGuards(t, root),
        Base:    map[string][]byte{"Mixed.txt": []byte("one"), "Remove.txt": []byte("obsolete")},
        Desired: map[string][]byte{"MIXED.TXT": []byte("two"), "FOLDER/": nil, "FOLDER/NEW.TXT": []byte("new")},
    }

    if err := syncTree(folder, delta); err != nil {
        t.Fatal(err)
    }

    for name, expected := range map[string]string{"Mixed.txt": "two", "FOLDER/NEW.TXT": "new"} {
        data, err := os.ReadFile(filepath.Join(folder, name))

        if err != nil || string(data) != expected {
            t.Fatalf("file %s: %q %v", name, data, err)
        }
    }

    if _, err := os.Stat(filepath.Join(folder, "Remove.txt")); !os.IsNotExist(err) {
        t.Fatal("delete not committed")
    }

    if err := syncTree(folder, delta); err != nil {
        t.Fatal("repeat after completed writeback", err)
    }

    if err := os.WriteFile(filepath.Join(folder, "Mixed.txt"), []byte("host edit"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    if err := syncTree(folder, delta); err == nil {
        t.Fatal("conflict overwritten")
    }

    data, _ := os.ReadFile(filepath.Join(folder, "Mixed.txt"))

    if string(data) != "host edit" {
        t.Fatal("host bytes modified")
    }
}

// TestWorkspaceMountSymlink refuses a guest destination already occupied
// by a skipped symlink and never modifies its external target.
func TestWorkspaceMountSymlink(t *testing.T) {
    folder := t.TempDir()
    target := filepath.Join(t.TempDir(), "target")

    if err := os.WriteFile(target, []byte("original"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    if err := os.Symlink(target, filepath.Join(folder, "LINK.TXT")); err != nil {
        t.Skip(err)
    }

    delta := &Pending{Base: map[string][]byte{}, Desired: map[string][]byte{"LINK.TXT": []byte("guest")}}

    if err := syncTree(folder, delta); err == nil {
        t.Fatal("symlink collision accepted")
    }

    data, _ := os.ReadFile(target)

    if string(data) != "original" {
        t.Fatal("symlink target changed")
    }
}

// TestEditorWorkspace uses the original OS/2 Editor+ Save As command, closes
// its machine and workspace, and launches a new machine with the saved disk.
// Explicitly selected RW writes are checked against actual disposable host
// bytes, not just the virtual snapshot.
func TestEditorWorkspace(t *testing.T) {
    if os.Getenv("PMANYWHERE_UNICORN") == "" {
        t.Skip("native guest engine fixture not selected")
    }

    const (
        saveAs = 24334 // Original Editor+ File > Save As.
        file   = "C:\\PERSIST.TXT"
        mount  = "E:\\WRITTEN.TXT"
    )

    name, body, err := program.Read("../../apps/edp101b2.zip", "")

    if os.IsNotExist(err) {
        t.Skip("original Editor+ archive unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    dir, folder := t.TempDir(), t.TempDir()
    p, err := Open(dir, "editor-fixture")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    m, err := pm.New(name, body, "")

    if err != nil {
        t.Fatal(err)
    }

    if err = p.MountFolder(m.Drive, "E", folder, true); err != nil {
        m.Close()
        t.Fatal(err)
    }

    if err = m.Run(); err != nil {
        m.Close()
        t.Fatal(err)
    }

    m.ChooseSave = func() string { return file }

    for _, r := range "Saved by original Editor+" {
        if err = m.Key(r, 0, 0); err != nil {
            m.Close()
            t.Fatal(err)
        }
    }

    if err = m.Command(saveAs); err != nil {
        m.Close()
        t.Fatal(err)
    }

    data, err := m.Drive.CopyFile(file)

    if err != nil || !bytes.Contains(data, []byte("Saved by original Editor+")) {
        m.Close()
        t.Fatal("original save failed", err)
    }

    m.ChooseSave = func() string { return mount }

    if err = m.Command(saveAs); err != nil {
        m.Close()
        t.Fatal(err)
    }

    if err = p.Checkpoint(m.Drive, true); err != nil {
        m.Close()
        t.Fatal(err)
    }

    m.Close()
    p.Close()

    host, err := os.ReadFile(filepath.Join(folder, "WRITTEN.TXT"))

    if err != nil || !bytes.Equal(host, data) {
        t.Fatal("RW guest Save As did not synchronize", err, string(host))
    }

    p, err = Open(dir, "editor-fixture")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    reopened, err := pm.New(name, body, "")

    if err != nil {
        t.Fatal(err)
    }

    defer reopened.Close()

    if err = p.Restore(reopened.Drive); err != nil {
        t.Fatal(err)
    }

    if failures := p.RestoreMounts(reopened.Drive); len(failures) > 0 {
        t.Fatal(failures)
    }

    if got, err := reopened.Drive.CopyFile(file); err != nil || !bytes.Equal(got, data) {
        t.Fatal("guest bytes did not survive fresh machine", err)
    }

    if !reopened.Drive.Writable("E") {
        t.Fatal("mount access mode did not survive")
    }
}

// TestWorkspaceMountMetadata stores a binary packed OS/2 EA record in the
// profile, not the host filesystem, and restores it even after an external
// in-place edit at the same guest filename.
func TestWorkspaceMountMetadata(t *testing.T) {
    folder, dir := t.TempDir(), t.TempDir()
    host := filepath.Join(folder, "DOC.TXT")

    if err := os.WriteFile(host, []byte("old"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    p, err := Open(dir, "metadata-fixture")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    d := pm.NewDrive()

    if err = p.MountFolder(d, "E", folder, true); err != nil {
        t.Fatal(err)
    }

    image, err := d.SnapshotVolume("E")

    if err != nil {
        t.Fatal(err)
    }

    // FEA2LIST: 20-byte list, one four-character name ".TAG", two binary
    // value bytes; original guest encoding, with the critical EA flag.
    ea := []byte{20, 0, 0, 0, 0, 0, 0, 0, 0x80, 4, 2, 0, '.', 'T', 'A', 'G', 0, 0x12, 0xff, 0}
    // The final record contains no optional trailing alignment byte.
    ea = ea[:len(ea) - 1]
    ea[0] = byte(len(ea))
    image.Status["DOC.TXT"] = append(image.Status["DOC.TXT"], ea...)

    if err = d.RestoreVolumeStatus("E", image.Status, image.RootStatus); err != nil {
        t.Fatal(err)
    }

    if err = p.Checkpoint(d, true); err != nil {
        t.Fatal(err)
    }

    p.Close()

    if err = os.WriteFile(host, []byte("host edit"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    p, err = Open(dir, "metadata-fixture")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    d = pm.NewDrive()

    if err = p.Restore(d); err != nil {
        t.Fatal(err)
    }

    if errs := p.RestoreMounts(d); len(errs) != 0 {
        t.Fatal(errs)
    }

    image, err = d.SnapshotVolume("E")

    if err != nil || !bytes.HasSuffix(image.Status["DOC.TXT"], ea) || string(image.Entries["DOC.TXT"]) != "host edit" {
        t.Fatal("OS/2 EA or fresh host contents were lost", err)
    }
}

// TestWorkspaceMountIdentity refuses to synchronize into another directory
// that appeared at the selected host pathname during the guest session.
func TestWorkspaceMountIdentity(t *testing.T) {
    parent := t.TempDir()
    folder := filepath.Join(parent, "selected")

    if err := os.Mkdir(folder, fixtureFolderMode); err != nil {
        t.Fatal(err)
    }

    mount := Mount{Folder: folder, ReadWrite: true}
    root, info, err := openMount(&mount, true)

    requireStep(t, err)
    requireStep(t, root.Close())

    if err = os.Rename(folder, filepath.Join(parent, "original")); err != nil {
        t.Fatal(err)
    }

    if err = os.Mkdir(folder, fixtureFolderMode); err != nil {
        t.Fatal(err)
    }

    mount.Pending = &Pending{
        Base:    map[string][]byte{},
        Desired: map[string][]byte{"NEW.TXT": []byte("guest")},
    }

    if err = syncMount(mount, info); err == nil {
        t.Fatal("replaced host folder accepted")
    }

    if _, err = os.Stat(filepath.Join(folder, "NEW.TXT")); !os.IsNotExist(err) {
        t.Fatal("wrote into replacement folder")
    }
}

// TestWorkspaceManager exercises the launcher without a running guest and
// verifies that host folder changes are never applied by the manager.
func TestWorkspaceManager(t *testing.T) {
    dir, folder := t.TempDir(), t.TempDir()
    host := filepath.Join(folder, "host.txt")

    if err := os.WriteFile(host, []byte("host"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    p, err := Open(dir, "original")

    if err != nil {
        t.Fatal(err)
    }

    d := pm.NewDrive()

    if _, err = d.Put("C:\\ORIGINAL.TXT", []byte("original")); err != nil {
        t.Fatal(err)
    }

    if err = p.Checkpoint(d, false); err != nil {
        t.Fatal(err)
    }

    if _, err = OpenSaved(dir); err == nil {
        t.Fatal("manager admitted while guest was active")
    }

    p.Close()

    p, err = OpenSaved(dir)

    if err != nil {
        t.Fatal(err)
    }

    if err = p.ImportFile("C:\\IMPORT\\NEW.TXT", []byte("new")); err != nil {
        t.Fatal(err)
    }

    if err = p.ImportFile("C:\\ORIGINAL.TXT", []byte("replace")); err == nil {
        t.Fatal("existing guest file overwritten")
    }

    if err = p.RememberMount("E", folder, true); err != nil {
        t.Fatal(err)
    }

    mounts := p.MountDescriptions()

    if len(mounts) != 1 || mounts[0].Letter != "E" || !mounts[0].ReadWrite || mounts[0].Pending {
        t.Fatal(mounts)
    }

    p.Close()

    p, err = Open(dir, "original")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    d = pm.NewDrive()

    if err = p.Restore(d); err != nil {
        t.Fatal(err)
    }

    if errs := p.RestoreMounts(d); len(errs) != 0 || !d.Writable("E") {
        t.Fatal(errs)
    }

    for path, want := range map[string]string{"C:\\ORIGINAL.TXT": "original", "C:\\IMPORT\\NEW.TXT": "new"} {
        data, err := d.CopyFile(path)

        if err != nil || string(data) != want {
            t.Fatal(path, string(data), err)
        }
    }

    if err = p.ForgetMount("E"); err != nil {
        t.Fatal(err)
    }

    data, err := os.ReadFile(host)

    if err != nil || string(data) != "host" || len(p.MountDescriptions()) != 0 {
        t.Fatal("forget changed host files", err)
    }
}
