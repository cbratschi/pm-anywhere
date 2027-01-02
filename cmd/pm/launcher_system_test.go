package main

import (
    "errors"
    "os"
    "slices"
    "testing"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/hostfile"
    "pmanywhere/program"
)

// TestInstalledChoices registers a real executable on a fresh system and
// reopens it through the native launcher. Direct opens and installed
// shortcuts both receive OS/2 commands without exposing host paths.
func TestInstalledChoices(t *testing.T) {
    if !hostfile.Native {
        t.Skip("requires a native workspace")
    }

    const (
        executable  = "C:\\VIEWER.EXE"
        title       = "Image viewer"
        oneShortcut = 1 // One explicit registration on an otherwise empty drive.
    )

    _, image, err := program.Read("../../apps/bitmap.zip", "")

    if errors.Is(err, os.ErrNotExist) {
        t.Skip("optional Bitmap Viewer archive unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    base := t.TempDir()
    storage := storageOptions{}
    available := make(map[string]launcherApp)
    theme := desktop.Options{Theme: "warp4", Language: "en"}
    choices, err := installedChoices(base, storage, available)

    if err != nil || len(choices) != 0 {
        t.Fatal(choices, err)
    }

    if _, err := os.Stat(sharedDirectory(base)); !errors.Is(err, os.ErrNotExist) {
        t.Fatal("listing installed programs created a profile", err)
    }

    func() {
        profile, drive, err := openSystemDrive(sharedDirectory(base), storage)

        if err != nil {
            t.Fatal(err)
        }

        defer profile.Close()
        defer drive.Close()

        if _, err := drive.Put(executable, image); err != nil {
            t.Fatal(err)
        }

        if err := drive.RegisterWorkplaceProgram(executable, title); err != nil {
            t.Fatal(err)
        }

        selected, err := selectHandler(drive, theme.Theme, executable)

        if err != nil || !slices.Contains(selected.arguments(base, theme), "-guest-commands") {
            t.Fatal("shared drive did not enable OS/2 commands", err)
        }

        if err := profile.Checkpoint(drive, false); err != nil {
            t.Fatal(err)
        }

        if _, err := installedChoices(base, storage, available); err == nil {
            t.Fatal("shared system opened twice under an active lock")
        }
    }()

    choices, err = installedChoices(base, storage, available)

    if err != nil || len(choices) != oneShortcut || choices[0].Name != title || choices[0].Detail != executable {
        t.Fatal(choices, err)
    }

    if !choices[0].Shared || choices[0].Persistent {
        t.Fatal("an installed shortcut must use the shared system only")
    }

    app := available[choices[0].Key]

    if app.installed == nil || app.installed.key == "" {
        t.Fatal("shortcut did not resolve to a program object")
    }

    want := []string{
        "-lang", theme.Language, "-theme", theme.Theme,
        "-system-drive", sharedDirectory(base), "-wp-program", "-guest-commands", app.installed.key,
    }

    if got := app.arguments(base, theme); !slices.Equal(got, want) {
        t.Fatalf("reopened arguments %q, want %q", got, want)
    }
}
