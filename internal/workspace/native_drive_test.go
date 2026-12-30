package workspace

import (
    "bytes"
    "compress/gzip"
    "encoding/json"
    "io"
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "testing"

    pm "pmanywhere/runtime"
)

// legacyFixture creates a valid original JSON workspace containing a binary EA.
func legacyFixture(t *testing.T, dir string) ([]byte, []byte) {
    t.Helper()

    d := pm.NewDrive()

    if _, err := d.Put("C:\\DOC.TXT", []byte("original document")); err != nil {
        t.Fatal(err)
    }

    image, err := d.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    //one critical FEA2 with a four-character name and two binary value bytes
    ea := []byte{19, 0, 0, 0, 0, 0, 0, 0, 0x80, 4, 2, 0, '.', 'T', 'A', 'G', 0, 0x12, 0xff}
    image.Status["DOC.TXT"] = append(image.Status["DOC.TXT"], ea...)

    raw, err := json.Marshal(state{
        Version:     legacyProfileVersion,
        Application: "legacy-test",
        Drive:       &image,
        Mounts:      make(map[string]Mount),
    })

    if err != nil {
        t.Fatal(err)
    }

    if err = os.WriteFile(filepath.Join(dir, profileFile), raw, fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    return raw, ea
}

// TestNativeMigration verifies the original image is retained verbatim, C is
// a real host file tree, metadata is lossless and legacy data isn't silently
// converted merely by opening a profile.
func TestNativeMigration(t *testing.T) {
    dir := t.TempDir()
    legacy, ea := legacyFixture(t, dir)
    p, err := OpenSaved(dir)

    if err != nil {
        t.Fatal(err)
    }

    if _, err = p.NativeDirectory(); err == nil {
        t.Fatal("legacy profile silently converted")
    }

    if err = p.MigrateNative(); err != nil {
        t.Fatal(err)
    }

    folder, err := p.NativeDirectory()

    if err != nil {
        t.Fatal(err)
    }

    data, err := os.ReadFile(filepath.Join(folder, "DOC.TXT"))

    if err != nil || string(data) != "original document" {
        t.Fatal(string(data), err)
    }

    backup, err := os.Open(filepath.Join(dir, legacyBackupFile))

    if err != nil {
        t.Fatal(err)
    }

    reader, err := gzip.NewReader(backup)

    if err != nil {
        t.Fatal(err)
    }

    restored, err := io.ReadAll(reader)

    reader.Close()
    backup.Close()

    if err != nil || !bytes.Equal(restored, legacy) {
        t.Fatal("legacy backup changed", err)
    }

    if _, err = os.Lstat(filepath.Join(dir, profileFile)); !os.IsNotExist(err) {
        t.Fatal("the legacy JSON remains active")
    }

    var raw []byte
    var kind string

    row := p.database.QueryRow(
        "SELECT extended_attributes, typeof(extended_attributes) FROM os2_status WHERE volume='C' AND name='DOC.TXT'",
    )

    if err = row.Scan(&raw, &kind); err != nil || kind != "blob" || !bytes.Equal(raw, ea) {
        t.Fatal("SQLite binary EA lost", err, kind)
    }

    var count int

    if err = p.database.QueryRow("SELECT count(*) FROM recovery").Scan(&count); err != nil || count != 0 {
        t.Fatal("successful migration left active recovery", err, count)
    }

    p.Close()

    //host edits and native renames remain visible across independent opens
    host, renamed := filepath.Join(folder, "DOC.TXT"), filepath.Join(folder, "RENAMED.TXT")

    if err = os.WriteFile(host, []byte("Finder edit"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    if err = os.Rename(host, renamed); err != nil {
        t.Fatal(err)
    }

    if err = os.WriteFile(
        filepath.Join(folder, ".DS_Store"),
        []byte("Finder metadata"),
        fixtureFileMode,
    ); err != nil {
        t.Fatal(err)
    }

    p, err = Open(dir, "legacy-test")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    d := pm.NewDrive()

    if err = p.Restore(d); err != nil {
        t.Fatal(err)
    }

    image, err := d.SnapshotVolume("C")

    if err != nil || string(image.Entries["RENAMED.TXT"]) != "Finder edit" {
        t.Fatal("host edit/rename not imported", err)
    }

    if (runtime.GOOS == "darwin" || runtime.GOOS == "linux") && !bytes.HasSuffix(image.Status["RENAMED.TXT"], ea) {
        t.Fatal("SQLite EA identity did not follow the Finder rename")
    }

    if _, exists := image.Entries[".DS_STORE"]; exists {
        t.Fatal("Finder metadata imported into guest")
    }

    if err = p.Checkpoint(d, true); err != nil {
        t.Fatal(err)
    }
}

// TestCompetingWorkspaceFormats checks that a save from an older launcher
// cannot disappear behind SQLite. Both copies must reopen after separation.
func TestCompetingWorkspaceFormats(t *testing.T) {
    dir := t.TempDir()
    original, ea := legacyFixture(t, dir)
    profile, err := OpenSaved(dir)

    requireStep(t, err)
    requireStep(t, profile.MigrateNative())
    profile.Close()

    //older launchers see an empty profile after migration and write a new image
    var older state

    requireStep(t, json.Unmarshal(original, &older))

    older.Drive.Entries["DOC.TXT"] = []byte("old host document")
    second, err := json.Marshal(older)

    requireStep(t, err)

    active := filepath.Join(dir, profileFile)

    requireStep(t, os.WriteFile(active, second, fixtureFileMode))

    for _, open := range []func(string) (*Profile, error){OpenSaved, OpenPrepared} {
        competing, err := open(dir)

        if err == nil {
            competing.Close()
            t.Fatal("manager ignored the competing save")
        }

        if !strings.Contains(err.Error(), profileFile) || !strings.Contains(err.Error(), databaseFile) {
            t.Fatalf("missing conflict details: %v", err)
        }
    }

    if competing, err := Open(dir, older.Application); err == nil {
        competing.Close()
        t.Fatal("guest launch ignored the competing save")
    }

    separate := t.TempDir()

    requireStep(t, os.Rename(active, filepath.Join(separate, profileFile)))

    for folder, want := range map[string]string{dir: "original document", separate: "old host document"} {
        saved, err := OpenSaved(folder)

        requireStep(t, err)

        drive := pm.NewDrive()

        requireStep(t, saved.Restore(drive))
        saved.Close()

        image, err := drive.SnapshotVolume("C")

        requireStep(t, err)

        if string(image.Entries["DOC.TXT"]) != want || !bytes.HasSuffix(image.Status["DOC.TXT"], ea) {
            t.Fatalf("lost document or extended attribute in %s", folder)
        }
    }
}

// TestNativeWorkspaceConflict verifies a newly created native workspace and
// protects an external edit from saved guest writes, retaining the pending
// intended bytes for explicit recovery.
func TestNativeWorkspaceConflict(t *testing.T) {
    dir := t.TempDir()
    p, err := Open(dir, "native-test")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    d := pm.NewDrive()

    if _, err = d.Put("C:\\DOC.TXT", []byte("initial")); err != nil {
        t.Fatal(err)
    }

    if err = p.Checkpoint(d, true); err != nil {
        t.Fatal(err)
    }

    folder, err := p.NativeDirectory()

    if err != nil {
        t.Fatal(err)
    }

    host := filepath.Join(folder, "DOC.TXT")

    if err = os.WriteFile(host, []byte("host edit"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    if _, err = d.Put("C:\\DOC.TXT", []byte("guest edit")); err != nil {
        t.Fatal(err)
    }

    if err = p.Checkpoint(d, true); err == nil {
        t.Fatal("conflict not detected")
    }

    data, err := os.ReadFile(host)

    if err != nil || string(data) != "host edit" || p.state.Native.Pending == nil ||
        string(p.state.Native.Pending.Desired["DOC.TXT"]) != "guest edit" {
        t.Fatal("host or pending bytes lost", err)
    }

    var recovery string

    if err = p.database.QueryRow("SELECT directory FROM recovery WHERE volume='C'").Scan(&recovery); err != nil {
        t.Fatal(err)
    }

    intended, err := os.ReadFile(filepath.Join(dir, recovery, "desired", "DOC.TXT"))

    if err != nil || string(intended) != "guest edit" {
        t.Fatal("pending contents not in native filesystem", err)
    }
}

// TestPreparedMount saves a host folder from the launcher before first
// launch, binds the actual application only at startup, and creates C
// afterwards. The host folder was never modified during this preparation.
func TestPreparedMount(t *testing.T) {
    dir, folder := t.TempDir(), t.TempDir()
    host := filepath.Join(folder, "FILE.TXT")

    if err := os.WriteFile(host, []byte("host document"), fixtureFileMode); err != nil {
        t.Fatal(err)
    }

    p, err := OpenPrepared(dir)

    if err != nil {
        t.Fatal(err)
    }

    if err = p.RememberMount("D", folder, true); err != nil {
        t.Fatal(err)
    }

    if !p.Prepared() || !ProfileExists(dir) || ProfileInitialized(dir) {
        t.Fatal("configuration incorrectly created C")
    }

    p.Close()

    p, err = Open(dir, "first-guest")

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    if p.Existing() || p.Prepared() {
        t.Fatal("first original guest was not bound correctly")
    }

    d := pm.NewDrive()

    if errs := p.RestoreMounts(d); len(errs) != 0 || !d.Writable("D") {
        t.Fatal(errs)
    }

    data, err := d.CopyVolumeFile("D:\\FILE.TXT")

    if err != nil || string(data) != "host document" {
        t.Fatal("prepared folder contents unavailable", err)
    }

    if _, err = d.Put("C:\\STARTUP.TXT", []byte("original app startup")); err != nil {
        t.Fatal(err)
    }

    if err = p.Checkpoint(d, true); err != nil {
        t.Fatal(err)
    }

    if !ProfileInitialized(dir) {
        t.Fatal("real C missing after first guest")
    }

    got, err := os.ReadFile(host)

    if err != nil || string(got) != "host document" {
        t.Fatal("prepared host folder modified", err)
    }
}
