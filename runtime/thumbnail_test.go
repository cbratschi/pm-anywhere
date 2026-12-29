package pm

import (
    "bytes"
    "image"
    "image/color"
    "image/jpeg"
    "os"
    "strings"
    "testing"

    "pmanywhere/program"
)

// thumbnailSession imports two unmodified bitmap samples in the selected
// guest directory and starts the original dialog with its sibling DLLs.
func thumbnailSession(t *testing.T, folder string) *Machine {
    t.Helper()
    useTestEngine(t)

    const (
        archive = "../apps/fbrowser.zip"
        member  = "FBTHUMB.EXE"
    )

    for _, path := range []string{archive, "../apps/JULIA.BMP", "../apps/SPIRAL.BMP"} {
        if _, err := os.Stat(path); os.IsNotExist(err) {
            t.Skip("missing local fixture " + path)
        }
    }

    packed, err := program.ReadFile(archive)

    if err != nil {
        t.Fatal(err)
    }

    name, data, err := program.Decode(archive, packed, member)

    if err != nil {
        t.Fatal(err)
    }

    inputs, err := program.ArchiveInputs(packed, member)

    if err != nil {
        t.Fatal(err)
    }

    m, err := NewWithDirectory(name, data, "C:\\" + folder, inputs.Libraries, inputs.Directory)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)
    inputs.Times.Apply(m.Drive)

    m.StandardDialogs = true

    for _, file := range []string{"JULIA.BMP", "SPIRAL.BMP"} {
        if _, err := program.ImportInto(m.Drive, "../apps/" + file, folder); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    return m
}

// generateThumbnails resumes the guest across cooperative CPU slices, just
// as an interactive host does between the two output files.
func generateThumbnails(t *testing.T, m *Machine) {
    t.Helper()
    pressDialogButton(t, m, didOK)

    for m.Busy() {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }
}

// TestThumbnailGeneration exercises the nested settings dialog and status
// MLE while the guest worker builds a JPEG and clickable HTML index.
func TestThumbnailGeneration(t *testing.T) {
    const (
        imageSettings = 121 // FBTHUMB image settings button in the dialog resource.
        cell          = 64  // Default square cell size in guest pixels.
        gap           = 10  // Horizontal spacing between neighboring cells.
        cells         = 2   // Both imported images fit in a single row.
        minimumColors = 256 // Reject blank or heavily reduced guest output.
    )

    m := thumbnailSession(t, "PHOTOS")

    pressDialogButton(t, m, imageSettings)
    pressDialogButton(t, m, didOK)
    generateThumbnails(t, m)

    var log string

    for _, field := range m.Canvas().Fields {
        if field.Multiline {
            log = field.Text
        }
    }

    if !strings.Contains(log, "directory scanned: 2 images") || !strings.HasSuffix(log, "Done.\n") {
        t.Fatalf("incomplete status log %q", log)
    }

    encoded, err := m.Drive.CopyFile("C:\\PHOTOS\\index.jpg")

    if err != nil {
        t.Fatal(err)
    }

    picture, err := jpeg.Decode(bytes.NewReader(encoded))

    if err != nil {
        t.Fatal(err)
    }

    if want := image.Rect(0, 0, cells * cell + gap, cell); picture.Bounds() != want {
        t.Fatalf("thumbnail size %v, want %v", picture.Bounds(), want)
    }

    for tile := range cells {
        colors := make(map[color.Color]bool)

        for y := range cell {
            for x := range cell {
                colors[picture.At(tile * (cell + gap) + x, y)] = true
            }
        }

        if len(colors) < minimumColors {
            t.Fatalf("thumbnail %d has only %d colors", tile, len(colors))
        }
    }

    html, err := m.Drive.CopyFile("C:\\PHOTOS\\index.html")

    if err != nil {
        t.Fatal(err)
    }

    for _, part := range []string{
        "<a href=\".\">C:\\PHOTOS</a>",
        "href=\"JULIA.BMP\"",
        "href=\"SPIRAL.BMP\"",
        "<img src=\"index.jpg\" usemap=\"#map1\"",
    } {
        if !bytes.Contains(html, []byte(part)) {
            t.Fatalf("guest map missing %q", part)
        }
    }
}

// TestThumbnailRootDirectory prints the original drive-root link for an
// eCS comparison. Do not normalize or assert the value emitted by the guest.
func TestThumbnailRootDirectory(t *testing.T) {
    m := thumbnailSession(t, "")

    generateThumbnails(t, m)

    html, err := m.Drive.CopyFile("C:\\index.html")

    if err != nil {
        t.Fatal(err)
    }

    _, body, _ := strings.Cut(string(html), "<h1>")
    heading, _, _ := strings.Cut(body, "</h1>")

    t.Logf("C:\\ heading %q", heading)
}
