package workspace

import (
    "bytes"
    "os"
    "path/filepath"
    "testing"

    "pmanywhere/program"
)

// fixtureGuards snapshots a disposable file tree before the simulated edit.
func fixtureGuards(t *testing.T, root *os.Root) fileGuards {
    t.Helper()

    guards := make(fileGuards)
    _, err := program.SnapshotRootChecked(root, nil, guards.record)

    requireStep(t, err)

    return guards
}

// replacementFixture creates a synthetic host file in a disposable mount.
func replacementFixture(t *testing.T) (*os.Root, string) {
    t.Helper()

    const ownerOnly = 0600 // A fresh file is private before staging.

    dir := t.TempDir()
    name := filepath.Join(dir, "DOC")

    if err := os.WriteFile(name, []byte("original"), ownerOnly); err != nil {
        t.Fatal(err)
    }

    root, err := os.OpenRoot(dir)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(func() {
        root.Close()
    })

    return root, name
}

// TestReplacementHardLink verifies that atomic updates never split aliases.
func TestReplacementHardLink(t *testing.T) {
    root, name := replacementFixture(t)

    if err := root.Link("DOC", "ALIAS"); err != nil {
        t.Fatal(err)
    }

    if err := fixtureGuards(t, root).replaceFile(root, "DOC", []byte("guest"), []byte("original"), true); err == nil {
        t.Fatal("replacement of a linked host file succeeded")
    }

    info, err := os.Stat(name)

    if err != nil {
        t.Fatal(err)
    }

    alias, err := root.Stat("ALIAS")

    if err != nil || !os.SameFile(info, alias) {
        t.Fatalf("alias lost: %v", err)
    }

    data, err := os.ReadFile(name)

    if err != nil || !bytes.Equal(data, []byte("original")) {
        t.Fatalf("original changed: %v", err)
    }
}

// TestReplacementAccessMismatch ensures no guest bytes are written to a
// staging file whose inherited access policy differs from the original.
func TestReplacementAccessMismatch(t *testing.T) {
    root, _ := replacementFixture(t)
    file, err := root.OpenFile("DOC", os.O_RDWR, 0)

    if err != nil {
        t.Fatal(err)
    }

    defer file.Close()

    original := &checkedFile{metadata: replacementMetadata{access: "different owner"}}

    if err := stageReplacement(file, []byte("guest"), original); err == nil {
        t.Fatal("accepted mismatching ownership")
    }

    data, err := root.ReadFile("DOC")

    if err != nil || !bytes.Equal(data, []byte("original")) {
        t.Fatalf("wrote staging bytes before checking access: %v", err)
    }
}
