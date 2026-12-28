package pmfont

import (
    "fmt"

    "golang.org/x/image/font/sfnt"
)

// warpEm and the related field indices identify FOCA metrics in PMAFONT1.
// Logical metrics and contours share the same resolution, weight and baseline.
const (
    warpEm           = 2
    warpAscent       = 4
    warpDescent      = 5
    warpAverage      = 10
    warpMaximum      = 11
    warpHeight       = 13
    warpWeight       = 17
    warpUnderline    = 41
    warpBold         = 7
    warpSmallEm      = 12 // Nine points at 96 dpi.
    warpLargeEm      = 15 // Nine points at 120 dpi.
    warpStrikes      = 2  // Screen sizes per weight.
    warpFamily       = "WarpSans"
    warpDisplay      = "PM WarpSans" // Private family names avoid collisions with installed fonts.
    warpDisplayLarge = warpDisplay + " Large"
)

// vectorData describes a process-local outline face. It carries no glyph
// data until a user supplies the corresponding original screen resource.
type vectorData struct {
    family string
    data   []byte
    face   *userFace
}

// WarpVector returns a private family name and read-only TrueType data
// for display registration. A non-WarpSans face returns empty values.
func (m *Metrics) WarpVector() (string, []byte) {
    if m.vector == nil {
        return "", nil
    }

    return m.vector.family, m.vector.data
}

// WarpDisplayFonts returns read-only TrueType data for the active private
// display family. The caller must keep registration local to this process.
func WarpDisplayFonts() [][]byte {
    set := active.Load()

    if set == nil || set.warp[0] == nil {
        return nil
    }

    fonts := make([][]byte, 0, len(set.warp))

    for _, metrics := range set.warp {
        fonts = append(fonts, metrics.vector.data)
    }

    return fonts
}

// buildWarpVector traces only the installed FOCA resource. The PM metrics
// and all of the emitted paths refer to the same CP850 character indices.
// It returns a parse error if the generated font cannot be loaded.
func (m *Metrics) buildWarpVector() error {
    family := warpDisplay

    if m.bitmap.Fields[warpEm] == warpLargeEm {
        family = warpDisplayLarge
    }

    pairs := m.bitmap.spacing()
    data := m.bitmap.vectorFont(family, pairs)
    face, err := sfnt.Parse(data)

    if err != nil {
        return fmt.Errorf("WarpSans outline: %w", err)
    }

    m.horizontal = int(m.bitmap.Fields[warpEm])
    m.outline = face
    m.positioning = pairs
    m.vector = &vectorData{
        family: family,
        data:   data,
        face: &userFace{
            family:      warpFamily,
            full:        warpFamily,
            bold:        m.Bold,
            font:        face,
            positioning: pairs,
        },
    }

    for index := range m.glyphs {
        m.glyphs[index] = sfnt.GlyphIndex(index + warpFirstGlyph)
    }

    return nil
}

// vectorFont encodes the private CP850 paths as unhinted TrueType outlines.
// The same bytes feed the portable painter and Core Text. No font file is
// installed or written, and nothing is looked up by a guest-supplied path.
func (s *strike) vectorFont(family string, pairs warpPairs) []byte {
    const emptyOffset = 0 // .notdef has a zero-length glyf record.

    var outlines, locations, advances fontTable
    var geometry warpGeometry

    locations.longs(emptyOffset)
    advances.words(int(s.Fields[warpAverage]) * warpUnits, sfntReserved)

    for code, width := range s.Advances {
        locations.longs(uint32(len(outlines)))

        bearing := outlines.glyph(s.glyphContours(byte(code)), &geometry)

        advances.words(int(width) * warpUnits, bearing)
    }

    locations.longs(uint32(len(outlines)))

    tables := sfntTables{
        "cmap": warpCmap(),
        "glyf": outlines,
        "hmtx": advances,
        "loca": locations,
        "name": warpNames(family, s.Fields[warpWeight] == warpBold),
    }

    s.addVectorMetrics(tables, geometry)

    if len(pairs) > 0 {
        tables["GPOS"] = pairs.positionTable()
    }

    return tables.assemble()
}

