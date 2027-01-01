// Package pmfont measures and paints PM text on a 96 dpi display.
// The same logical advances are used for GPI queries, layout and rasterization.
package pmfont

import (
    "image"
    "image/color"
    "image/draw"
    "strings"
    "sync"
    "unicode/utf8"

    "golang.org/x/image/font"
    "golang.org/x/image/font/gofont/gomono"
    "golang.org/x/image/font/gofont/goregular"
    "golang.org/x/image/font/sfnt"
    "golang.org/x/image/math/fixed"
    "golang.org/x/image/vector"
    "pmanywhere/internal/os2text"
    "pmanywhere/internal/vio"
)

// Face describes one logical character box. The zero value selects the
// default 9 point PM face. Names are guest-visible even for substituted fonts.
type Face struct {
    Name          string
    Em            int
    NominalPoints int `json:"-"` // Original whole-point strike size before rounding to logical pels.
    Mono          bool
    Vertical      bool      // Upright PM baseline rotated a quarter turn counterclockwise.
    Italic        bool      // FATTR_SEL_ITALIC in the selected font.
    Bold          bool      // FATTR_SEL_BOLD or a bold face name.
    BoxWidth      int       // GpiSetCharBox width. Zero requests a square em.
    Shear         int       // Horizontal displacement per 1024 vertical pixels, relative to the baseline.
    Underscore    bool      // FATTR_SEL_UNDERSCORE in the selected logical font.
    selected      *userFace // Exact outline or strike chosen by the standard font dialog.
}

// Default requests 9 point WarpSans on the logical 96 dpi display.
var Default = Face{Name: "WarpSans", Em: 12}

// Caption is the bold counterpart used by the Warp 4 frame.
var Caption = Face{Name: "WarpSans", Em: 12, Bold: true}

// Metrics describes one CP850 size. Pixel advances include trailing spaces.
type Metrics struct {
    Source                             string // Physical family, independent of the name requested by the guest.
    bitmap                             *strike
    vector                             *vectorData // In-memory outlines of the selected FOCA resource.
    positioning                        warpPairs   // Pair offsets in private font units at any character box size.
    outline                            *sfnt.Font
    horizontal                         int
    vertical                           int  // Fallback outline em in pels. Zero uses the requested character height.
    fitAdvance                         bool // High-DPI substitution for a measured bitmap strike.
    underline, thickness               int
    Fixed, Bold, Italic                bool
    XHeight, CapHeight                 int
    Ascent, Descent, MaxWidth, Average int
    widths                             [256]int
    glyphs                             [256]sfnt.GlyphIndex
}

// regular parses the bundled proportional fallback once.
var regular = sync.OnceValue(func() *sfnt.Font { return parse(goregular.TTF) })

// mono parses the bundled fixed-width fallback once.
var mono = sync.OnceValue(func() *sfnt.Font { return parse(gomono.TTF) })

// The two Workplace entries match the order of the embedded fonts.
const (
    proportionalFace = iota
    monoFace
    workplaceRegular
    workplaceBold
)

// tables caches metrics by face, vertical size and horizontal size in logical pixels.
var tables [4][49][49]struct {
    once    sync.Once
    metrics *Metrics
}

// parse accepts only the compiled-in fonts, never guest data.
func parse(data []byte) *sfnt.Font {
    f, err := sfnt.Parse(data)

    if err != nil {
        panic(err)
    }

    return f
}

// resolve selects an outline family and tells the caller if this request
// can use a private WarpSans strike. An explicit Workplace Sans request
// always selects the bundled family.
func (f Face) resolve() (index int, warp bool) {
    if f.Mono {
        return monoFace, false
    }

    bold := f.Bold

    switch {
        case strings.EqualFold(f.Name, "WarpSans Bold"):
            bold, warp = true, true

        case f.Name == "", strings.EqualFold(f.Name, "WarpSans"):
            warp = true

        case strings.EqualFold(f.Name, "Workplace Sans Bold"):
            bold = true

        case strings.EqualFold(f.Name, "Workplace Sans"):

        default:
            return proportionalFace, false
    }

    if bold {
        return workplaceBold, warp
    }

    return workplaceRegular, warp
}

// font returns the compiled outline font for a logical family.
func (f Face) font() *sfnt.Font {
    switch i, _ := f.resolve(); i {
        case monoFace:
            return mono()

        case proportionalFace:
            return regular()

        default:
            return workplace[i - workplaceRegular].font()
    }
}

