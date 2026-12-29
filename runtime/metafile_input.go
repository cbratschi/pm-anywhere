package pm

import (
    "bytes"
    "encoding/binary"
    "math"

    "pmanywhere/internal/pmfont"
)

// metMapFont and the structured field layouts are defined by Appendix F of
// the OS/2 Warp PM Programming Reference, Volume II. Field and triplet lengths
// include their headers. GDD parameters and orders count only their payload.
const (
    metMapFont    = 0xab8a // Map Coded Font.
    metNameBytes  = 8      // External resource name.
    metIdentifier = 0xd3   // First byte of a PM structured field identifier.
    metIntel32    = 0x05   // Signed little-endian LONG coordinates.
)

// metReader consumes a bounded slice of the original file without borrowing
// guest memory. A failed read never advances into the next field.
type metReader []byte

// field takes the next unsegmented structured field of the required type.
func (r *metReader) field(code uint16) []byte {
    const (
        codeOffset  = wordBytes + 1 // Skip field length and D3.
        flagsOffset = codeOffset + wordBytes
    )

    data := *r

    if len(data) < metHeaderBytes || data[wordBytes] != metIdentifier ||
        binary.BigEndian.Uint16(data[codeOffset:]) != code || data[flagsOffset] != 0 {
        return nil
    }

    length := int(binary.BigEndian.Uint16(data))

    if length < metHeaderBytes || length > metHeaderBytes + metMaxFieldData || length > len(data) {
        return nil
    }

    *r = data[length:]

    return data[metHeaderBytes:length]
}

// parameter consumes a variable-length GDD parameter or graphics order.
func (r *metReader) parameter() (byte, []byte) {
    data := *r

    if len(data) < metOrderPrefix {
        return 0, nil
    }

    length := metOrderPrefix + int(data[1])

    if length > len(data) {
        return 0, nil
    }

    *r = data[length:]

    return data[0], data[metOrderPrefix:length]
}

// triplet consumes a length-prefixed resource parameter, including its type.
func (r *metReader) triplet() []byte {
    const minimum = 2 // Length and identifier.

    data := *r

    if len(data) < minimum || int(data[0]) < minimum || int(data[0]) > len(data) {
        return nil
    }

    *r = data[data[0]:]

    return data[:data[0]]
}

// metPicture holds the validated resources and segment stream for a single
// Intel32 graphics object. It survives only for the duration of the call.
type metPicture struct {
    description []byte
    units       int
    size        pair
    view        affine
    colors      logicalColors
    fonts       map[int]pmfont.Face
    cell        pair
    stream      []byte
}

// readMetPicture checks the resource hierarchy before any drawing can occur.
// GAD boundaries can split an order, a POINTL or even a segment header.
func readMetPicture(data []byte) (*metPicture, bool) {
    const (
        documentPrefix = metNameBytes + 2 // Architecture and security.
        commentID      = 0x65
    )

    r := metReader(data)
    document := r.field(metBeginDocument)

    if len(document) < documentPrefix {
        return nil, false
    }

    header := metReader(document[documentPrefix:])

    //resource-document level 12, PM code page 850, then a comment
    if !bytes.Equal(header.triplet(), []byte{5, 0x18, 3, 0x0c, 0}) ||
        !bytes.Equal(header.triplet(), []byte{6, 1, 3, 0xd4, 3, 0x52}) {
        return nil, false
    }

    comment := header.triplet()

    if comment == nil || comment[1] != commentID || len(header) != 0 {
        return nil, false
    }

    description, _, _ := bytes.Cut(comment[2:], []byte{0})
    pic := &metPicture{description: description, fonts: make(map[int]pmfont.Face)}
    group := r.field(metBeginGroup)
    colors := r.field(metBeginColorTable)

    if len(group) != metNameBytes || len(colors) != metNameBytes ||
        !pic.readColors(r.field(metColorTable)) || !bytes.Equal(r.field(metEndColorTable), colors) {
        return nil, false
    }

    name := r.field(metBeginGraphics)

    if len(name) != metNameBytes {
        return nil, false
    }

    if env := r.field(metBeginEnvironment); env != nil {
        //MCA references the preceding color table's external name
        mapping := append([]byte{0, 14, 12, 2, 0x84, 0}, colors...)

        if !bytes.Equal(env, name) || !bytes.Equal(r.field(metMapColorTable), mapping) {
            return nil, false
        }

        for font := r.field(metMapFont); font != nil; font = r.field(metMapFont) {
            if !pic.readFont(font) {
                return nil, false
            }
        }

        if !bytes.Equal(r.field(metEndEnvironment), name) {
            return nil, false
        }
    }

    if !pic.readDescriptor(r.field(metDescriptor)) {
        return nil, false
    }

    for field := r.field(metGraphicsData); field != nil; field = r.field(metGraphicsData) {
        if len(field) == 0 || len(field) > maxMetafileOrders + metSegmentHeader - len(pic.stream) {
            return nil, false
        }

        pic.stream = append(pic.stream, field...)
    }

    if !bytes.Equal(r.field(metEndGraphics), name) || !bytes.Equal(r.field(metEndGroup), group) ||
        !bytes.Equal(r.field(metEndDocument), document[:metNameBytes]) || len(r) != 0 {
        return nil, false
    }

    return pic, true
}