// addVectorMetrics fills the fixed-layout OpenType tables for simple
// outlines. There are no composites, variation data or hinting programs.
func (s *strike) addVectorMetrics(tables sfntTables, geometry warpGeometry) {
    const (
        headBaseline       = 1          // Baseline at y=0.
        headBearing        = 2          // Left side bearing equals xMin.
        longOffsets        = 1          // 32-bit entries in loca.
        headBold           = 1          // macStyle bold.
        minPPEM            = 1          // Smallest readable pixel size.
        directionHint      = 2          // Mixed directional glyphs per OpenType head.
        verticalRise       = 1          // Upright caret, zero horizontal run.
        hheaReserved       = 4          // Reserved int16 fields before metricDataFormat.
        glyphZones         = 1          // No twilight zone.
        maxpUnused         = 8          // From maxTwilightPoints through maxComponentDepth.
        postNoNames        = 0x00030000 // PostScript version 3, no glyph names.
        postReserved       = 5          // Proportional pitch plus four unused memory limits.
        underlineThickness = warpUnits  // One source scanline.
        dateLongs          = 4          // Unspecified created and modified LONGDATETIME values.
    )

    em := int(s.Fields[warpEm]) * warpUnits
    ascent := int(s.Fields[warpAscent]) * warpUnits
    descent := int(s.Fields[warpDescent]) * warpUnits
    width := int(s.Fields[warpMaximum]) * warpUnits
    count := len(s.Advances) + warpFirstGlyph
    low, high := geometry.bounds.Min, geometry.bounds.Max
    style := sfntReserved

    if s.Fields[warpWeight] == warpBold {
        style = headBold
    }

    var head, hhea, maxp, post fontTable

    head.longs(sfntVersion, sfntVersion, sfntReserved, sfntHeadMagic)
    head.words(headBaseline | headBearing, em)
    head.longs(make([]uint32, dateLongs)...)
    head.words(low.X, low.Y, high.X, high.Y, style, minPPEM, directionHint, longOffsets, sfntReserved)

    hhea.longs(sfntVersion)
    hhea.words(ascent, -descent, sfntReserved, width, sfntReserved, sfntReserved, high.X)
    hhea.words(verticalRise, sfntReserved, sfntReserved)
    hhea.words(make([]int, hheaReserved)...)
    hhea.words(sfntReserved, count)

    maxp.longs(sfntVersion)
    maxp.words(count, geometry.maxPoints, geometry.maxContours, sfntReserved, sfntReserved, glyphZones)
    maxp.words(make([]int, maxpUnused)...)

    post.longs(postNoNames, sfntReserved)
    post.words(-int(s.Fields[warpUnderline]) * warpUnits, underlineThickness)
    post.longs(make([]uint32, postReserved)...)

    tables["head"] = head
    tables["hhea"] = hhea
    tables["maxp"] = maxp
    tables["post"] = post
    tables["OS/2"] = s.vectorOS2(ascent, descent)
}

// vectorOS2 supplies version zero of the OpenType OS/2 table. Keep the
// private display face restricted to this process and out of documents.
func (s *strike) vectorOS2(ascent, descent int) fontTable {
    const (
        baseVersion         = 0
        regularWeight       = 400
        boldWeight          = 700
        normalWidth         = 5
        restrictedEmbedding = 0x0002
        regularSelection    = 0x0040
        boldSelection       = 0x0020
        designFields        = 11 // Subscript and superscript metrics, strikeout and family class.
        panoseBytes         = 10
        unicodeRanges       = 4      // Unspecified Unicode coverage masks.
        firstCode           = 0      // First BMP code in the CP850 mapping.
        lastCode            = 0x25a0 // BLACK SQUARE, CP850 byte 0xfe.
    )

    weight, selection := regularWeight, regularSelection

    if s.Fields[warpWeight] == warpBold {
        weight, selection = boldWeight, boldSelection
    }

    var table fontTable

    table.words(baseVersion, int(s.Fields[warpAverage]) * warpUnits, weight, normalWidth, restrictedEmbedding)
    table.words(make([]int, designFields)...)

    table = append(table, make([]byte, panoseBytes)...)

    table.longs(make([]uint32, unicodeRanges)...)

    table = append(table, "    "...) // No vendor identifier for a private conversion.

    table.words(selection, firstCode, lastCode, ascent, -descent, sfntReserved, ascent, descent)

    return table
}
