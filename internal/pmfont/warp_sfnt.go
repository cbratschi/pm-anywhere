package pmfont

import (
    "encoding/binary"
    "image"
    "math/bits"
    "slices"
    "strings"
    "unicode/utf16"

    "golang.org/x/text/encoding/charmap"
)

// sfntWord and sfntLong specify the size of big-endian OpenType fields.
// Tables use four-byte alignment and a checksum adjustment in head.
// The generated TrueType data stays in memory for the selected font's lifetime.
const (
    sfntWord       = 2 // Bytes in a uint16.
    sfntLong       = 2 * sfntWord
    sfntVersion    = 0x00010000 // TrueType outlines.
    sfntSum        = 0xb1b0afba // OpenType whole-font checksum.
    sfntHeadMagic  = 0x5f0f3cf5
    sfntAdjustment = 2 * sfntLong // Two Fixed values precede head.checkSumAdjustment.
    sfntDirectory  = 3 * sfntLong // Offset table before the directory.
    sfntRecord     = 4 * sfntLong // Tag, checksum, offset, length.
    sfntReserved   = 0            // Reserved fields and unused features.
    sfntWindows    = 3            // Microsoft platform.
    sfntUnicode    = 1            // Windows Unicode BMP.
    sfntEnglish    = 0x0409       // US English font names.
    warpFirstGlyph = 1            // Glyph index zero is reserved for .notdef.
)

// fontTable collects one bounded TrueType table or simple glyph record.
type fontTable []byte

// words appends signed or unsigned 16-bit fields in font order.
func (table *fontTable) words(values ...int) {
    for _, value := range values {
        *table = binary.BigEndian.AppendUint16(*table, uint16(value))
    }
}

// longs appends 32-bit offsets, fixed-point fields or signatures.
func (table *fontTable) longs(values ...uint32) {
    for _, value := range values {
        *table = binary.BigEndian.AppendUint32(*table, value)
    }
}

// align pads the current table to a long-word boundary for checksumming.
func (table *fontTable) align() {
    for len(*table) % sfntLong != 0 {
        *table = append(*table, sfntReserved)
    }
}

// sum computes the modulo-2^32 checksum of an aligned table.
func (table fontTable) sum() uint32 {
    var value uint32

    for offset := 0; offset < len(table); offset += sfntLong {
        value += binary.BigEndian.Uint32(table[offset:])
    }

    return value
}

// search writes searchRange, entrySelector and rangeShift for a sorted
// directory or a format 4 character map with the given record size.
func (table *fontTable) search(count, size int) {
    power := bits.Len(uint(count)) - 1
    extent := size << power

    table.words(extent, power, count * size - extent)
}

// sfntTables indexes OpenType tables by their four-character tags.
type sfntTables map[string]fontTable

// assemble emits the required sorted directory. The head checksum in
// the directory is computed before the whole-font adjustment is added.
func (tables sfntTables) assemble() []byte {
    tags := make([]string, 0, len(tables))

    for tag := range tables {
        tags = append(tags, tag)
    }

    slices.Sort(tags)

    var header, body fontTable

    header.longs(sfntVersion)
    header.words(len(tags))
    header.search(len(tags), sfntRecord)

    start := sfntDirectory + len(tags) * sfntRecord
    adjustment := 0

    for _, tag := range tags {
        table := tables[tag]
        length := len(table)
        offset := start + len(body)

        if tag == "head" {
            adjustment = offset + sfntAdjustment
        }

        table.align()

        header = append(header, tag...)

        header.longs(table.sum(), uint32(offset), uint32(length))

        body = append(body, table...)
    }

    data := append(header, body...)

    binary.BigEndian.PutUint32(data[adjustment:], sfntSum - data.sum())

    return data
}

