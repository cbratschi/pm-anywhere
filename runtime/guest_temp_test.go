package pm

import (
    "strings"
    "testing"
)

// TestGuestTemporaryDirectory starts an original-style program with a C:
// tree saved before TEMP existed. Startup must repair the missing folder
// without restoring removed system files or deleting earlier scratch data.
func TestGuestTemporaryDirectory(t *testing.T) {
    useTestEngine(t)

    const (
        program   = "C:\\TEST.EXE"
        directory = "C:\\TEMP"
        file      = directory + "\\PREVIOUS.DAT"
        contents  = "keep me"
    )

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    legacy := NewDrive()

    defer legacy.Close()

    if _, err := legacy.Put(program, sessionImage("TEST", false)); err != nil {
        t.Fatal(err)
    }

    saved, err := legacy.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    if err := drive.RestoreWorkspace(saved); err != nil {
        t.Fatal(err)
    }

    start := func() {
        t.Helper()

        m, err := drive.StartProgram(program, "")

        if err != nil {
            t.Fatal(err)
        }

        defer m.Close()

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        if !drive.dirs[directory] || !drive.writablePath(directory) || drive.HasPath("C:\\CONFIG.SYS") {
            t.Fatal("unexpected system tree after launch", drive.Names())
        }
    }

    start()

    if _, err := drive.Put(file, []byte(contents)); err != nil {
        t.Fatal(err)
    }

    start()

    if data, err := drive.CopyFile(file); err != nil || string(data) != contents {
        t.Fatal("guest temporary file was replaced", err)
    }
}

// TestGuestTemporaryOverrides keeps custom settings on the guest. Even a
// colliding regular file must be preserved when the default is unusable.
func TestGuestTemporaryOverrides(t *testing.T) {
    useTestEngine(t)

    const (
        program     = "C:\\TEST.EXE"
        config      = "C:\\CONFIG.SYS"
        occupied    = "C:\\TEMP"
        contents    = "guest document"
        replacement = "C:\\SCRATCH"
        custom      = "SET TMP=" + replacement + "\r\nSET TEMP=" + replacement + "\r\n"
    )

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    if _, err := drive.Put(occupied, []byte(contents)); err != nil {
        t.Fatal(err)
    }

    if _, err := drive.Put(program, sessionImage("TEST", false)); err != nil {
        t.Fatal(err)
    }

    first, err := drive.StartProgram(program, "")

    if err != nil {
        t.Fatal(err)
    }

    defer first.Close()

    if err := first.Run(); err == nil || !strings.Contains(err.Error(), occupied) {
        t.Fatal("did not report the conflicting file", err)
    }

    if _, err := drive.AddFolder("SCRATCH", nil); err != nil {
        t.Fatal(err)
    }

    if _, err := drive.Put(config, []byte(custom)); err != nil {
        t.Fatal(err)
    }

    second, err := drive.StartProgram(program, "")

    if err != nil {
        t.Fatal(err)
    }

    defer second.Close()

    for _, name := range []string{"TMP", "TEMP"} {
        if got := second.text(second.environmentValue(name)); got != replacement {
            t.Fatalf("%s = %q", name, got)
        }
    }

    if err := second.Run(); err != nil {
        t.Fatal(err)
    }

    if data, err := drive.CopyFile(occupied); err != nil || string(data) != contents {
        t.Fatal("guest document was replaced", err)
    }
}
