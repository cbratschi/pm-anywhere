package main

import (
    "archive/zip"
    "bytes"
    "os"
    "path/filepath"
    "strings"
    "testing"

    "pmanywhere/internal/desktop"
    "pmanywhere/program"
)

// TestWorkspaceArchiveSelection installs identical EXE bytes beside two
// different documents. Reopening the chosen folder must work, but a second
// folder with the same executable leaf cannot take over that workspace.
func TestWorkspaceArchiveSelection(t *testing.T) {
    const (
        archive     = "../../apps/edp101b2.zip" // The original Editor+ program.
        marker      = "MARKER.TXT"              // Identifies the installed document set.
        privateFile = 0600                      // Disposable test input inside the user's test directory.
    )

    useNativeTestEngine(t)

    name, editor, err := program.Read(archive, "")

    if os.IsNotExist(err) {
        t.Skip("optional Editor+ fixture is unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    var buffer bytes.Buffer

    bundle := zip.NewWriter(&buffer)

    for _, folder := range []string{"ONE", "TWO"} {
        for _, file := range []struct {
            path string
            data []byte
        }{{name, editor}, {marker, []byte(folder)}} {
            entry, err := bundle.Create(folder + "/" + file.path)

            if err != nil {
                t.Fatal(err)
            }

            if _, err := entry.Write(file.data); err != nil {
                t.Fatal(err)
            }
        }
    }

    if err := bundle.Close(); err != nil {
        t.Fatal(err)
    }

    selected := options{
        Options:      desktop.Options{Language: "en", Theme: "warp4"},
        headless:     true,
        workspaceDir: t.TempDir(),
        zipFolder:    true,
        path:         filepath.Join(t.TempDir(), "programs.zip"),
        member:       "ONE/" + name,
    }

    if err := os.WriteFile(selected.path, buffer.Bytes(), privateFile); err != nil {
        t.Fatal(err)
    }

    for _, phase := range []string{"initial install", "reopen"} {
        if _, err := start(selected); err != nil {
            t.Fatalf("%s: %v", phase, err)
        }
    }

    selected.member = "TWO/" + name

    if _, err := start(selected); err == nil || !strings.Contains(err.Error(), "another application") {
        t.Fatalf("other member did not produce an ownership error: %v", err)
    }

    data, err := os.ReadFile(filepath.Join(selected.workspaceDir, "C", "EDITOR", marker))

    if err != nil || string(data) != "ONE" {
        t.Fatalf("lost the original folder: %q, %v", data, err)
    }
}
