package pmfont

import (
    "bytes"
    "encoding/binary"
    "testing"

    "golang.org/x/image/font"
    "golang.org/x/image/font/sfnt"
    "golang.org/x/image/math/fixed"
    "golang.org/x/text/encoding/charmap"
)

// syntheticWarpCache supplies the four PMAFONT1 records with deliberately
// simple test cells. The same hollow box stands in for unrelated letters.
// There is no artwork or data from an installed font in this fixture.
func syntheticWarpCache(t *testing.T) []byte {
    t.Helper()

    var data bytes.Buffer

    data.WriteString(cacheMagic)

    for _, weight := range []uint16{5, 7} {
        for size, em := range []uint16{12, 15} {
            extra := uint16(size)
            s := strike{
                Fields: [46]uint16{
                    1:  850,
                    2:  em,
                    4:  12 + extra,
                    5:  2 + extra,
                    10: 7,
                    11: 7,
                    13: 14 + 2 * extra,
                    17: weight,
                    19: 96 + 24 * extra,
                    20: 96 + 24 * extra,
                    25: 90,
                    41: 1,
                },
            }

            for i := range s.Advances {
                s.Advances[i] = 7
            }

            //leave room for both positive and negative optical adjustments
            for _, r := range "HOTaotfvWä" {
                code, _ := charmap.CodePage850.EncodeRune(r)

                s.Rows[code] = [16]uint16{
                    4: 0x3800, 0x4400, 0x4400, 0x4400,
                    0x4400, 0x4400, 0x4400, 0x3800,
                }
            }

            //project the foot one column beyond the upright in the hollow test cell
            s.Rows['a'][11] = 0x3a00

            //give the smaller C flat ends and the larger one a short hook
            s.Rows['C'] = [strikeSide]uint16{
                4: 0x3e00, 0x4000, 0x4000, 0x4000,
                0x4000, 0x4000, 0x4000, 0x3e00,
            }

            if em == warpLargeEm {
                s.Rows['C'] = [strikeSide]uint16{
                    4: 0x3c00, 0x4200, 0x4000, 0x4000,
                    0x4000, 0x4000, 0x4200, 0x3c00,
                }
            }

            s.Rows['I'] = [16]uint16{4: 0x1000, 0x1000}
            s.Rows['-'] = [16]uint16{8: 0x7c00}
            s.Rows['y'] = [16]uint16{6: 0x8000}
            s.Rows['@'] = [16]uint16{4: 0x7c00, 0x4400, 0x4400, 0x4400, 0x7c00}

            if err := binary.Write(&data, binary.LittleEndian, s); err != nil {
                t.Fatal(err)
            }
        }
    }

    return data.Bytes()
}

// checkWarpGlyphs compares every encoded advance and outline to the strike
// that supplied it. Run this against the synthetic and optional real caches.
func checkWarpGlyphs(t *testing.T, m *Metrics) {
    t.Helper()

    family, data := m.WarpVector()

    if family == "" || len(data) == 0 || len(data) % sfntLong != 0 || fontTable(data).sum() != sfntSum {
        t.Fatal("missing or corrupt private TrueType font")
    }

    face, err := sfnt.Parse(data)

    if err != nil {
        t.Fatal(err)
    }

    var buf sfnt.Buffer

    name, err := face.Name(&buf, sfnt.NameIDFamily)

    if err != nil || name != family || face.NumGlyphs() != len(m.bitmap.Advances) + warpFirstGlyph {
        t.Fatalf(
            "invalid %s family or glyph count, got %q and %d glyphs (%v)",
            family,
            name,
            face.NumGlyphs(),
            err,
        )
    }

    em := fixed.I(int(m.bitmap.Fields[warpEm]))

    for i, width := range m.bitmap.Advances {
        code := byte(i)
        r := charmap.CodePage850.DecodeByte(code)
        id, err := face.GlyphIndex(&buf, r)

        if err != nil || int(id) != i + warpFirstGlyph {
            t.Fatalf("%s CP850 %02x maps to glyph %d (%v)", family, i, id, err)
        }

        advance, err := face.GlyphAdvance(&buf, id, em, font.HintingNone)

        if err != nil || advance != fixed.I(int(width)) || m.Width(string(r)) != int(width) {
            t.Fatalf("%s CP850 %02x advance %v, expected %d (%v)", family, i, advance, width, err)
        }

        path, err := face.LoadGlyph(&buf, id, em, nil)

        if err != nil {
            t.Fatal(err)
        }

        cell := m.bitmap.inkBounds(code)

        if cell.Empty() != (len(path) == 0) {
            t.Fatalf("%s CP850 %02x outline disagrees with its bitmap", family, i)
        }

        if cell.Empty() {
            continue
        }

        box := path.Bounds()

        if box.Min.X < fixed.I(cell.Min.X) || box.Max.X > fixed.I(cell.Max.X) ||
            box.Min.Y < fixed.I(cell.Min.Y - m.Ascent) || box.Max.Y > fixed.I(cell.Max.Y - m.Ascent) {
            t.Fatalf("%s CP850 %02x outline %v escaped cell %v", family, i, box, cell)
        }
    }
}

