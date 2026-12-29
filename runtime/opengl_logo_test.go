package pm

import (
    "archive/zip"
    "bytes"
    "crypto/sha256"
    "fmt"
    "io"
    "os"
    "strings"
    "testing"
)

// TestOpenGLLogoWindow verifies the original IBM GLUT visual selection and
// main-window startup. This is not an assertion that its render thread works.
func TestOpenGLLogoWindow(t *testing.T) {
    const (
        archive = "../../gllogo-ibm-glut.zip"
        hash    = "01544daf1776ebbe29a62cb4de0866485e9078b3f0064945149444132965048d"
        title   = "3D Logo"
    )

    raw, err := os.ReadFile(archive)

    if os.IsNotExist(err) {
        t.Skip("private original GL Logo/IBM GLUT archive unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    if fmt.Sprintf("%x", sha256.Sum256(raw)) != hash {
        t.Fatal("different private original fixture")
    }

    z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))

    if err != nil {
        t.Fatal(err)
    }

    files := map[string][]byte{}

    for _, member := range z.File {
        input, err := member.Open()

        if err != nil {
            t.Fatal(err)
        }

        files[member.Name], err = io.ReadAll(input)

        input.Close()

        if err != nil {
            t.Fatal(err)
        }
    }

    useTestEngine(t)

    m, err := NewWithLibraries("GLLOGO.EXE", files["gllogo.exe"], "", map[string][]byte{"GLUT.DLL": files["GLUT.DLL"]})

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    for _, name := range []string{"ENV.SRC", "FONT.SRC", "STRING.SRC"} {
        if _, err = m.Drive.Put(name, files[name]); err != nil {
            t.Fatal(err)
        }
    }

    stats := m.ObserveImports()

    if err = m.Run(); err != nil || m.ExitCode >= 0 || !strings.Contains(m.Title(), title) {
        t.Fatalf("original GLUT main window: %q, exit %d, error %v", m.Title(), m.ExitCode, err)
    }

    g := m.glCurrent()

    if g == nil || !g.double || !g.accumEnabled {
        t.Fatal("original visual does not have the requested accumulation buffer")
    }

    for _, entry := range stats.Imports {
        if entry.Calls > 0 && entry.Name == "" {
            t.Fatal("reached unmapped original import", entry.Key)
        }
    }

    t.Logf("original GLUT main window reached idle; render worker not asserted: %q", m.Title())
}
