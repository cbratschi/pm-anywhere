//go:build linux || (darwin && cgo)

package workspace

import (
    "bytes"
    "os"
    "path/filepath"
    "syscall"
    "testing"

    "golang.org/x/sys/unix"
)

// TestReplacementAttributes checks binary and empty host attributes, exact
// mode and ownership through the real writeback path.
func TestReplacementAttributes(t *testing.T) {
    const (
        sharedMode      = 0664 // Includes group write, normally masked by umask.
        createOrReplace = 0    // Use the normal host attribute update mode.
        expectedFiles   = 1    // The final file only, without staging leftovers.
    )

    root, name := replacementFixture(t)
    folder := filepath.Dir(name)
    attributes := map[string][]byte{
        "user.fixture.binary": []byte("\x00host\xff"),
        "user.fixture.empty":  {},
    }

    for key, data := range attributes {
        if err := unix.Setxattr(name, key, data, createOrReplace); err != nil {
            t.Fatal(err)
        }
    }

    if err := os.Chmod(name, sharedMode); err != nil {
        t.Fatal(err)
    }

    before, err := os.Stat(name)

    if err != nil {
        t.Fatal(err)
    }

    pending := &Pending{
        Guards:  fixtureGuards(t, root),
        Base:    map[string][]byte{"DOC": []byte("original")},
        Desired: map[string][]byte{"DOC": []byte("guest")},
    }

    if err := syncTree(folder, pending); err != nil {
        t.Fatal(err)
    }

    after, err := os.Stat(name)

    if err != nil {
        t.Fatal(err)
    }

    oldStat := before.Sys().(*syscall.Stat_t)
    newStat := after.Sys().(*syscall.Stat_t)

    if os.SameFile(before, after) || after.Mode().Perm() != sharedMode ||
        oldStat.Uid != newStat.Uid || oldStat.Gid != newStat.Gid {
        t.Fatalf("incorrect replacement metadata: %v", after)
    }

    data, err := os.ReadFile(name)

    if err != nil || !bytes.Equal(data, pending.Desired["DOC"]) {
        t.Fatalf("incorrect saved content: %v", err)
    }

    for key, want := range attributes {
        got := make([]byte, len(want))
        count, err := unix.Getxattr(name, key, got)

        if err != nil || count != len(want) || !bytes.Equal(got, want) {
            t.Fatalf("attribute %s differs: %v", key, err)
        }
    }

    entries, err := os.ReadDir(folder)

    if err != nil || len(entries) != expectedFiles {
        t.Fatalf("temporary entries remain: %v, %v", entries, err)
    }
}
