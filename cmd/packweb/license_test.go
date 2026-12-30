package main

import (
    "os"
    "path/filepath"
    "testing"
)

// TestGoLicense keeps the selected SDK version when a package manager
// separates documentation from its libraries. A bundled license wins.
func TestGoLicense(t *testing.T) {
    prefix := t.TempDir()
    sdk := filepath.Join(prefix, "lib", "go-test")
    bundled := filepath.Join(sdk, "LICENSE")
    packaged := filepath.Join(prefix, "share", "doc", "go-test", "LICENSE")

    if got := goLicense(sdk); got != packaged {
        t.Fatalf("packaged license = %q, want %q", got, packaged)
    }

    const (
        privateDirectory = 0700 // Only the test user may traverse this SDK.
        privateFile      = 0600 // Only the test user may read or write this file.
    )

    if err := os.MkdirAll(sdk, privateDirectory); err != nil {
        t.Fatal(err)
    }

    if err := os.WriteFile(bundled, []byte("SDK"), privateFile); err != nil {
        t.Fatal(err)
    }

    if got := goLicense(sdk); got != bundled {
        t.Fatalf("bundled license = %q, want %q", got, bundled)
    }
}
