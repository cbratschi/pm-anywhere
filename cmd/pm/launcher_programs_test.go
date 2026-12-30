package main

import (
    "crypto/sha256"
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    "slices"
    "testing"

    "pmanywhere/internal/desktop"
)

// TestLauncherMemberPaths starts with a legacy paths-only list. Keep the
// original workspace key and distinguish all new program and folder choices.
func TestLauncherMemberPaths(t *testing.T) {
    const private = 0600 // User-owned path list.

    dir := t.TempDir()
    path := filepath.Join(dir, "test files.zip")
    original := programLocation{Path: path}
    legacy, err := json.Marshal([]string{path})

    if err != nil {
        t.Fatal(err)
    }

    if err := os.WriteFile(filepath.Join(dir, launcherProgramsFile), legacy, private); err != nil {
        t.Fatal(err)
    }

    expected := []programLocation{
        original,
        {Path: path, Member: "one/App.exe"},
        {Path: path, Member: "two/App.exe"},
        {Path: path, Member: "two/App.exe", ZIPFolder: true},
    }

    for _, entry := range expected {
        if err := rememberProgram(dir, entry); err != nil {
            t.Fatal(err)
        }
    }

    locations, err := loadRegisteredPrograms(dir)

    if err != nil || !slices.Equal(locations, expected) {
        t.Fatalf("restored %v, %v", locations, err)
    }

    if locations[0].application().key != fmt.Sprintf("program-%x", sha256.Sum256([]byte(path))) {
        t.Fatal("legacy key changed")
    }

    keys := make(map[string]bool)
    opts := desktop.Options{Theme: "warp4", Language: "en"}

    for _, entry := range locations {
        app := entry.application()

        if keys[app.key] {
            t.Fatal("two archive layouts reused the same workspace")
        }

        keys[app.key] = true
        want := []string{"-lang", "en", "-theme", "warp4"}

        if entry.Member != "" {
            want = append(want, "-member", entry.Member)
        }

        if entry.ZIPFolder {
            want = append(want, "-zip-folder")
        }

        want = append(want, "-workspace", filepath.Join(dir, app.key), path)

        if got := app.arguments(dir, opts); !slices.Equal(got, want) {
            t.Fatalf("got %q, want %q", got, want)
        }
    }

    for _, invalid := range []programLocation{
        {Path: path, ZIPFolder: true},
        {Path: path, Member: "../outside.exe"},
        {Path: path, Member: "data.bin"},
        {Path: filepath.Join(dir, "file.exe"), Member: "extra.exe"},
    } {
        if err := rememberProgram(dir, invalid); err == nil {
            t.Errorf("saved invalid registration %+v", invalid)
        }
    }
}
