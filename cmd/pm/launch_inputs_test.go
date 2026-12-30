package main

import (
    "bytes"
    "image"
    "os"
    "path/filepath"
    "slices"
    "testing"

    "pmanywhere/internal/desktop"
    pm "pmanywhere/runtime"
)

// TestStarterFiles uses a bundled program to check the virtual application
// directory and default documents without touching a saved user profile.
func TestStarterFiles(t *testing.T) {
    const (
        imageName = "C:\\SPIRAL.BMP"
        document  = "C:\\NOTES.TXT"
        edited    = "saved in my workspace"
        original  = "C:\\APPS\\MIXOMAT.EXE"
    )

    root := filepath.Join("..", "..")
    archive, err := os.ReadFile(filepath.Join(root, "apps", "mixom200.zip"))

    if err != nil {
        t.Fatal(err)
    }

    drive := pm.NewDrive()

    if _, err := drive.Put(document, []byte(edited)); err != nil {
        t.Fatal(err)
    }

    if err := supplyStarterFiles(drive, root, archive, "MIXOMAT.EXE"); err != nil {
        t.Fatal(err)
    }

    source, err := os.ReadFile(filepath.Join(root, "apps", "SPIRAL.BMP"))

    if err != nil {
        t.Fatal(err)
    }

    if copy, err := drive.CopyFile(imageName); err != nil || !bytes.Equal(copy, source) {
        t.Fatalf("missing or changed launch image: %v", err)
    }

    if !drive.HasPath(original) || !drive.HasPath("C:\\GALLERY.BMP") {
        t.Fatal("the program directory or sample gallery was not installed")
    }

    if _, err := drive.Put(original, []byte(edited)); err != nil {
        t.Fatal(err)
    }

    if err := supplyStarterFiles(drive, root, archive, "MIXOMAT.EXE"); err != nil {
        t.Fatal(err)
    }

    for _, name := range []string{original, document} {
        if data, err := drive.CopyFile(name); err != nil || string(data) != edited {
            t.Fatalf("launch replaced %s: %v", name, err)
        }
    }
}

// TestLaunchClientSize verifies logical client dimensions are optional,
// bounded and forwarded by the catalog independently of the program name.
func TestLaunchClientSize(t *testing.T) {
    const (
        logicalWidth  = 640 // Measured orbit surface in PM pels.
        logicalHeight = 420
        request       = "640x420"
    )

    for _, size := range []string{"", "-1x100", "0x100", "30", "12x4x3", "100000x100000"} {
        if _, err := parseClientSize(size); err == nil {
            t.Fatalf("accepted invalid dimensions %q", size)
        }
    }

    pt, err := parseClientSize(request)

    if err != nil || pt != image.Pt(logicalWidth, logicalHeight) {
        t.Fatalf("parsed extent %v: %v", pt, err)
    }

    file := filepath.Join(t.TempDir(), "catalog.json")
    catalog := []byte(`[{"Key":"sample","Name":"Viewer","Program":"viewer.exe","ClientSize":"640x420"}]`)

    if err := os.WriteFile(file, catalog, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    apps, err := loadLauncherCatalog(file)

    if err != nil || len(apps) != 1 || apps[0].clientSize != request {
        t.Fatalf("custom size lost: %v %v", apps, err)
    }

    args := apps[0].arguments(t.TempDir(), desktop.Options{})
    index := slices.Index(args, "-client-size")

    if index < 0 || index + 1 >= len(args) || args[index + 1] != request {
        t.Fatalf("missing size argument: %q", args)
    }
}
