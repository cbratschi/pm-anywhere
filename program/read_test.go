package program

import (
    "archive/zip"
    "bytes"
    "os"
    "path/filepath"
    "testing"
    "time"
)

// TestDataRoot checks that all Mac app tools see the same resources while
// ordinary installations can still use a directory named MacOS.
func TestDataRoot(t *testing.T) {
    root := t.TempDir()
    contents := filepath.Join(root, "PM Anywhere.app", "Contents")
    flat := filepath.Join(root, "Contents", "MacOS")

    for _, name := range []string{"pm", "pmweb", "vpc"} {
        if got := DataRoot(filepath.Join(contents, "MacOS", name)); got != filepath.Join(contents, "Resources") {
            t.Fatalf("unexpected resources for %s: %s", name, got)
        }
    }

    if got := DataRoot(filepath.Join(flat, "pm")); got != flat {
        t.Fatalf("ordinary host resolved to %s", got)
    }
}

// TestMemberSelection checks ambiguous archives and nested EXE display names.
func TestMemberSelection(t *testing.T) {
    var buf bytes.Buffer

    zw := zip.NewWriter(&buf)

    for _, name := range []string{"A.EXE", "tools/demo.exe"} {
        part, err := zw.Create(name)

        if err != nil {
            t.Fatal(err)
        }

        if _, err := part.Write([]byte(name)); err != nil {
            t.Fatal(err)
        }
    }

    if err := zw.Close(); err != nil {
        t.Fatal(err)
    }

    file := filepath.Join(t.TempDir(), "apps.zip")

    if err := os.WriteFile(file, buf.Bytes(), 0600); err != nil {
        t.Fatal(err)
    }

    if _, _, err := Read(file, ""); err == nil {
        t.Error("chose an ambiguous EXE")
    }

    name, data, err := Read(file, "TOOLS/DEMO.EXE")

    if err != nil || name != "DEMO.EXE" || string(data) != "tools/demo.exe" {
        t.Fatal(name, err)
    }
}

// TestRunSelection verifies that a RUN helper requires an explicit member
// name and does not compete with the normal executable during ZIP loading.
func TestRunSelection(t *testing.T) {
    var buf bytes.Buffer

    archive := zip.NewWriter(&buf)

    for _, name := range []string{"MAIN.EXE", "Tools/Helper.Run", "OTHER.DAT"} {
        entry, err := archive.Create(name)

        if err != nil {
            t.Fatal(err)
        }

        if _, err := entry.Write([]byte(name)); err != nil {
            t.Fatal(err)
        }
    }

    if err := archive.Close(); err != nil {
        t.Fatal(err)
    }

    name, _, err := Decode("APP.ZIP", buf.Bytes(), "")

    if err != nil || name != "MAIN.EXE" {
        t.Fatalf("default selection %q, error %v", name, err)
    }

    name, data, err := Decode("APP.ZIP", buf.Bytes(), "tools/helper.run")

    if err != nil || name != "HELPER.RUN" || string(data) != "Tools/Helper.Run" {
        t.Fatalf("explicit selection %q, data %q, error %v", name, data, err)
    }

    if _, _, err := Decode("APP.ZIP", buf.Bytes(), "OTHER.DAT"); err == nil {
        t.Fatal("selected a data file as a program")
    }
}

// TestArchiveLibraries limits automatic discovery to the chosen program's directory.
func TestArchiveLibraries(t *testing.T) {
    var buf bytes.Buffer

    modified := time.Date(2001, time.February, 10, 17, 47, 48, 0, time.UTC)
    archive := zip.NewWriter(&buf)
    names := []string{
        "tools/view.exe",
        "Tools/paint.dll",
        "tools/PMWIN.DLL",
        "tools/DOSCALL1.DLL",
        "tools/HELPMGR.DLL",
        "other/paint.dll",
        "tools/sub/private.dll",
    }

    for _, name := range names {
        file, err := archive.CreateHeader(&zip.FileHeader{Name: name, Modified: modified})

        if err != nil {
            t.Fatal(err)
        }

        if _, err := file.Write([]byte(name)); err != nil {
            t.Fatal(err)
        }
    }

    if err := archive.Close(); err != nil {
        t.Fatal(err)
    }

    for _, member := range []string{"", "TOOLS/VIEW.EXE"} {
        libs, times, err := ArchiveModules(buf.Bytes(), member)

        if err != nil || len(libs) != 1 || string(libs["PAINT.DLL"]) != "Tools/paint.dll" {
            t.Fatalf("member %q returned %v, %v", member, libs, err)
        }

        const selectedFiles = 2 // Only the program and its sibling library.

        if len(times) != selectedFiles || !times["view.exe"].Equal(modified) ||
            !times["paint.dll"].Equal(modified) {
            t.Fatalf("member %q returned incorrect module times %v", member, times)
        }

        invalidNames := []string{
            "pmwin.dll",
            "doscall1.dll",
            "helpmgr.dll",
            "paint.dll",
            "../lib.dll",
            "C:\\lib.dll",
            "lib.exe",
            "",
        }

        for _, invalid := range invalidNames {
            if err := libs.Add(invalid, []byte("data")); err == nil {
                t.Errorf("accepted %q", invalid)
            }
        }
    }
}