// readColors decodes a single RGB bit generator or bounded lists of indexed
// colors. Sparse tables inherit the virtual display's default entries.
func (pic *metPicture) readColors(data []byte) bool {
    const (
        resetFlag       = 0x40
        headerBytes     = 3 // Flags, reserved byte and table ID.
        listType        = 1
        generatorType   = 2
        elementHeader   = 10 // Through the three component widths.
        indexOffset     = 4  // Three-byte big-endian starting index.
        componentOffset = 7
        firstColor      = elementHeader + 1 // Skip the size of each color.
        rgbFormat       = 1
    )

    if len(data) <= headerBytes || data[0] &^ resetFlag != 0 || data[1] != 0 || data[2] != 0 {
        return false
    }

    r := metReader(data[headerBytes:])
    table := logicalColors{format: indexedRGB}

    for len(r) > 0 {
        list := r.triplet()

        if len(list) < elementHeader || list[2] != 0 || list[3] != rgbFormat ||
            !bytes.Equal(list[componentOffset:elementHeader], []byte{byteBits, byteBits, byteBits}) {
            return false
        }

        start := int(binary.BigEndian.Uint32(list[indexOffset - 1:]) & rgbMask)

        if list[1] == generatorType {
            if len(list) != elementHeader || start != 0 || len(r) != 0 || table.entries != nil {
                return false
            }

            pic.colors = logicalColors{format: directRGB}

            return true
        }

        remaining := len(list) - firstColor

        if list[1] != listType || remaining <= 0 || list[elementHeader] != dwordBytes ||
            remaining % dwordBytes != 0 || start > maxLogicalColors - remaining / dwordBytes {
            return false
        }

        if table.entries == nil {
            table.entries = append([]int(nil), pmPalette[:]...)
        }

        for values := list[firstColor:]; len(values) > 0; values = values[dwordBytes:] {
            for len(table.entries) <= start {
                table.entries = append(table.entries, unloadedColor)
            }

            table.entries[start] = int(binary.BigEndian.Uint32(values) & rgbMask)

            start++
        }
    }

    pic.colors = table

    return true
}

// readFont maps an MCF local identifier to a logical font. Ignore bytes after
// the first NUL in the fixed-width face name, including legacy padding.
func (pic *metPicture) readFont(data []byte) bool {
    const (
        externalName = 0x02
        faceName     = 0x08
        localID      = 0x24
        codedFont    = 0x05
        attributes   = 0x1f
        fontGCID     = 0x20
        nameOffset   = 4
        faceBytes    = 32
        localBytes   = 4
        resourceSize = nameOffset + metNameBytes
        fontRef      = 0x84
        noID         = -1
    )

    if len(data) < wordBytes || int(binary.BigEndian.Uint16(data)) != len(data) {
        return false
    }

    r := metReader(data[wordBytes:])
    id, name := noID, ""

    for len(r) > 0 {
        field := r.triplet()

        if field == nil {
            return false
        }

        switch field[1] {
            case localID:
                if len(field) != localBytes || field[2] != codedFont || id != noID {
                    return false
                }

                id = int(field[3])

            case externalName:
                if len(field) == resourceSize && field[2] == fontRef {
                    continue
                }

                if len(field) != nameOffset + faceBytes || field[2] != faceName {
                    return false
                }

                face, _, _ := bytes.Cut(field[nameOffset:], []byte{0})
                name = decode(face)

            case attributes, fontGCID:
                //the selected logical face supplies metrics in the virtual display
                continue

            default:
                return false
        }
    }

    if id == noID || id > maxSetID {
        return false
    }

    if name != "" {
        pic.fonts[id] = logicalFace(name, pmfont.Default.Size())
    }

    return true
}

