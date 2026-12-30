package workspace

import (
    "os"
    "path/filepath"
    "testing"

    pm "pmanywhere/runtime"
)

// TestUnicodeWorkspace opens a saved C: document and a remembered Unicode
// mount after a full profile restart. The guest keys are normalized, but
// host writeback must address the exact original directory entry.
func TestUnicodeWorkspace(t *testing.T) {
    const (
        source   = "Zu\u0308rich-東京.txt" // A decomposed accent as returned by some host file systems.
        key      = "ZÜRICH-東京.TXT"
        document = "C:\\文書\\Δοκιμή.txt"
        before   = "original"
        after    = "changed"
        saved    = "saved\x00bytes"
        letter   = "E"
    )

    dir, folder := t.TempDir(), t.TempDir()
    host := filepath.Join(folder, source)

    requireStep(t, os.WriteFile(host, []byte(before), fixtureFileMode))

    p := guardFixture(t, dir)
    d := pm.NewDrive()

    requireStep(t, p.MountFolder(d, letter, folder, true))
    requireStep(t, p.Checkpoint(d, true))
    requireStep(t, p.ImportFile(document, []byte(saved)))
    p.Close()

    p = guardFixture(t, dir)
    d = pm.NewDrive()

    requireStep(t, p.Restore(d))

    if failures := p.RestoreMounts(d); len(failures) != 0 {
        t.Fatal(failures)
    }

    data, err := d.CopyFile("C:\\文書\\ΔΟΚΙΜΉ.TXT")

    if err != nil || string(data) != saved {
        t.Fatal("saved Unicode path lost after restart", err)
    }

    mounted, err := d.SnapshotVolume(letter)

    if err != nil || string(mounted.Entries[key]) != before || len(mounted.Status[key]) == 0 {
        t.Fatal("mounted path differs from metadata key", err)
    }

    requireStep(t, p.Checkpoint(d, true))
    p.Close()

    root, err := os.OpenRoot(folder)

    requireStep(t, err)

    defer root.Close()

    delta := &Pending{
        Guards:  fixtureGuards(t, root),
        Base:    map[string][]byte{source: []byte(before)},
        Desired: map[string][]byte{key: []byte(after)},
    }

    requireStep(t, syncTree(folder, delta))
    checkHostDocument(t, host, after)

    files, err := os.ReadDir(folder)

    requireStep(t, err)

    const onlyOriginal = 1

    if len(files) != onlyOriginal || files[0].Name() != source {
        t.Fatal("writeback changed the host spelling or created a second file")
    }
}