// Size bounds guest-supplied dimensions before allocating a glyph cache.
func (f Face) Size() int {
    if f.Em == 0 {
        return Default.Em
    }

    const (
        minimumEm  = 6                  // Smallest readable PM character box, in logical pixels.
        tableEm    = len(tables[0]) - 1 // Logical aliases use the fixed table cache.
        selectedEm = 192                // Up to 144 points at the virtual 96 DPI display.
    )

    if f.selected != nil {
        return min(selectedEm, max(minimumEm, f.Em))
    }

    return min(tableEm, max(minimumEm, f.Em))
}

// Width returns the horizontal dimension of the PM character box.
func (f Face) Width() int {
    if f.BoxWidth == 0 {
        return f.Size()
    }

    return min(48, max(6, f.BoxWidth))
}

// HorizontalEm honors explicit square Helv cells in GPI width queries and
// when drawing their labels. Narrowing small Helvetica status text loses
// strokes at fractional DPI. Other Go Regular substitutions retain the
// historical five-sixths width adjustment, rounded to the nearest pixel.
func (f Face) HorizontalEm() int {
    const (
        substituteWidth = 5
        originalWidth   = 6
    )

    if i, _ := f.resolve(); f.selected != nil || i != proportionalFace ||
        strings.EqualFold(f.Name, "Helv") && f.BoxWidth > 0 && f.BoxWidth == f.Em ||
        strings.EqualFold(f.Name, "Helvetica") && f.Width() < Default.Size() {
        return f.Width()
    }

    return (substituteWidth * f.Width() + originalWidth / 2) / originalWidth
}

// fallbackCell selects the screen cell for a missing family. The small
// Helv strike in the Warp desktop uses a 15-pel line including the gap.
// Preserve the application's requested point size and explicit GPI boxes.
func (f Face) fallbackCell() (height, width int) {
    const (
        smallHelv = 11 // Eight points rounded at 96 logical pels per inch.
        helvCell  = 15 // Line spacing inferred from the original 3.23 Selection Info screenshot.
        lineGap   = 2  // Extra pels used by the built-in outline renderer.
    )

    if f.BoxWidth == 0 && f.Size() == smallHelv && strings.EqualFold(f.Name, "Helv") {
        return helvCell - lineGap, helvCell - lineGap
    }

    return f.Size(), f.HorizontalEm()
}

// ScreenCell returns the character box of the resolved screen strike.
// A logical request keeps its original size for PP_FONTNAMESIZE.
func (f Face) ScreenCell() Face {
    return f.Metrics().screenCell(f)
}

// screenCell supplies the measured box of a substituted screen font to
// both FONTMETRICS and the outline rasterizer.
func (m *Metrics) screenCell(f Face) Face {
    if m.vertical != 0 && m.vertical != f.Size() {
        f.Em = m.vertical
        f.BoxWidth = m.horizontal
    }

    return f
}

// Metrics returns an immutable, lazily built table shared by both hosts.
// A selected physical font retains its exact face across PM match lookups.
func (f Face) Metrics() *Metrics {
    if f.selected != nil {
        return f.selected.metrics(f)
    }

    i, warp := f.resolve()
    em := f.Size()
    useStrikes := i >= workplaceRegular && f.Width() == em && (em == warpSmallEm || em == warpLargeEm)

    if set := active.Load(); set != nil {
        if custom := set.match(f, warp); custom != nil {
            return custom.metrics(f)
        }

        if warp && set.warp[0] != nil {
            index := (i - workplaceRegular) * warpStrikes

            if em >= warpLargeEm {
                index++
            }

            screen := set.warp[index]

            if useStrikes {
                return screen
            }

            return screen.vector.face.metrics(f)
        }
    }

    height, width := f.fallbackCell()
    slot := &tables[i][height][width]

    slot.once.Do(func() {
        m := &Metrics{
            Source: [...]string{"Go Regular", "Go Mono", "Workplace Sans", "Workplace Sans"}[i],
        }

        slot.metrics = m
        m.vertical = height
        m.Descent = (height + 2) / 4
        m.Ascent = height + 2 - m.Descent

        if useStrikes {
            m.Ascent, m.Descent = 12 + (em - 12) / 3, 2 + (em - 12) / 3
            m.bitmap = workplace[i - workplaceRegular].screen(em, m.Ascent)
        }

        m.Bold = i == workplaceBold
        m.Fixed = f.Mono

        m.measureFace(f.font(), width)
    })

    return slot.metrics
}

