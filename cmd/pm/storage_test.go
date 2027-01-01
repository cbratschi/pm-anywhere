package main

import (
    "flag"
    "math"
    "os"
    "path/filepath"
    "slices"
    "testing"

    "pmanywhere/internal/hostfile"
    pm "pmanywhere/runtime"
)

// TestStorageFlags checks a direct launch and the launcher's reserialized
// options without starting a UI or opening any persistent user profile.
func TestStorageFlags(t *testing.T) {
    const quotaMiB = 48 // Above the historical total, below a host-sized volume.

    var settings storageOptions

    flags := flag.NewFlagSet("storage", flag.ContinueOnError)

    settings.register(flags)

    if err := flags.Parse(nil); err != nil || len(settings.arguments()) != 0 ||
        settings.filesystem != pm.JFS || settings.paceMedia || settings.limitMiB != pm.NoDiskLimit {
        t.Fatal("unexpected default storage settings", err, settings)
    }

    overrides := []string{"-filesystem", "HPFS", "-disk-limit-mib", "48", "-pace-media"}

    if err := flags.Parse(overrides); err != nil || !slices.Equal(overrides, settings.arguments()) ||
        settings.limitMiB != quotaMiB || !settings.paceMedia {
        t.Fatal("launcher did not preserve the overrides", err, settings)
    }

    drive := pm.NewDrive()

    defer drive.Close()

    if err := settings.apply(drive, t.TempDir()); err != nil {
        t.Fatal(err)
    }

    settings.limitMiB = math.MaxInt / bytesPerMiB + 1

    if settings.validate() == nil {
        t.Fatal("quota conversion overflow")
    }

    settings.limitMiB = quotaMiB
    settings.filesystem = "invalid"

    if settings.validate() == nil {
        t.Fatal("accepted an unknown filesystem")
    }
}

// TestLargeProgramMetadata checks that the local catalog and direct launch
// accept the same raw file size without lifting the separate ZIP limit.
// An intentionally incomplete LX has no artwork or release date.
func TestLargeProgramMetadata(t *testing.T) {
    if !hostfile.Native {
        return
    }

    const (
        size   = hostfile.MemoryBytes + 1 // First size served by a mapping.
        header = "LX"
    )

    base := t.TempDir()
    path := filepath.Join(base, "LARGE.EXE")

    if err := os.WriteFile(path, []byte(header), catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    if err := os.Truncate(path, size); err != nil {
        t.Fatal(err)
    }

    choice := launcherChoice(programLocation{Path: path}.application(), base, base)

    if choice.SizeBytes != size || choice.Updated != "Unknown" || choice.Icon != nil {
        t.Fatalf("unexpected mapped program metadata: %+v", choice)
    }

    var views hostfile.Scope

    defer views.Close()

    launch := options{path: path}
    raw, err := launch.readArchive(&views)

    if err != nil || len(raw) != size || string(raw[:len(header)]) != header {
        t.Fatal("mapped program unavailable", err)
    }

    archive := filepath.Join(base, "LARGE.ZIP")

    if err := os.Rename(path, archive); err != nil {
        t.Fatal(err)
    }

    if _, err := readProgramSource(archive, &views); err == nil {
        t.Fatal("accepted an oversized ZIP")
    }

    if string(raw[:len(header)]) != header {
        t.Fatal("source rename changed a live program mapping")
    }
}
