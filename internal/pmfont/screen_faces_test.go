package pmfont

import "testing"

// TestScreenFaces compares the guest-visible catalog with the bundled
// outlines. Local fonts offered by the chooser must never enter it.
func TestScreenFaces(t *testing.T) {
    faces, bundled := ScreenFaces(), bundledPickerFaces()

    if len(faces) != len(bundled) {
        t.Fatalf("got %d faces, expected %d packaged outlines", len(faces), len(bundled))
    }

    for i, face := range faces {
        source := bundled[i].load()

        if face.Family() != source.family || face.Name != source.full ||
            face.selected != source || face.Bold != source.bold ||
            face.Italic != source.italic || !face.IsOutline() {
            t.Fatalf("physical identity changed for %q", source.full)
        }
    }
}

// TestScreenStrikes checks that the public inventory keeps the original
// sizes and weights of the four independently selected bitmap strikes.
func TestScreenStrikes(t *testing.T) {
    if err := InstallWarpSans(syntheticWarpCache(t)); err != nil {
        t.Fatal(err)
    }

    defer Install(nil)

    faces := ScreenFaces()

    if len(faces) != len(family{}) + len(bundledPickerFaces()) {
        t.Fatal("a physical size or weight was lost")
    }

    for i, face := range faces[:len(family{})] {
        want := warpFamily

        if i >= warpStrikes {
            want += " Bold"
        }

        fields, bitmap := face.Metrics().Physical()

        if !bitmap || face.IsOutline() || face.Family() != warpFamily || face.Name != want ||
            face.Em != int(fields[warpEm]) || face.Bold != (fields[warpWeight] == warpBold) {
            t.Fatalf("strike %d lost its name, size or style", i)
        }
    }
}