// measureFace builds the CP850 advance and glyph tables from the same
// face used by Painter. Caller owns the new table until publication.
func (m *Metrics) measureFace(face *sfnt.Font, width int) {
    m.outline, m.horizontal = face, width

    var buf sfnt.Buffer

    horizontal := fixed.I(width)

    for j := range m.widths {
        if m.bitmap != nil {
            m.widths[j] = int(m.bitmap.Advances[j])
        } else {
            id, _ := face.GlyphIndex(&buf, os2text.Page850.DecodeByte(byte(j)))
            inc, _ := face.GlyphAdvance(&buf, id, horizontal, font.HintingFull)
            m.glyphs[j], m.widths[j] = id, min(128, max(1, inc.Round()))
        }

        m.MaxWidth = max(m.MaxWidth, m.widths[j])

        if j >= 32 && j <= 126 {
            m.Average += m.widths[j]
        }
    }

    m.Average = (m.Average + 47) / 95
}

// Height is the baseline spacing and the extent of a bottom-aligned cell.
func (m *Metrics) Height() int {
    return m.Ascent + m.Descent
}

// Underline is the distance below the baseline, in PM pixels.
func (m *Metrics) Underline() int {
    if m.underline > 0 {
        return m.underline
    }

    if m.bitmap != nil && m.bitmap.Fields[41] > 0 {
        return int(m.bitmap.Fields[41])
    }

    if m.bitmap != nil {
        return 2
    }

    return max(1, m.Descent - 1)
}

// UnderlineSize is the stroke thickness in logical pixels.
func (m *Metrics) UnderlineSize() int {
    return max(1, m.thickness)
}

// Measure takes a counted byte string, including any embedded zeroes.
func (m *Metrics) Measure(data []byte) int {
    n := 0

    for _, b := range data {
        n += m.widths[b]
    }

    return n
}

// textCell uses the fast CP850 table when possible. A supplemental glyph
// from the bundled outline keeps the selected font's baseline and cell size.
type textCell struct {
    code       byte
    supplement sfnt.GlyphIndex
    advance    int
}

// cell measures text from additional PM code pages without changing the
// CP850 byte tables used for DOS and existing application fonts. Preserve
// the original cell advance when substituting a PC display symbol.
func (m *Metrics) cell(r rune) textCell {
    const (
        pcRight = 0x10 // CP850 right-pointing triangle, U+25BA.
        pcLeft  = 0x11 // CP850 left-pointing triangle, U+25C4.
    )

    b, ok := os2text.Page850.EncodeRune(r)
    cell := textCell{code: b, advance: m.widths[b]}

    if ok {
        if b != pcRight && b != pcLeft || m.glyphs[b] != missingGlyph ||
            m.bitmap != nil && m.outline == nil {
            return cell
        }

        r, _ = vio.DisplaySymbol(b)
    }

    var buf sfnt.Buffer

    face := regular()
    id, err := face.GlyphIndex(&buf, r)

    if err != nil || id == missingGlyph {
        return cell
    }

    cell.supplement = id

    if ok {
        return cell
    }

    if m.Fixed {
        cell.advance = m.Average

        return cell
    }

    em := m.horizontal

    if em <= 0 {
        em = m.Height()
    }

    if advance, err := face.GlyphAdvance(&buf, id, fixed.I(em), font.HintingFull); err == nil {
        cell.advance = max(1, advance.Round())
    }

    return cell
}

// Width measures the UTF-8 representation exposed to host applications.
func (m *Metrics) Width(text string) int {
    n := 0

    for _, r := range text {
        n += m.cell(r).advance
    }

    return n
}

// Painter caches device-resolution coverage masks for a single host.
// Host DPI changes rasterization only. Positions stay in logical pixels.
type Painter struct {
    dpi      int
    masks    map[glyph]*image.Alpha
    outlines map[*Metrics]*Metrics
}

// glyph distinguishes supplemental outlines that share the CP850 replacement code.
type glyph struct {
    face       *Metrics
    phase      int
    shift      int // Horizontal optical correction in private outline units.
    code       byte
    supplement sfnt.GlyphIndex
}

// logicalDPI is the guest's baseline screen resolution.
const logicalDPI = 96

// px rounds a logical pixel distance to the nearest device pixel at the current DPI.
func (p *Painter) px(n int) int {
    return (n * p.dpi + 48) / 96
}

