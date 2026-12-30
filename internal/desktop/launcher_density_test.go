package desktop

import (
    "image"
    "image/color"
    "testing"
)

// TestLauncherProjection checks both sides of every rounded PM boundary
// throughout a launcher's width. Backing density cannot move a click.
func TestLauncherProjection(t *testing.T) {
    const (
        span   = 900 // Logical width of the initial workplace.
        whole  = 100 // UI scale denominator.
        retina = 2   // Backing pixels per Tk point.
    )

    percentages := []int{100, 125, 150, 175, 200} // Mac scale selections.

    for _, percent := range percentages {
        dpi := logicalDPI * percent / whole
        art := launcherArtwork{points: dpi, device: retina * dpi}

        for edge := 1; edge <= span; edge++ {
            point := (edge * percent + whole / 2) / whole

            if art.logicalPoint(point, point) != image.Pt(edge, edge) ||
                art.logicalPoint(point - 1, point - 1) != image.Pt(edge - 1, edge - 1) {
                t.Fatalf("hit target moved at %d%% on edge %d", percent, edge)
            }
        }
    }
}

// TestLauncherAlignment protects the fractional last row of a button at
// 125 percent zoom. Padding must leave the device mask exactly in place.
func TestLauncherAlignment(t *testing.T) {
    const (
        pointDPI     = 120 // 125 percent of 96 logical pels per inch.
        retina       = 2
        pointWidth   = 125 // Launch is 100 by 26 logical pels.
        pointHeight  = 33  // 32.5 Tk points round to 33.
        deviceHeight = 65  // 26 logical pels at 2.5 backing pixels per pel.
    )

    art := launcherArtwork{points: pointDPI, device: pointDPI * retina}
    points := image.Pt(pointWidth, pointHeight)
    raw := image.NewRGBA(image.Rect(0, 0, pointWidth * retina, deviceHeight))
    last := raw.Rect.Max.Sub(image.Pt(1, 1))

    raw.Set(last.X, last.Y, color.White)

    aligned := art.aligned(raw, points)

    if aligned.Rect.Size() != points.Mul(retina) ||
        aligned.RGBAAt(last.X, last.Y) != raw.RGBAAt(last.X, last.Y) ||
        aligned.RGBAAt(last.X, last.Y + 1) != (color.RGBA{}) {
        t.Fatal("a fractional-point control was stretched instead of padded")
    }
}

// TestLauncherButtonSize checks a monitor-limited scale where rounding the
// geometry in Tk points would lose the final device pixel of a PM button.
func TestLauncherButtonSize(t *testing.T) {
    const (
        pointDPI      = 175 // A 560-pel minimum fits 1,026 points at this DPI.
        retina        = 2   // Device pixels per Tk point on a Retina display.
        logicalWidth  = 148 // Logical PM width of a workspace action.
        logicalHeight = 26  // Logical PM button height.
        pointWidth    = 270 // Rounded 148 * 175 / 96.
        pointHeight   = 47  // Rounded 26 * 175 / 96.
        deviceHeight  = 95  // Rounded 26 * 350 / 96 before padding.
    )

    art := launcherArtwork{points: pointDPI, device: pointDPI}

    if size := art.buttonSize(logicalWidth, logicalHeight); size != image.Pt(pointWidth, pointHeight) {
        t.Fatalf("single-density button size = %v", size)
    }

    art.device *= retina
    size := art.buttonSize(logicalWidth, logicalHeight)
    raw := image.NewRGBA(image.Rect(0, 0, pointWidth * retina, deviceHeight))
    last := raw.Rect.Max.Sub(image.Pt(1, 1))

    raw.Set(last.X, last.Y, color.White)

    aligned := art.aligned(raw, size)

    if size != image.Pt(pointWidth, pointHeight + 1) ||
        aligned.Rect.Size() != size.Mul(retina) ||
        aligned.RGBAAt(last.X, last.Y) != raw.RGBAAt(last.X, last.Y) ||
        aligned.RGBAAt(last.X, last.Y + 1) != (color.RGBA{}) {
        t.Fatalf("partial button row was resampled at %v points", size)
    }
}

// TestLauncherFallback checks that the full-size program artwork follows
// the backing scale and one disabled entry cannot recolor other entries.
func TestLauncherFallback(t *testing.T) {
    const (
        retina   = 2                  // Backing pixels per Tk point.
        enlarged = logicalDPI * 3 / 2 // 150 percent UI scale.
    )

    art := launcherArtwork{device: logicalDPI}
    first := art.applicationIcon(nil)
    other := art.applicationIcon(nil)
    center := first.Bounds().Dx() / 2
    original := first.RGBAAt(center, center)

    if original.A == 0 || first.Bounds().Dx() != launcherIconSide {
        t.Fatal("missing launcher artwork")
    }

    first.SetRGBA(center, center, color.RGBA{})

    if other.RGBAAt(center, center) != original || art.fallback.RGBAAt(center, center) != original {
        t.Fatal("changed another entry's fallback icon")
    }

    art.device = retina * enlarged
    scaled := art.applicationIcon(nil)

    if scaled.Bounds().Dx() != pixels(launcherIconSide, retina * enlarged) ||
        scaled.Bounds() != art.fallback.Bounds() {
        t.Fatal("display change retained the previous backing size")
    }
}
