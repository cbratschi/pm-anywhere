package pmfont

import (
    "bytes"
    "os"
    "testing"

    "golang.org/x/text/encoding/charmap"
)

// TestMeasurements checks the same CP850 advances on both sides of the API.
func TestMeasurements(t *testing.T) {
    m := Default.Metrics()

    if m.Width("WWWW") <= m.Width("iiii") || m.Width("Address: ") <= m.Width("Address:") {
        t.Fatal("missing proportional widths or trailing space")
    }

    fixed := (Face{Mono: true, Em: 12}).Metrics()

    if fixed.Width("iiii") != fixed.Width("WWWW") {
        t.Fatal("monospaced font")
    }

    for _, text := range []string{"Öffnen", "größer", "Address: ", "Unregistered", "C:\\SDK"} {
        data, err := charmap.CodePage850.NewEncoder().Bytes([]byte(text))

        if err != nil || m.Measure(data) != m.Width(text) {
            t.Fatal(text, err)
        }

        var p Painter

        for _, dpi := range []int{96, 120, 144, 192, 96} {
            im := p.Draw(Default, text, 0x80, dpi, 4096)

            if im.Bounds().Dx() != (m.Width(text) * dpi + 48) / 96 ||
                im.Bounds().Dy() != (m.Height() * dpi + 48) / 96 ||
                bytes.Equal(im.Pix, make([]byte, len(im.Pix))) {
                t.Fatal(text, dpi, im.Bounds())
            }
        }
    }
}

// TestWorkplace checks that the packaged fonts provide real screen strikes
// for both weights, including high CP850 characters, and scalable outlines.
func TestWorkplace(t *testing.T) {
    for _, bold := range []bool{false, true} {
        for _, em := range []int{12, 15, 24} {
            f := Face{Name: "WarpSans", Em: em, Bold: bold}
            m := f.Metrics()

            if m.Source != "Workplace Sans" || (m.bitmap != nil) != (em != 24) {
                t.Fatalf("missing Workplace Sans em=%d bold=%v", em, bold)
            }

            var p Painter

            for _, text := range []string{"A", "ü", "Ö", "ß", "g"} {
                im := p.Draw(f, text, 0xffffff, 96, 200)

                if bytes.Equal(im.Pix, make([]byte, len(im.Pix))) {
                    t.Fatalf("empty %q at %d", text, em)
                }
            }

            t.Log(em, bold, m.Width("Address: "), m.Width("Unregistered"))
        }
    }
}

// TestPCArrowAdvances checks that rendering the two PC control symbols as
// arrows preserves the application's original CP850 layout.
func TestPCArrowAdvances(t *testing.T) {
    const arrows = "\x10\x11" // PC right and left triangles.

    metrics := Default.Metrics()

    if metrics.Width(arrows) != metrics.Measure([]byte(arrows)) {
        t.Fatal("directional symbols changed the original byte advances")
    }
}

// TestSupplementalGlyphs verifies PM's PC symbols at normal and fractional
// scale with no privately installed screen font.
func TestSupplementalGlyphs(t *testing.T) {
    checkCalculatorGlyphs(t)
}

// checkCalculatorGlyphs exercises repeated fallback lookups in one painter.
// Distinct symbols must not share the cached CP850 substitution character.
func checkCalculatorGlyphs(t *testing.T) {
    t.Helper()

    const (
        scaled = logicalDPI * 3 / 2 // 150 percent, including fractional cell boundaries.
        ink    = 0x111111           // Nonzero RGB identifies a painted glyph in a transparent strip.
        limit  = 64                 // Device pixels, wider than any individual calculator caption.
    )

    var painter Painter

    for _, dpi := range []int{logicalDPI, scaled} {
        masks := make(map[string]rune)

        for _, symbol := range "?π↔∙•\x10\x11" {
            strip := painter.Draw(Default, string(symbol), ink, dpi, limit)

            if strip == nil || strip.Bounds().Empty() || bytes.Equal(strip.Pix, make([]byte, len(strip.Pix))) {
                t.Fatalf("missing glyph %q at %d dpi", symbol, dpi)
            }

            key := string(strip.Pix)

            if other, exists := masks[key]; exists {
                t.Fatalf("%q reused the glyph for %q at %d dpi", symbol, other, dpi)
            }

            masks[key] = symbol
        }
    }
}

// TestPersonalCache is optional. No IBM font or derived glyphs are fixtures.
func TestPersonalCache(t *testing.T) {
    path := os.Getenv("PMANYWHERE_TEST_FONT")

    if path == "" {
        t.Skip("set PMANYWHERE_TEST_FONT to a private WarpSans cache")
    }

    data, err := os.ReadFile(path)

    if err != nil {
        t.Fatal(err)
    }

    var p Painter

    before := p.Draw(Default, "Address: ", 0xffffff, 96, 200)

    if err := InstallWarpSans(data); err != nil {
        t.Fatal(err)
    }

    defer InstallWarpSans(nil)

    checkCalculatorGlyphs(t)

    for _, bold := range []bool{false, true} {
        for _, em := range []int{12, 15} {
            f := Face{Name: "WarpSans", Em: em, Bold: bold}
            m := f.Metrics()
            fields, ok := m.Physical()

            if !ok || m.Source != "WarpSans" || int(fields[2]) != em || (fields[17] == 7) != bold {
                t.Fatal("wrong WarpSans strike")
            }

            if em == 12 && !bold && (m.Width("Address: ") != 42 || m.Width("Unregistered") != 55) {
                t.Fatal("wrong 96 dpi advances")
            }

            checkWarpGlyphs(t, m)
            checkWarpCapitalC(t, m.bitmap)
            t.Log(em, bold, m.Width("Address: "), m.Width("Unregistered"))
        }
    }

    after := p.Draw(Default, "Address: ", 0xffffff, 96, 200)

    if bytes.Equal(before.Pix, after.Pix) {
        t.Fatal("painter retained substituted glyphs")
    }

    data[len(data) - 8193] = 0

    if InstallWarpSans(data) == nil || Default.Metrics().Source != "WarpSans" {
        t.Fatal("invalid cache replaced current font")
    }
}

// TestScaledScreenFont requires real outline coverage, including when a
// local WarpSans strike supplies the logical widths on the test machine.
func TestScaledScreenFont(t *testing.T) {
    var painter Painter

    for _, dpi := range []int{120, 144, 192} {
        strip := painter.Draw(Default, "Address: C:\\SDK", 0, dpi, 1024)
        smooth := false

        for i := 3; i < len(strip.Pix); i += 4 {
            if alpha := strip.Pix[i]; alpha > 0 && alpha < 255 {
                smooth = true

                break
            }
        }

        if !smooth {
            t.Errorf("%d dpi used enlarged monochrome glyphs", dpi)
        }
    }
}
