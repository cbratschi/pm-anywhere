package pm

import (
    "crypto/sha256"
    "fmt"
    "image"
    "testing"

    "pmanywhere/program"
)

// TestOriginalBillardGL follows the original acceleration prompt through
// scene preparation and two subsequent live frames. The private archive
// includes its own renderer. It is deliberately absent from the test suite
// unless a local copy is selected explicitly.
func TestOriginalBillardGL(t *testing.T) {
    const (
        archiveName = "bgl_120131.zip"
        member      = "bglm_os2.exe"
        digest      = "d4e668a64d0cb4dac91242cef46b7f6fa53226fb2416b094bbbeab13a0d20109"
        width       = 640 // Initial DIVE resolution in the 2012 distribution.
        height      = 480
        frameCount  = 2             // Require a second presentation after the loading screen.
        maxTurns    = 12000         // More than twice the observed startup in bounded CPU turns.
        sceneWork   = 1_000_000_000 // Texture generation between two guest imports.
    )

    data := fixtureFile(t, "PMANYWHERE_TEST_BILLARDGL", "")

    if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
        t.Fatal("unexpected private BillardGL archive")
    }

    useTestEngine(t)

    files, err := program.ArchiveFolder(data, member)

    if err != nil {
        t.Fatal(err)
    }

    name, exe, err := program.Decode(archiveName, data, member)

    if err != nil {
        t.Fatal(err)
    }

    m, err := NewWithDirectory(name, exe, "", files.Libraries, files.Directory)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.StandardDialogs = true

    if err := m.Run(); err != nil || m.Title() != "2D Acceleration" {
        t.Fatal("missing acceleration prompt", m.Title(), err)
    }

    pressDialogButton(t, m, mbIDYes)

    var loading *Drawing
    var frames int

    for range maxTurns {
        if err := m.Run(); err != nil || m.Stopped() {
            t.Fatal("DIVE startup failed", m.Calls, err)
        }

        if m.display.uninterrupted >= sceneWork {
            loading = m.Drawing
        }

        if loading == nil || m.Drawing == loading || !m.videoClient() {
            continue
        }

        if m.Drawing.Image.Bounds().Size() != image.Pt(width, height) {
            t.Fatal("unexpected DIVE size", m.Drawing.Image.Bounds())
        }

        loading = m.Drawing

        frames++

        if frames == frameCount {
            return
        }
    }

    t.Fatal("DIVE did not reach live frames", m.Calls, frames)
}
