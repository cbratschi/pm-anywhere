package program

import (
    "os"
    "path/filepath"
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
