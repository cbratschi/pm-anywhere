package pm

import (
    "strings"
    "testing"
)

// TestFileDialogVirtualPaths accepts OS/2 paths in the displayed directory,
// on the active root and on another mounted drive. No file is opened by the
// validator and no selection can change a guest's working directory.
func TestFileDialogVirtualPaths(t *testing.T) {
    const folder = "C:\\WORK"

    machine := &Machine{Drive: NewDrive()}
    picker := filePicker{Machine: machine, folder: folder}
    drive := machine.Drive

    if _, err := drive.Put("WORK\\SUB\\FIRST.TXT", nil); err != nil {
        t.Fatal(err)
    }

    if err := drive.Mount("D", map[string][]byte{"DOCS/README.TXT": nil}); err != nil {
        t.Fatal(err)
    }

    for name, want := range map[string]string{
        "a file.txt":             "C:\\WORK\\A FILE.TXT",
        "sub\\first.txt":         "C:\\WORK\\SUB\\FIRST.TXT",
        "\\root.txt":             "C:\\ROOT.TXT",
        "c:\\work\\sub\\new.txt": "C:\\WORK\\SUB\\NEW.TXT",
        "D:\\docs\\readme.txt":   "D:\\DOCS\\README.TXT",
    } {
        if got := picker.path(name); got != want {
            t.Errorf("%q resolved as %q, want %q", name, got, want)
        }
    }

    picker.save = true

    if got := picker.path("C:\\WORK\\NEW.TXT"); got != "C:\\WORK\\NEW.TXT" {
        t.Fatalf("valid virtual save target rejected as %q", got)
    }

    for _, name := range []string{
        "", ".", "..", ".\\a", "..\\b", "SUB\\..\\c", "C:", "C:\\", "C:relative",
        "missing\\file", "Z:\\absent", "A:\\floppy", "D:\\docs\\readme.txt",
        "/tmp/file", "C:/file", "\\\\server\\share\\file", "C:\\\\host",
        "\\DEV\\CD-ROM2$", "\\PIPE\\channel", oemHelper, "C:\\NUL", "con.txt", "LPT1",
        "COM2.dat", "AUX", "FILE:STREAM", "file?.txt", "*.txt", "a\x00b", "a\tb",
        strings.Repeat("x", guestPathBytes),
    } {
        if got := picker.path(name); got != "" {
            t.Errorf("invalid save path %q resolved as %q", name, got)
        }
    }

    if picker.folder != folder || drive.resolve(".") != "C:\\" {
        t.Fatal("typed path changed the displayed or current directory")
    }
}
