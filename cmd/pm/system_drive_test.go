package main

import (
    "os"
    "path/filepath"
    "strings"
    "testing"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
)

// TestSystemDriveLaunch imports two original programs once, releases the
// profile between launches and runs each by its virtual name. Supplying a
// different file later must not replace the guest's working copy.
func TestSystemDriveLaunch(t *testing.T) {
    if !hostfile.Native {
        t.Skip("requires a native workspace")
    }

    const (
        sourceMode = 0600 // Private input fixtures.
        document   = "NOTES.DAT"
        tail       = "preserve this file"
        length     = hostfile.MemoryBytes + len(tail)
    )

    useNativeTestEngine(t)

    source := t.TempDir()
    system := t.TempDir()
    setup := options{
        Options:   desktop.Options{Theme: "warp4", Language: "en"},
        headless:  true,
        systemDir: system,
    }

    for _, archive := range []string{"edp101b2.zip", "bitmap.zip"} {
        name, data, err := program.Read(filepath.Join("../../apps", archive), "")

        if os.IsNotExist(err) {
            t.Skip("optional original archive unavailable", archive)
        }

        if err != nil {
            t.Fatal(err)
        }

        path := filepath.Join(source, name)

        if err := os.WriteFile(path, data, sourceMode); err != nil {
            t.Fatal(err)
        }

        setup.imports = append(setup.imports, path)
    }

    programs := setup.imports
    path := filepath.Join(source, document)
    file, err := os.Create(path)

    if err != nil {
        t.Fatal(err)
    }

    if _, err = file.WriteAt([]byte(tail), hostfile.MemoryBytes); err != nil {
        file.Close()

        t.Fatal(err)
    }

    if err := file.Close(); err != nil {
        t.Fatal(err)
    }

    setup.imports = append(setup.imports, path)

    for _, phase := range []string{"create", "repeat identical import"} {
        if status, err := start(setup); err != nil || status != launchSuccess {
            t.Fatalf("%s returned %d, %v", phase, status, err)
        }
    }

    for _, choice := range []options{
        {guestCommands: true, path: "EDITOR.EXE"},
        {guestCommands: true, systemDir: system},
        {guestCommands: true, systemDir: system, terminal: true, path: "EDITOR.EXE"},
    } {
        choice.Options = setup.Options

        if _, err := start(choice); err == nil || !strings.Contains(err.Error(), "-guest-commands") {
            t.Fatal("accepted guest command access without an installed PM program", err)
        }
    }

    for _, input := range programs {
        guest := setup
        guest.imports = nil
        guest.path = strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))

        if status, err := start(guest); err != nil || status != launchSuccess {
            t.Fatalf("%s returned %d, %v", guest.path, status, err)
        }
    }

    if err := os.WriteFile(path, []byte("host replacement"), sourceMode); err != nil {
        t.Fatal(err)
    }

    if _, err := start(setup); err == nil || !strings.Contains(err.Error(), "different guest file") {
        t.Fatal("conflicting input did not fail", err)
    }

    locked, err := workspace.Open(system, systemIdentity)

    if err != nil {
        t.Fatal(err)
    }

    defer locked.Close()

    if _, err := start(setup); err == nil {
        t.Fatal("accepted a concurrent writer")
    }

    var views hostfile.Scope

    defer views.Close()

    saved, err := views.Open(filepath.Join(system, "C", document))

    if err != nil || len(saved) != length || string(saved[hostfile.MemoryBytes:]) != tail {
        t.Fatalf("stored document size %d, %v", len(saved), err)
    }
}

// TestSystemDriveIsolation rejects options that would change profile
// ownership or give an installed application persistent host write access.
func TestSystemDriveIsolation(t *testing.T) {
    system := t.TempDir()

    for _, choice := range []options{
        {workspaceDir: t.TempDir()},
        {rwMounts: []string{"D=" + t.TempDir()}},
        {libraryDir: t.TempDir()},
        {example: "files"},
        {importDir: "..", imports: []string{"FILE.EXE"}},
    } {
        choice.systemDir = system

        if _, err := startInstalled(choice); err == nil {
            t.Fatal("accepted incompatible shared installation options")
        }
    }
}
