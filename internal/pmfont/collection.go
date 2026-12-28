package pmfont

import (
    "bytes"
    "encoding/binary"
    "fmt"
    "strings"
    "sync"
    "sync/atomic"

    "golang.org/x/image/font"
    "golang.org/x/image/font/sfnt"
    "golang.org/x/image/math/fixed"
)

// MaxFontBytes limits a complete per-session font selection on both hosts.
const MaxFontBytes = 16 << 20

// maxFaces bounds the number of user-selected faces per session.
const maxFaces = 32

// bundleMagic identifies the serialized font selection format.
const bundleMagic = "PMASET01"

// fontSet is published only after every supplied face has been parsed.
// A guest may request a family name, never a host font path.
type fontSet struct {
    warp  family
    faces []*userFace
}

// active publishes the current font selection after validation.
var active atomic.Pointer[fontSet]

// userFace reuses one parsed font across character boxes and presentation
// spaces. Both family and full face names can appear in an OS/2 FATTRS.
type userFace struct {
    family, full string
    style        string // Font's own subfamily label, including nonstandard weights.
    bold, italic bool
    fixedPitch   bool // True for monospaced faces, including collections without a post flag.
    font         *sfnt.Font
    screen       *Metrics
    positioning  warpPairs // Source-unit offsets for rescaled private screen faces.
    sizes        sync.Map  // [em, horizontal em] -> *Metrics
}

// Install accepts a single font, a bounded set of length-prefixed files or
// the private WarpSans cache. Call only between sessions. Input is retained
// by the outline parser and must remain immutable.
func Install(data []byte) error {
    if data == nil || bytes.HasPrefix(data, []byte(cacheMagic)) {
        return InstallWarpSans(data)
    }

    if len(data) > MaxFontBytes {
        return fmt.Errorf("font selection exceeds 16 MiB")
    }

    set := new(fontSet)

    if bytes.HasPrefix(data, []byte(bundleMagic)) {
        data = data[len(bundleMagic):]

        for len(data) > 0 {
            if len(data) < 4 {
                return fmt.Errorf("truncated font selection")
            }

            n := int(binary.LittleEndian.Uint32(data))
            data = data[4:]

            if n <= 0 || n > len(data) {
                return fmt.Errorf("invalid font size")
            }

            if err := set.add(data[:n:n]); err != nil {
                return err
            }

            data = data[n:]
        }
    } else if err := set.add(data); err != nil {
        return err
    }

    if len(set.faces) == 0 {
        return fmt.Errorf("no supported font faces")
    }

    active.Store(set)

    return nil
}

// add reads sfnt names without relying on the file extension or the host OS.
func (s *fontSet) add(data []byte) error {
    if bytes.HasPrefix(data, []byte("\xfe\xff\xff\xff")) {
        return s.addBitmap(data)
    }

    c, err := sfnt.ParseCollection(data)

    if err != nil {
        return fmt.Errorf("unsupported font, expected TrueType, OpenType or OS/2 bitmap data: %w", err)
    }

    if c.NumFonts() + len(s.faces) > maxFaces {
        return fmt.Errorf("at most %d font faces", maxFaces)
    }

    var buf sfnt.Buffer

    for i := range c.NumFonts() {
        f, err := c.Font(i)

        if err != nil {
            return fmt.Errorf("font face %d: %w", i, err)
        }

        face, err := outlineIdentity(f, &buf)

        if err != nil {
            return err
        }

        s.faces = append(s.faces, face)
    }

    return nil
}

// outlineIdentity decodes the family and style without retaining the reader
// outside the returned face. This also supports on-demand catalog entries.
func outlineIdentity(f *sfnt.Font, buf *sfnt.Buffer) (*userFace, error) {
    const (
        maxFamily = 256           // Limit metadata from a selected file, in UTF-8 bytes.
        maxFull   = 2 * maxFamily // Full names may contain family and style.
    )

    name := func(id sfnt.NameID) string {
        text, _ := f.Name(buf, id)

        return strings.TrimSpace(text)
    }

    family, style := name(sfnt.NameIDFamily), name(sfnt.NameIDSubfamily)

    if family == "" {
        family = name(sfnt.NameIDTypographicFamily)
    }

    full := name(sfnt.NameIDFull)

    if family == "" {
        family = full
    }

    if family == "" || len(family) > maxFamily || len(style) > maxFamily ||
        len(full) > maxFull || f.UnitsPerEm() == 0 {
        return nil, fmt.Errorf("invalid font identity or em size")
    }

    if full == "" {
        full = family
    }

    traits := strings.ToLower(style)
    face := &userFace{
        style:      style,
        family:     family,
        full:       full,
        font:       f,
        fixedPitch: isMonospaced(f, buf),
        bold:       strings.Contains(traits, "bold") || strings.Contains(traits, "black"),
        italic:     strings.Contains(traits, "italic") || strings.Contains(traits, "oblique"),
    }

    return face, nil
}

