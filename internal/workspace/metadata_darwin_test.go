//go:build darwin && cgo

package workspace

import (
    "os"
    "syscall"
    "testing"

    "golang.org/x/sys/unix"
)

// TestReplacementBSDFlags refuses to discard Finder visibility flags on
// a regular host file. The temporary directory contains the entire fixture.
func TestReplacementBSDFlags(t *testing.T) {
    root, name := replacementFixture(t)

    if err := unix.Chflags(name, unix.UF_HIDDEN); err != nil {
        t.Fatal(err)
    }

    if err := fixtureGuards(t, root).replaceFile(root, "DOC", []byte("guest"), []byte("original"), true); err == nil {
        t.Fatal("accepted a host file with unsupported flags")
    }

    info, err := os.Stat(name)

    if err != nil || info.Sys().(*syscall.Stat_t).Flags & unix.UF_HIDDEN == 0 {
        t.Fatalf("lost the original flags: %v", err)
    }

    if data, err := os.ReadFile(name); err != nil || string(data) != "original" {
        t.Fatalf("changed the host file: %v", err)
    }
}
