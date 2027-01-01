package hostlib

import (
    "os"
    "path/filepath"
    "testing"
)

// TestBundleDirectory checks that a signed app cannot fall back to installed
// libraries and that its script data stays outside the signed code directory.
func TestBundleDirectory(t *testing.T) {
    const (
        privateFolder = 0o700
        privateFile   = 0o600
    )

    contents := filepath.Join(t.TempDir(), "PM Anywhere.app", "Contents")
    exe := filepath.Join(contents, "MacOS", "pm")
    lib := filepath.Join(contents, "Frameworks")

    if err := os.MkdirAll(filepath.Dir(exe), privateFolder); err != nil {
        t.Fatal(err)
    }

    if err := os.WriteFile(exe, nil, privateFile); err != nil {
        t.Fatal(err)
    }

    if _, err := Directory(exe); !os.IsNotExist(err) {
        t.Fatalf("missing Frameworks should prevent a system fallback: %v", err)
    }

    if err := os.Mkdir(lib, privateFolder); err != nil {
        t.Fatal(err)
    }

    want, err := filepath.EvalSymlinks(lib)

    if err != nil {
        t.Fatal(err)
    }

    if dir, err := Directory(exe); err != nil || dir != want {
        t.Fatalf("app library lookup returned %q, %v", dir, err)
    }

    flat := filepath.Join(contents, "Resources", "lib", "pm-anywhere")

    if ScriptDirectory(lib) != flat || ScriptDirectory(flat) != flat || ScriptDirectory("") != "" {
        t.Fatal("unexpected script search path")
    }
}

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
