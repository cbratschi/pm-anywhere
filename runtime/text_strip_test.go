package pm

import (
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestTextStripBudget verifies that both orientations reserve the same
// logical area and that painting clipped text stays inside the reservation.
func TestTextStripBudget(t *testing.T) {
    const (
        available = 11 // Visible pels before a pane clips the end of the first word.
        retina = 2     // Backing pixels per logical pel at 100% on a Retina screen.
        shortfall = 1  // Miss the required area by a single pel.
    )

    var painter pmfont.Painter

    for _, vertical := range []bool{false, true} {
        run := CaptionRun("Directory settings")
        run.Font.Vertical = vertical
        run.clipWidth = available
        height := run.Font.Metrics().Height()
        area := available * height
        remaining := area - shortfall

        if _, ok := run.Strip(logicalDPI, &remaining); ok || remaining != area - shortfall {
            t.Fatal("an unsuccessful reservation charged the paint batch")
        }

        remaining = area
        strip, ok := run.Strip(logicalDPI * retina, &remaining)
        want := image.Pt(available, height)

        if vertical {
            want = image.Pt(height, available)
        }

        if !ok || remaining != 0 || strip.Size != want ||
            strip.Text != run.Text || strip.Ink != run.RGB() {
            t.Fatalf("reservation %+v, remaining %d, want logical size %v", strip, remaining, want)
        }

        if got := strip.Draw(&painter).Bounds().Size(); got != want.Mul(retina) {
            t.Fatalf("painted size %v, want %v", got, want.Mul(retina))
        }
    }
}