// mask rasterizes a single cell at the final device density. Rounding the
// baseline once keeps adjacent characters level even at fractional scaling.
func (p *Painter) mask(f Face, m *Metrics, cell textCell, x, shift int) *image.Alpha {
    b := cell.code
    k := glyph{face: m, code: b, shift: shift, supplement: cell.supplement}

    if m.bitmap != nil || m.positioning != nil {
        k.phase = x * p.dpi % logicalDPI
    }

    if a := p.masks[k]; a != nil {
        return a
    }

    if len(p.masks) >= 1024 {
        clear(p.masks)
    }

    if cell.supplement != missingGlyph {
        m = &Metrics{
            outline:    regular(),
            horizontal: f.Width(),
            Ascent:     m.Ascent,
            Descent:    m.Descent,
            fitAdvance: true,
        }
        m.glyphs[b], m.widths[b] = cell.supplement, cell.advance
    }

    if m.bitmap != nil && m.vector == nil {
        // Round at absolute cell boundaries, including fractional DPI.
        x0 := p.px(x)
        a := image.NewAlpha(image.Rect(0, 0, p.px(x + m.widths[b]) - x0, p.px(m.Height())))

        for y := range m.Height() {
            row := m.bitmap.Rows[b][y]

            for col := 0; row != 0; col, row = col + 1, row << 1 {
                if row & 0x8000 != 0 {
                    rect := image.Rect(p.px(x + col) - x0, p.px(y), p.px(x + col + 1) - x0, p.px(y + 1))

                    draw.Draw(a, rect, image.Opaque, image.Point{}, draw.Src)
                }
            }
        }

        p.masks[k] = a

        return a
    }

    const (
        edgePixel  = 1      // Extra coverage at a fractional glyph boundary.
        fixedScale = 1 << 6 // Fractional units per pixel in sfnt's signed 26.6 coordinates.
    )

    width := p.px(m.widths[b]) + edgePixel
    offset := float32(0)

    if m.positioning != nil {
        //GpiSetCharBox can change the width independently of the height
        units := int(m.outline.UnitsPerEm())
        offset = float32(k.phase * units + shift * m.horizontal * p.dpi) / float32(logicalDPI * units)
        width += max(0, int(offset) + edgePixel)
    }

    a := image.NewAlpha(image.Rect(0, 0, width, p.px(m.Height())))

    var buf sfnt.Buffer

    height := m.screenCell(f).Size()

    em := fixed.I(height) * fixed.Int26_6(p.dpi) / logicalDPI
    path, err := m.outline.LoadGlyph(&buf, m.glyphs[b], em, nil)

    if err != nil {
        return a
    }

    xscale := float32(m.horizontal) / float32(height * fixedScale)

    //fit each outline to the guest cell so the next glyph is neither clipped nor displaced
    if m.fitAdvance {
        advance, err := m.outline.GlyphAdvance(&buf, m.glyphs[b], em, font.HintingNone)

        if err == nil && advance > 0 {
            xscale = float32(m.widths[b] * p.dpi) / float32(logicalDPI * advance)
        }
    }

    baseline := float32(p.px(m.Ascent))
    z := vector.NewRasterizer(a.Rect.Dx(), a.Rect.Dy())

    for _, part := range path {
        x, y := offset + float32(part.Args[0].X) * xscale, baseline + float32(part.Args[0].Y) / fixedScale

        switch part.Op {
            case sfnt.SegmentOpMoveTo:
                z.MoveTo(x, y)

            case sfnt.SegmentOpLineTo:
                z.LineTo(x, y)

            case sfnt.SegmentOpQuadTo:
                z.QuadTo(
                    x,
                    y,
                    offset + float32(part.Args[1].X) * xscale,
                    baseline + float32(part.Args[1].Y) / fixedScale,
                )

            case sfnt.SegmentOpCubeTo:
                z.CubeTo(
                    x,
                    y,
                    offset + float32(part.Args[1].X) * xscale,
                    baseline + float32(part.Args[1].Y) / fixedScale,
                    offset + float32(part.Args[2].X) * xscale,
                    baseline + float32(part.Args[2].Y) / fixedScale,
                )
        }
    }

    z.Draw(a, a.Rect, image.Opaque, image.Point{})

    //preserve partial coverage on the edges of scaled screen glyphs
    if m.fitAdvance && p.dpi == logicalDPI {
        for i, alpha := range a.Pix {
            a.Pix[i] = byte(min(255, max(0, (int(alpha) - 40) * 255 / 164)))
        }
    }

    p.masks[k] = a

    return a
}

