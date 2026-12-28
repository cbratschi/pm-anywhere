package hostlib

import (
    "os"
    "path/filepath"
    "testing"
)

// TestDirectory distinguishes an unpacked release from a developer build
// and resolves a launcher symlink without consulting the working directory.
func TestDirectory(t *testing.T) {
    root := t.TempDir()
    exe := filepath.Join(root, "pm")

    if err := os.WriteFile(exe, nil, 0o700); err != nil {
        t.Fatal(err)
    }

    if dir, err := Directory(exe); err != nil || dir != "" {
        t.Fatalf("unbundled lookup returned %q, %v", dir, err)
    }

    lib := filepath.Join(root, "lib", "pm-anywhere")

    if err := os.MkdirAll(lib, 0o755); err != nil {
        t.Fatal(err)
    }

    want, err := filepath.EvalSymlinks(lib)

    if err != nil {
        t.Fatal(err)
    }

    if dir, err := Directory(exe); err != nil || dir != want {
        t.Fatalf("package lookup returned %q, %v", dir, err)
    }

    link := filepath.Join(t.TempDir(), "linked pm")

    if err := os.Symlink(exe, link); err != nil {
        t.Skipf("symlink creation unavailable: %v", err)
    }

    if dir, err := Directory(link); err != nil || dir != want {
        t.Fatalf("symlink lookup returned %q, %v", dir, err)
    }
}