// missingGlyph is the OpenType .notdef glyph index.
const missingGlyph sfnt.GlyphIndex = 0

// isMonospaced also recognizes system fonts such as macOS Courier that do
// not set isFixedPitch. Compare unhinted advances of contrasting glyphs so
// rounding at small point sizes cannot make proportional faces look fixed.
func isMonospaced(face *sfnt.Font, buf *sfnt.Buffer) bool {
    const sample = "iW.09" // Narrow and wide letters, punctuation and digits.

    if post := face.PostTable(); post != nil && post.IsFixedPitch {
        return true
    }

    em := fixed.I(int(face.UnitsPerEm()))

    var width fixed.Int26_6

    for i, letter := range sample {
        glyph, err := face.GlyphIndex(buf, letter)

        if err != nil || glyph == missingGlyph {
            return false
        }

        advance, err := face.GlyphAdvance(buf, glyph, em, font.HintingNone)

        if err != nil || advance <= 0 || i > 0 && advance != width {
            return false
        }

        width = advance
    }

    return true
}

// match maps the PM default to the first selected family. For named
// requests prefer the requested weight and slant within that family.
func (s *fontSet) match(f Face, warp bool) *userFace {
    if len(s.faces) == 0 {
        return nil
    }

    name := f.Name

    if warp {
        name = s.faces[0].family
    }

    bold, italic := f.Bold || strings.EqualFold(f.Name, "WarpSans Bold"), f.Italic

    if len(name) >= 5 && strings.EqualFold(name[len(name) - 5:], " bold") {
        bold = true
        name = name[:len(name) - 5]
    }

    var best *userFace

    score := -1

    for _, candidate := range s.faces {
        family := strings.EqualFold(name, candidate.family)

        if !family && !strings.EqualFold(name, candidate.full) {
            continue
        }

        points := 0

        if !family {
            points += 4
        }

        if candidate.bold == bold {
            points += 2
        }

        if candidate.italic == italic {
            points++
        }

        if points > score {
            best, score = candidate, points
        }
    }

    return best
}

// metrics derives logical ascent, descent and underline placement from the
// chosen font. Bound dimensions before allocating masks for unusual fonts.
func (u *userFace) metrics(f Face) *Metrics {
    if u.screen != nil {
        return u.screen
    }

    em, width := f.Size(), f.Width()
    key := [2]int{em, width}

    if cached, ok := u.sizes.Load(key); ok {
        return cached.(*Metrics)
    }

    fm, _ := u.font.Metrics(nil, fixed.I(em), font.HintingFull)
    m := &Metrics{
        Source:      u.full,
        positioning: u.positioning,
        Fixed:       u.fixedPitch,
        Ascent:      min(2 * em, max(1, fm.Ascent.Ceil())),
        Descent:     min(em, max(1, fm.Descent.Ceil())),
        Bold:        u.bold,
        Italic:      u.italic,
    }

    m.XHeight = min(m.Ascent, max(1, fm.XHeight.Round()))
    m.CapHeight = min(m.Ascent, max(1, fm.CapHeight.Round()))

    if post := u.font.PostTable(); post != nil {
        units := int(u.font.UnitsPerEm())
        m.underline = min(m.Descent, max(1, (-int(post.UnderlinePosition) * em + units / 2) / units))
        m.thickness = min(m.Descent, max(1, (int(post.UnderlineThickness) * em + units / 2) / units))
    }

    m.measureFace(u.font, width)

    actual, _ := u.sizes.LoadOrStore(key, m)

    return actual.(*Metrics)
}