// scalableFace fits a bundled face's own outlines to its screen advances.
// Private WarpSans and standalone FOCA bitmaps use their own glyphs.
func (p *Painter) scalableFace(f Face, source *Metrics) *Metrics {
    if raster := p.outlines[source]; raster != nil {
        return raster
    }

    if p.outlines == nil {
        p.outlines = make(map[*Metrics]*Metrics)
    }

    if len(p.outlines) >= 16 {
        clear(p.outlines)
    }

    raster := &Metrics{Ascent: source.Ascent, Descent: source.Descent}

    raster.measureFace(source.outline, f.Width())

    raster.widths = source.widths
    raster.fitAdvance = true
    p.outlines[source] = raster

    return raster
}

// Slant converts a signed distance above the baseline into the horizontal
// offset requested by GpiSetCharShear. It preserves the baseline advance.
func (f Face) Slant(height int) int {
    delta := height * f.Shear

    if delta < 0 {
        return (delta - 512) / 1024
    }

    return (delta + 512) / 1024
}

// Overhang reports extra pixels to the left and right of a sheared strip.
// These margins affect the ink bounds but do not move the next character.
func (f Face) Overhang() (int, int) {
    if f.Shear == 0 {
        return 0, 0
    }

    metrics := f.Metrics()
    top, bottom := f.Slant(metrics.Ascent), f.Slant(-metrics.Descent)

    return -min(top, bottom), max(top, bottom)
}

// shearStrip shifts each row of a transparent strip in place. The left
// margin accommodates negative slopes and the descenders of italic text.
func (p *Painter) shearStrip(strip *image.RGBA, f Face, left, baseline int) {
    start := p.px(left)
    base := p.px(baseline)

    for y := range strip.Rect.Dy() {
        shift := min(strip.Rect.Dx(), max(0, start + f.Slant(base - y)))
        row := strip.Pix[y * strip.Stride : (y + 1) * strip.Stride]

        copy(row[4 * shift:], row)
        clear(row[:4 * shift])
    }
}

// MaxStripWidth caps one line of glyphs at the maximum supported logical
// client width, even when a guest supplies a longer unbroken string.
const MaxStripWidth = 8192

// Draw paints a transparent text strip. Clip at the visible logical width
// so an oversized line cannot force an unbounded host allocation.
func (p *Painter) Draw(f Face, text string, ink, dpi, limit int) *image.RGBA {
    dpi = min(384, max(96, dpi))

    if p.dpi != dpi {
        p.dpi = dpi
        p.masks = make(map[glyph]*image.Alpha)
    }

    m := f.Metrics()
    left, right := f.Overhang()
    w := max(1, min(MaxStripWidth, limit, left + m.Width(text) + right))
    out := image.NewRGBA(image.Rect(0, 0, p.px(w), p.px(m.Height())))
    brush := image.NewUniform(color.RGBA{byte(ink >> 16), byte(ink >> 8), byte(ink), 255})
    raster := m

    if m.bitmap != nil && m.outline != nil && m.vector == nil {
        raster = p.scalableFace(f, m)
    }

    x := 0

    for len(text) > 0 && x < w {
        r, size := utf8.DecodeRuneInString(text)
        cell := m.cell(r)
        origin, shift := p.px(x), 0
        text = text[size:]

        if m.positioning != nil && cell.supplement == missingGlyph {
            //the mask carries the fractional part of the original PM position
            origin = x * p.dpi / logicalDPI

            if len(text) > 0 {
                next, _ := utf8.DecodeRuneInString(text)

                if code, ok := os2text.Page850.EncodeRune(next); ok {
                    shift = m.positioning[cell.code][code]
                }
            }
        }

        mask := p.mask(f, raster, cell, x, shift)

        draw.DrawMask(
            out,
            mask.Rect.Add(image.Pt(origin, 0)),
            brush,
            image.Point{},
            mask,
            image.Point{},
            draw.Over,
        )

        x += cell.advance
    }

    if f.Shear != 0 {
        p.shearStrip(out, f, left, m.Ascent)
    }

    if f.Vertical {
        size := out.Bounds().Size()
        rotated := image.NewRGBA(image.Rect(0, 0, size.Y, size.X))

        for y := range size.Y {
            for x := range size.X {
                rotated.SetRGBA(y, size.X - 1 - x, out.RGBAAt(x, y))
            }
        }

        return rotated
    }

    return out
}
