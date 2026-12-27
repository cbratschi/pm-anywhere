package pmfont

import (
    "os"
    "path/filepath"
    "testing"

    "golang.org/x/image/font/gofont/gobold"
    "golang.org/x/image/font/gofont/goregular"
)

// TestSystemPicker loads a real local Mac font through the same lazy loader
// as the preview. No family name or font file is copied into a fixture.
func TestSystemPicker(t *testing.T) {
    faces := systemPickerFaces()

    if len(faces) == 0 {
        t.Skip("no supported macOS system outlines")
    }

    entry := faces[0]
    face, ok := entry.Face(Default.Size())

    if !ok || face.Name != entry.Family || face.Metrics().Width("Aa0") <= 0 {
        t.Fatal("the local system catalog cannot load its first sample")
    }
}

// TestPickerChangedFile checks that a replaced file cannot silently change
// the font between indexing the catalog and making a selection.
func TestPickerChangedFile(t *testing.T) {
    const private = 0o600 // Temporary user-only font fixture.

    path := filepath.Join(t.TempDir(), "sample.ttf")

    if err := os.WriteFile(path, goregular.TTF, private); err != nil {
        t.Fatal(err)
    }

    entries := indexSystemFont(path)

    if len(entries) != 1 {
        t.Fatalf("indexed %d faces in a single outline", len(entries))
    }

    if err := os.WriteFile(path, gobold.TTF, private); err != nil {
        t.Fatal(err)
    }

    if _, ok := entries[0].Face(Default.Size()); ok {
        t.Fatal("opened a different face under the original family and style")
    }
}
