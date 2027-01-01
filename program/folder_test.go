package program

import (
    "errors"
    "os"
    "path/filepath"
    "runtime"
    "testing"
)

// TestSnapshot checks relative paths, owned bytes and link isolation.
func TestSnapshot(t *testing.T) {
    root := t.TempDir()
    child := filepath.Join(root, "docs")

    if err := os.Mkdir(child, 0700); err != nil {
        t.Fatal(err)
    }

    file := filepath.Join(child, "test.txt")

    if err := os.WriteFile(file, []byte("local"), 0600); err != nil {
        t.Fatal(err)
    }

    outside := t.TempDir()

    if err := os.WriteFile(filepath.Join(outside, "private"), []byte("no"), 0600); err != nil {
        t.Fatal(err)
    }

    // Windows can restrict symlink creation to developer mode.
    if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
        t.Log(err)
    }

    data, err := Snapshot(root)

    if runtime.GOOS == "js" || runtime.GOOS == "plan9" {
        if !errors.Is(err, errors.ErrUnsupported) || data != nil {
            t.Fatal("host folder snapshot available without stable directory handles", err)
        }

        return
    }

    if err != nil {
        t.Fatal(err)
    }

    if len(data) != 2 || string(data["docs/test.txt"]) != "local" {
        t.Fatal(data)
    }

    data["docs/test.txt"][0] = 'X'

    if b, err := os.ReadFile(file); err != nil || string(b) != "local" {
        t.Fatal("host file changed")
    }
}

// TestSnapshotOpenRoot checks that probing file identity and reading data
// both use the caller's open directory after its original name is reused.
// A host that tracks only the name must refuse the snapshot entirely.
func TestSnapshotOpenRoot(t *testing.T) {
    const (
        privateTree = 0700 // Disposable owner-only fixture directory.
        privateFile = 0600 // Owner-only text files.
        document    = "Notes.txt"
    )

    folder := t.TempDir()
    selected := filepath.Join(folder, "selected")
    moved := filepath.Join(folder, "moved")

    if err := os.Mkdir(selected, privateTree); err != nil {
        t.Fatal(err)
    }

    if err := os.WriteFile(filepath.Join(selected, document), []byte("selected"), privateFile); err != nil {
        t.Fatal(err)
    }

    root, err := os.OpenRoot(selected)

    if err != nil {
        t.Fatal(err)
    }

    defer root.Close()

    if err := os.Rename(selected, moved); err != nil {
        t.Skipf("the file system cannot rename an open directory: %v", err)
    }

    if err := os.Mkdir(selected, privateTree); err != nil {
        t.Fatal(err)
    }

    if err := os.WriteFile(filepath.Join(selected, document), []byte("unrelated"), privateFile); err != nil {
        t.Fatal(err)
    }

    files, err := SnapshotRoot(root)

    if runtime.GOOS == "js" || runtime.GOOS == "plan9" {
        if !errors.Is(err, errors.ErrUnsupported) || files != nil {
            t.Fatal("unrelated replacement directory accepted", err)
        }

        return
    }

    if err != nil || string(files[document]) != "selected" {
        t.Fatal("snapshot did not follow the open directory", err)
    }
}
