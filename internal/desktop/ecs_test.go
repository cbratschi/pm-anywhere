package desktop

import (
    "pmanywhere/internal/chrome"
    "testing"
)

// TestECSArt verifies that increased DPI generates newly sampled control edges.
func TestECSArt(t *testing.T) {
    for _, size := range []int{24, 30, 36, 48, 72} {
        for _, kind := range []string{"min", "max", "restore", "close"} {
            im := chrome.Control("ecs", kind, size, false)

            if im.Bounds().Dx() != size || im.NRGBAAt(0, 0).A != 0 || im.NRGBAAt(size / 2, size / 2).A != 255 {
                t.Fatalf("invalid %s control at %d pixels", kind, size)
            }

            partial := 0

            for i := 3; i < len(im.Pix); i += 4 {
                if im.Pix[i] > 0 && im.Pix[i] < 255 {
                    partial++
                }
            }

            if partial < size {
                t.Fatalf("aliased %s rim at %d pixels", kind, size)
            }
        }
    }
}