// warpCmap maps each Unicode code point back to its CP850 cell. Separate
// single-code segments avoid a glyph array and preserve the original order.
func warpCmap() fontTable {
    const (
        format       = 4                     // Segment mapping to delta values.
        terminal     = 0xffff                // Mandatory final entry, mapping to .notdef.
        formatHeader = 8 * sfntWord          // Includes reservedPad following endCode.
        segmentBytes = 4 * sfntWord          // endCode, startCode, idDelta, idRangeOffset.
        mapOffset    = 4 * sfntWord + sfntLong // Header and a single encoding record.
        mapCount     = 1
        cpCount      = 256 // One entry per byte.
        deltaOnly    = 0   // No glyphIdArray.
    )

    glyphs := make(map[int]int, cpCount)
    codes := make([]int, 0, cpCount + 1)

    for index := range cpCount {
        code := int(charmap.CodePage850.DecodeByte(byte(index)))
        glyphs[code] = index + warpFirstGlyph
        codes = append(codes, code)
    }

    codes = append(codes, terminal)

    slices.Sort(codes)

    var table fontTable

    table.words(sfntReserved, mapCount, sfntWindows, sfntUnicode)
    table.longs(mapOffset)
    table.words(format, formatHeader + len(codes) * segmentBytes, sfntReserved, len(codes) * sfntWord)
    table.search(len(codes), sfntWord)
    table.words(codes...)
    table.words(sfntReserved)
    table.words(codes...)

    for _, code := range codes {
        table.words(glyphs[code] - code)
    }

    for range codes {
        table.words(deltaOnly)
    }

    return table
}

// warpNames supplies distinct, process-local family names for both strikes.
// Only the original family name is exposed to Presentation Manager.
func warpNames(family string, bold bool) fontTable {
    const (
        nameHeader = 3 * sfntWord // Format, record count, string offset.
        nameRecord = 6 * sfntWord // Platform, encoding, language, ID, length, offset.
        familyID   = 1            // Name IDs in sequence through PostScript name.
    )

    style := "Regular"

    if bold {
        style = "Bold"
    }

    full := family + " " + style
    postScript := strings.ReplaceAll(family, " ", "") + "-" + style
    names := []string{family, style, postScript, full, "Version 1.0", postScript}

    var table, data fontTable

    table.words(sfntReserved, len(names), nameHeader + nameRecord * len(names))

    for i, name := range names {
        encoded := utf16.Encode([]rune(name))

        table.words(sfntWindows, sfntUnicode, sfntEnglish, familyID + i, len(encoded) * sfntWord, len(data))

        for _, unit := range encoded {
            data.words(int(unit))
        }
    }

    return append(table, data...)
}

// warpGeometry records the limits used by head, hhea and maxp. The
// coordinates in bounds are inclusive font extrema, unlike a pixel rectangle.
type warpGeometry struct {
    bounds                 image.Rectangle
    maxPoints, maxContours int
}

// glyph writes a simple outline using full signed deltas. An empty glyph
// consumes no bytes and shares its loca offset with the following record.
// The result is the left side bearing in font units, zero for an empty cell.
func (table *fontTable) glyph(contours [][]outlinePoint, geometry *warpGeometry) int {
    const (
        onCurve        = 1 // ON_CURVE_POINT
        offCurve       = 0 // Quadratic control, full-width deltas.
        noInstructions = 0 // No TrueType bytecode.
    )

    if len(contours) == 0 {
        return 0
    }

    first := contours[0][0].Point
    low, high := first, first
    count := 0

    for _, contour := range contours {
        for _, p := range contour {
            low.X = min(low.X, p.X)
            low.Y = min(low.Y, p.Y)
            high.X = max(high.X, p.X)
            high.Y = max(high.Y, p.Y)
        }

        count += len(contour)
    }

    geometry.bounds = geometry.bounds.Union(image.Rectangle{Min: low, Max: high})
    geometry.maxPoints = max(geometry.maxPoints, count)
    geometry.maxContours = max(geometry.maxContours, len(contours))

    table.words(len(contours), low.X, low.Y, high.X, high.Y)

    index := 0

    for _, contour := range contours {
        index += len(contour)

        table.words(index - 1)
    }

    table.words(noInstructions)

    var x, y fontTable
    var previous image.Point

    for _, contour := range contours {
        for _, p := range contour {
            flag := byte(onCurve)

            if p.control {
                flag = offCurve
            }

            *table = append(*table, flag)

            x.words(p.X - previous.X)
            y.words(p.Y - previous.Y)

            previous = p.Point
        }
    }

    *table = append(*table, x...)
    *table = append(*table, y...)

    table.align()

    return low.X
}