// TestWarpVector verifies the four process-local fonts, including empty
// spaces, counters, side bearings and positions of neighboring letters.
func TestWarpVector(t *testing.T) {
    const (
        sourceWidth = 7 // Advance of the synthetic cell in logical pixels.
        stretch     = 2 // Double the width alone through GpiSetCharBox.
    )

    if err := InstallWarpSans(syntheticWarpCache(t)); err != nil {
        t.Fatal(err)
    }

    defer InstallWarpSans(nil)

    if len(WarpDisplayFonts()) != len(family{}) {
        t.Fatal("missing display font")
    }

    for _, bold := range []bool{false, true} {
        for _, em := range []int{warpSmallEm, warpLargeEm} {
            f := Face{Name: warpFamily, Em: em, Bold: bold}
            m := f.Metrics()

            checkWarpGlyphs(t, m)
            checkWarpCapitalC(t, m.bitmap)
            checkWarpFoot(t, m.bitmap)
            checkWarpSpacing(t, f, sourceWidth)

            f.BoxWidth = em * stretch

            checkWarpSpacing(t, f, sourceWidth * stretch)
        }
    }

    if err := InstallWarpSans(nil); err != nil {
        t.Fatal(err)
    }

    family, data := Default.Metrics().WarpVector()

    if family != "" || data != nil || WarpDisplayFonts() != nil {
        t.Fatal("private display fonts survived deselection")
    }
}

// checkWarpCapitalC checks that both tips stop at the same depth. The
// shoulder should round past the final pixel at the right edge without
// adding an entire extra row or closing the opening like a capital O.
func checkWarpCapitalC(t *testing.T, s *strike) {
    t.Helper()

    box := s.inkBounds('C')
    edge := box.Max.X * warpUnits
    top := (int(s.Fields[warpAscent]) - box.Min.Y) * warpUnits
    bottom := top - box.Dy() * warpUnits
    depth := 0

    for y := box.Min.Y; y < box.Min.Y + box.Dy() / 2; y++ {
        if s.Rows['C'][y] & (firstDot >> (box.Max.X - 1)) != 0 {
            depth = (y - box.Min.Y + 1) * warpUnits
        }
    }

    paths, fitted := s.fittedContours('C')
    upper, lower := bottom, top

    for _, path := range paths {
        for _, point := range path {
            if !point.control && point.X == edge {
                upper = max(upper, point.Y)
                lower = min(lower, point.Y)
            }
        }
    }

    if !fitted || upper <= lower || top - upper != lower - bottom ||
        top - upper <= depth || top - upper >= depth + warpUnits {
        t.Fatalf(
            "capital C tip depths %d and %d, expected a partial turn past %d font units",
            top - upper,
            lower - bottom,
            depth,
        )
    }
}

// checkWarpFoot verifies that a projecting terminal stays at the baseline.
// A full-height stem in its column would close the gap to the next letter.
func checkWarpFoot(t *testing.T, s *strike) {
    t.Helper()

    const (
        stemEdge = 6 * warpUnits // Exclusive right edge of the synthetic upright.
        footEdge = stemEdge + warpUnits
        footRows = 2 // Allow the last row and its rounded approach.
    )

    paths, ok := s.fittedContours('a')
    bottom := s.inkBounds('a').Max.Y
    limit := (int(s.Fields[warpAscent]) - bottom + footRows) * warpUnits
    found := false

    for _, path := range paths {
        for _, point := range path {
            if point.X > stemEdge && point.Y > limit {
                t.Fatalf("lowercase a widened its upright to the terminal at %v", point)
            }

            found = found || point.X == footEdge
        }
    }

    if !ok || !found {
        t.Fatal("lowercase a lost its projecting terminal")
    }
}

// checkWarpSpacing exercises pairs around a lowercase a, including its
// accented form, a following glyph without a bearing and fractional DPI.
func checkWarpSpacing(t *testing.T, f Face, sourceWidth int) {
    t.Helper()

    const (
        scaleDPI = 144 // At 150 percent each successive cell alternates phase.
        ink      = 0x102030
    )

    m := f.Metrics()
    pairs := m.positioning
    accented, _ := charmap.CodePage850.EncodeRune('ä')

    if pairs['a']['t'] >= 0 || pairs['a']['v'] <= 0 || pairs['T']['a'] <= pairs['W']['a'] ||
        pairs['W']['a'] <= 0 || pairs['T'][accented] != pairs['T']['a'] ||
        pairs['a']['a'] != 0 || pairs['a']['y'] != 0 {
        t.Fatal("invalid pair direction, accent handling or bearing guard")
    }

    var p Painter

    sample := p.Draw(f, "Tat", ink, scaleDPI, m.Width("Tat"))
    control := p.Draw(f, " aa", ink, scaleDPI, m.Width(" aa"))
    plain := p.Draw(f, "  t", ink, scaleDPI, m.Width("  t"))
    middle := p.px(sourceWidth)
    last := p.px(2 * sourceWidth)
    end := p.px(3 * sourceWidth)

    if sample.Bounds().Dx() != end || m.Width("Tat") != 3 * sourceWidth {
        t.Fatal("kerning moved the next PM cell")
    }

    shifted := false

    for y := range sample.Bounds().Dy() {
        for x := middle; x < last; x++ {
            if sample.RGBAAt(x, y) != control.RGBAAt(x, y) {
                shifted = true
            }
        }

        for x := last; x < end; x++ {
            if sample.RGBAAt(x, y) != plain.RGBAAt(x, y) {
                t.Fatal("pair positioning displaced the following letter")
            }
        }
    }

    if !shifted {
        t.Fatal("the painter ignored the position of a before t")
    }

    //the center of the synthetic lowercase o remains open between two stems
    ring := p.Draw(f, "o", ink, scaleDPI, sourceWidth)
    center := ring.Bounds().Size().Div(2)
    solid := false

    for x := range center.X {
        if ring.RGBAAt(x, center.Y).A > 0 {
            solid = true
        }
    }

    if !solid || ring.RGBAAt(center.X, center.Y).A != 0 {
        t.Fatal("missing stroke or closed counter")
    }
}
