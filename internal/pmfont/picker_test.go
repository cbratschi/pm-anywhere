package pmfont

import (
    "bytes"
    "strings"
    "testing"
)

// TestPickerOutlines verifies that the preview uses the chosen font file.
// Go Mono's cuts share their advances, so measuring alone cannot detect a
// missing bold italic outline.
func TestPickerOutlines(t *testing.T) {
    const (
        em     = 24  // Sample at 18 points on the logical screen.
        dpi    = 144 // Host UI at 150 percent.
        black  = 0x000000
        sample = "AaBbCc 123"
    )

    var painter Painter

    seen := make(map[string]bool)
    cuts := make(map[string][]byte)

    for _, entry := range PickerFaces() {
        key := strings.ToLower(entry.Family + "\x00" + entry.Style)

        if seen[key] {
            t.Fatalf("duplicate picker entry for %q %q", entry.Family, entry.Style)
        }

        seen[key] = true

        if entry.Family != "Go Mono" || entry.Style != "Regular" && entry.Style != "Bold Italic" {
            continue
        }

        face, ok := entry.Face(em)

        if !ok || !face.Mono || face.Bold != entry.Bold || face.Italic != entry.Italic {
            t.Fatalf("wrong outline for %s %s", entry.Family, entry.Style)
        }

        width := face.Metrics().Width(sample)
        image := painter.Draw(face, sample, black, dpi, width)

        cuts[entry.Style] = bytes.Clone(image.Pix)
    }

    plain, styled := cuts["Regular"], cuts["Bold Italic"]

    if len(plain) == 0 || len(styled) == 0 || bytes.Equal(plain, styled) {
        t.Fatal("regular and bold italic samples must have distinct outlines")
    }
}