// readDescriptor recognizes the mandatory two-dimensional GDD parameters
// and the optional character and marker box defaults in the Intel32 format.
func (pic *metPicture) readDescriptor(data []byte) bool {
    const (
        subset          = 0xf7
        frame           = 0xf6
        defaults        = 0x21
        descriptorBytes = 4 + 9 * dwordBytes // Flags, resolution and six bounds.
        resolutionAt    = 4
        boundsAt        = resolutionAt + 3 * dwordBytes
        transformHeader = 4
        transformBytes  = transformHeader + 3 * pointBytes // Two FIXED pairs and a translation.
        charDefaults    = 2
        markerDefaults  = 3
        boxMask         = 0x4000
        specified       = 0x8f
    )

    r := metReader(data)
    op, payload := r.parameter()

    if op != subset || !bytes.Equal(payload, []byte{0xb0, 0, 0, 0x23, 1, 1, metIntel32}) {
        return false
    }

    op, payload = r.parameter()

    if op != frame || len(payload) != descriptorBytes || payload[1] != 0 || payload[2] != metIntel32 {
        return false
    }

    pic.units = metUnits(payload[0], payload[3], pointPair(payload[resolutionAt:]))

    if pic.units == pageDefault {
        return false
    }

    for i := range pic.size {
        edge := pointPair(payload[boundsAt + i * pointBytes:])
        span := int64(edge[1]) - int64(edge[0])

        if span <= 0 || span > math.MaxInt32 || float64(span) * unitPixels(pic.units) > math.MaxInt32 {
            return false
        }

        pic.size[i] = int(span)
    }

    op, payload = r.parameter()

    if op != defaults || !bytes.Equal(payload, []byte{8, 0xe0, 0, specified, 0, metIntel32, metIntel32}) {
        return false
    }

    op, payload = r.parameter()

    if op != defaults || len(payload) != transformBytes ||
        !bytes.Equal(payload[:transformHeader], []byte{7, 0xcc, 0x0c, specified}) {
        return false
    }

    first := pointPair(payload[transformHeader:])
    second := pointPair(payload[transformHeader + pointBytes:])
    delta := pointPair(payload[transformHeader + 2 * pointBytes:])
    pic.view = affine{
        xx: fixedValue(first[0]),
        xy: fixedValue(first[1]),
        yx: fixedValue(second[0]),
        yy: fixedValue(second[1]),
        dx: float64(delta[0]),
        dy: float64(delta[1]),
    }

    for len(r) > 0 {
        op, payload = r.parameter()

        if op != defaults || len(payload) < transformHeader ||
            binary.BigEndian.Uint16(payload[1:]) != boxMask || payload[3] != specified {
            return false
        }

        switch payload[0] {
            case charDefaults:
                if len(payload) != transformHeader + pointBytes + 2 * wordBytes {
                    return false
                }

                pic.cell = pointPair(payload[transformHeader:])

            case markerDefaults:
                if len(payload) != transformHeader + pointBytes {
                    return false
                }

            default:
                return false
        }
    }

    return true
}

// metUnits maps GDD dimensions and units per ten inches or decimeter to a
// PM page unit. Unknown physical resolutions are not silently treated as pels.
func metUnits(flags, measure byte, resolution pair) int {
    const (
        arbitrary        = 0
        absolute         = 0x40
        pels             = 0x20
        tenInches        = 0
        decimeter        = 1
        lowEnglishUnits  = 1000
        highEnglishUnits = 10000
        twipUnits        = 14400
        lowMetricUnits   = 1000
        highMetricUnits  = 10000
    )

    switch flags {
        case arbitrary:
            return pageArbitrary

        case absolute | pels:
            return pagePixels

        case absolute:
            if resolution[0] != resolution[1] {
                return pageDefault
            }

            switch measure {
                case tenInches:
                    switch resolution[0] {
                        case lowEnglishUnits:
                            return pageLowEnglish

                        case highEnglishUnits:
                            return pageHighEnglish

                        case twipUnits:
                            return pageTwips
                    }

                case decimeter:
                    switch resolution[0] {
                        case lowMetricUnits:
                            return pageLowMetric

                        case highMetricUnits:
                            return pageHighMetric
                    }
            }
    }

    return pageDefault
}
