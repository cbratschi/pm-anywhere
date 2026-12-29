package pm

import (
    "encoding/binary"
    "math"

    "pmanywhere/internal/pmfont"
)

// metSegmentHeader is the size of a Begin Segment parameter including its
// two-byte introducer. The length halves enclose a reserved DWORD.
const (
    metSegmentHeader = 16
    metBeginSegment  = 0x70
    metSegmentLow    = 8
    metSegmentHigh   = 14
    metInvisible     = 0x80 // First attribute byte.
    metDetectable    = 0x20
    metUnchained     = 0x80 // Second attribute byte.
)

// metOrders translates PMORD.H primitives to the same immutable drawing
// orders as live GPI output. The budget covers the entire imported picture.
type metOrders struct {
    h          int
    model      affine
    projection affine // World to device transform used for the playback budget.
    recording  bool   // Only record orders the output encoder can reproduce.
    pels       int    // Estimated work for filled areas and lines.
    fonts      map[int]pmfont.Face
    cell       pair
    direct     bool
    segments   []*graphicSegment
    budget     pictureBudget
}

// metPen holds the current state within one segment. A new root always starts
// at the origin with default attributes and a unit circle.
type metPen struct {
    *metOrders
    segment *graphicSegment
    style   orderStyle
    at      pair
    axes    affine
    face    pmfont.Face
    tag     int
    area    int // A DRO_* fill mode until the end of a full-arc area.
    element bool
    filled  bool
}

// segmentsFrom validates the complete segment stream before the PS changes.
// A legacy short stream may leave a constant nonzero value in the high
// word, even on empty root delimiters. Accept that layout only when both
// empty delimiters agree and all intervening lengths end on exact boundaries.
func (out *metOrders) segmentsFrom(data []byte) bool {
    const (
        idOffset = metOrderPrefix
        flagsAt  = idOffset + dwordBytes
    )

    legacy := uint16(0)

    if len(data) >= 2 * metSegmentHeader && len(data) <= wordMask {
        first, last := data[:metSegmentHeader], data[len(data) - metSegmentHeader:]

        if metEmptyRoot(first) && metEmptyRoot(last) &&
            binary.BigEndian.Uint16(first[metSegmentHigh:]) == binary.BigEndian.Uint16(last[metSegmentHigh:]) {
            legacy = binary.BigEndian.Uint16(first[metSegmentHigh:])
        }
    }

    for len(data) > 0 {
        if len(data) < metSegmentHeader || data[0] != metBeginSegment ||
            data[1] != metSegmentHeader - metOrderPrefix || out.budget.orders >= maxPictureOrders {
            return false
        }

        id := int32(binary.BigEndian.Uint32(data[idOffset:]))
        flags, flags2 := data[flagsAt], data[flagsAt + 1]
        length := uint32(binary.BigEndian.Uint16(data[metSegmentLow:]))
        high := binary.BigEndian.Uint16(data[metSegmentHigh:])

        if id < unnamedSegment || flags2 &^ metUnchained != 0 {
            return false
        }

        if legacy != 0 {
            if high != legacy {
                return false
            }
        } else {
            length |= uint32(high) << wordBits
        }

        data = data[metSegmentHeader:]

        if length > uint32(len(data)) {
            return false
        }

        seg := &graphicSegment{id: int(id), flags: segmentDefaults}

        if flags & metInvisible != 0 {
            seg.flags &^= 1 << segmentVisible
        }

        if flags & metDetectable != 0 {
            seg.flags |= 1 << segmentDetectable
        }

        if flags2 & metUnchained != 0 {
            seg.flags &^= 1 << segmentChained
        }

        out.budget.orders++

        pen := metPen{
            metOrders: out,
            segment:   seg,
            style:     orderStyle{model: out.model, fallbackInk: clrBlack, direct: out.direct},
            face:      pmfont.Default,
            axes:      identityTransform,
        }

        if !pen.setCell(out.cell) || !pen.readOrders(data[:length]) {
            return false
        }

        out.segments = append(out.segments, seg)
        data = data[length:]
    }

    return true
}

// metEmptyRoot identifies a zero-length anonymous segment by its low word.
func metEmptyRoot(header []byte) bool {
    return header[0] == metBeginSegment && header[1] == metSegmentHeader - metOrderPrefix &&
        binary.BigEndian.Uint32(header[metOrderPrefix:]) == unnamedSegment &&
        binary.BigEndian.Uint16(header[metSegmentLow:]) == 0
}

// add appends one complete primitive and shares adjacent identical styles.
// Reject oversized pictures before drawing or changing the retained chain.
func (pen *metPen) add(order graphicOrder) bool {
    size, count := order.textSize(), order.charge()

    if count > maxPictureOrders - pen.budget.orders ||
        size > maxPictureText - pen.budget.textBytes || !pen.fits(order) {
        return false
    }

    segment := pen.segment
    order.tag = pen.tag

    if n := len(segment.orders); n > 0 && *segment.orders[n - 1].style == pen.style {
        order.style = segment.orders[n - 1].style
    } else {
        style := pen.style
        order.style = &style
    }

    segment.orders = append(segment.orders, order)
    segment.textBytes += size
    pen.budget.orders += count
    pen.budget.textBytes += size

    return true
}

// fits caps the aggregate drawing work at one maximum-size display. Use
// transformed coordinates and count overdraw so a small stream of large
// overlapping fills cannot monopolize the guest dispatch loop.
func (pen *metPen) fits(order graphicOrder) bool {
    if order.kind == orderText {
        return true
    }

    if pen.recording {
        pattern := pen.style.area.fields[areaPatternField][0]

        return order.kind == orderLine || order.kind == orderBox &&
            pattern != patSymVert && pattern != patSymHoriz &&
            pen.projection.xy == 0 && pen.projection.yx == 0
    }

    points := []pair{order.start, order.end}

    switch order.kind {
        case orderContour:
            points = order.contour

        case orderBox:
            points = append(points, pair{order.start[0], order.end[1]}, pair{order.end[0], order.start[1]})
    }

    low := pair{math.MaxInt32, math.MaxInt32}
    high := pair{math.MinInt32, math.MinInt32}

    for _, point := range points {
        mapped, ok := pen.projection.apply(point)

        if !ok {
            return false
        }

        for axis, value := range mapped {
            low[axis], high[axis] = min(low[axis], value), max(high[axis], value)
        }
    }

    width := min(maxSurfaceAxis, high[0] - low[0] + linePel)
    height := min(maxSurfaceAxis, high[1] - low[1] + linePel)

    if order.kind == orderLine {
        pen.pels += max(width, height)
    } else if order.box == drawOutline {
        pen.pels += 2 * (width + height)
    } else {
        pen.pels += width * height
    }

    return pen.pels <= maxSurfacePixels
}

// PMORD.H one-byte, two-byte and variable-length orders supported by the
// importer in addition to the orders emitted by metafilePage.
const (
    metNop         = 0x00 // GNOP1
    metMix         = 0x0c // GSMX
    metBackMix     = 0x0d // GSBMX
    metLineType    = 0x18 // GSLT
    metPosition    = 0x21 // GSCP
    metAxes        = 0x22 // GSAP
    metPattern     = 0x28 // GSPT
    metCharSet     = 0x38 // GSCS
    metPick        = 0x43 // GSPIK
    metEndElement  = 0x49 // GEEL
    metEndArea     = 0x60 // GEAR
    metBeginArea   = 0x68 // GBAR
    metCurrentBox  = 0x80 // GCBOX
    metCurrentLine = 0x81 // GCLINE
    metCurrentArc  = 0x87 // GCFARC
    metFullArc     = 0xc7 // GFARC
    metElement     = 0xd2 // GBEL
    metLabel       = 0xd3 // GLABL
    metMoveText    = 0xf1 // GCHSTM
)

// readOrders applies the PMORD.H SHORT_ORDER test before reading a length.
// A malformed order or an unsupported bracket invalidates the whole picture.
func (pen *metPen) readOrders(data metReader) bool {
    const (
        shortXOR  = 0x80 // OCODE2_1
        shortMask = 0x88 // OCODE2_2
    )

    for len(data) != 0 {
        op := data[0]

        if op == metNop {
            data = data[1:]

            continue
        }

        if (op ^ shortXOR) & shortMask == shortMask {
            if len(data) < metOrderPrefix || !pen.shortOrder(op, data[1]) {
                return false
            }

            data = data[metOrderPrefix:]

            continue
        }

        op, payload := data.parameter()

        if payload == nil || !pen.longOrder(op, payload, &data) {
            return false
        }
    }

    return !pen.element && pen.area == 0
}

// shortOrder processes PM's one-parameter attributes and area brackets.
func (pen *metPen) shortOrder(op, value byte) bool {
    const (
        patternDefault = 0 // PATSYM_DEFAULT.
        areaBoundary   = 0x40
        areaReserved   = 0x80
        areaWinding    = 0x20
    )

    switch op {
        case metMix:
            return value == defaultMix || value == mixOverpaint

        case metBackMix:
            if value != defaultMix && value != mixOverpaint && value != backLeaveAlone {
                return false
            }

            pen.style.area.fields[backMixField][0] = int(value)
            pen.style.area.mask |= 1 << backMixField

        case metLineType:
            pen.style.lineType = int(value)

        case metPattern:
            if value != patternDefault && value != solidPattern && value != patSymVert && value != patSymHoriz {
                return false
            }

            pen.style.area.fields[areaPatternField][0] = int(value)
            pen.style.area.mask |= 1 << areaPatternField

        case metCharSet:
            face, ok := pen.fonts[int(value)]

            if !ok {
                face = pmfont.Default
            }

            pen.face = face

        case metEndElement:
            if !pen.element || value != 0 {
                return false
            }

            pen.element = false

        case metBeginArea:
            if pen.area != 0 || value &^ (areaBoundary | areaReserved | areaWinding) != 0 {
                return false
            }

            pen.area = drawFill

            if value & areaBoundary != 0 {
                pen.area = drawOutlineFill
            }

        default:
            return false
    }

    return true
}

// longOrder decodes Intel32 parameters only after checking the packed size.
func (pen *metPen) longOrder(op byte, payload []byte, rest *metReader) bool {
    const cellBytes = pointBytes + 2 * wordBytes + 2 // Extents, fractions, flags and reserved.

    if pen.area != 0 && op != metEndArea && op != metCurrentArc && op != metFullArc {
        return false
    }

    switch op {
        case metLabel:
            return len(payload) == dwordBytes

        case metElement:
            if pen.element || len(payload) != dwordBytes {
                return false
            }

            pen.element = true

        case metPick:
            if len(payload) != dwordBytes {
                return false
            }

            pen.tag = int(le.Uint32(payload))

        case metPosition:
            if len(payload) != pointBytes {
                return false
            }

            pen.at = pointPair(payload)

        case metAxes:
            if len(payload) != 2 * pointBytes {
                return false
            }

            pq, rs := pointPair(payload), pointPair(payload[pointBytes:])
            pen.axes = affine{xx: float64(pq[0]), xy: float64(rs[1]), yx: float64(rs[0]), yy: float64(pq[1])}

        case metEndArea:
            if !pen.filled || len(payload) != 0 {
                return false
            }

            pen.area, pen.filled = 0, false

        case metCurrentArc, metFullArc:
            return pen.arc(op, payload)

        case metColor:
            return pen.ink(payload)

        case metLine, metCurrentLine:
            return pen.lines(op, payload)

        case metBox, metCurrentBox:
            return pen.box(op, payload)

        case metCell:
            return len(payload) == cellBytes && pen.setCell(pointPair(payload))

        case metText, metMoveText, metContinueText:
            return pen.text(op, payload, rest)

        default:
            return false
    }

    return true
}

// ink handles the indexed color order and its dedicated Black/White codes.
func (pen *metPen) ink(data []byte) bool {
    const (
        specify = 0    // SICOL_SPECIFY
        special = 0x40 // SICOL_SPECIAL
        initial = 0x80 // SICOL_DEFAULT
        black   = 1    // SICOL_BLACK
        white   = 2    // SICOL_WHITE
        ones    = 4    // SICOL_ONES
        zeros   = 5    // SICOL_ZEROES
    )

    if len(data) != dwordBytes {
        return false
    }

    color := int(le.Uint32(data) >> byteBits)

    switch data[0] {
        case specify:
            pen.style.fallbackInk = color

        case initial:
            pen.style.fallbackInk = clrBlack

        case special:
            switch color {
                case black, zeros:
                    pen.style.fallbackInk = clrBlack

                case white, ones:
                    pen.style.fallbackInk = clrWhite

                default:
                    return false
            }

        default:
            return false
    }

    return true
}

// lines expands a polyline into contiguous primitives, advancing the pen.
func (pen *metPen) lines(op byte, data []byte) bool {
    if len(data) % pointBytes != 0 {
        return false
    }

    if op == metLine && len(data) >= pointBytes {
        pen.at, data = pointPair(data), data[pointBytes:]
    }

    if len(data) == 0 {
        return false
    }

    for len(data) > 0 {
        next := pointPair(data)

        if !pen.add(graphicOrder{kind: orderLine, start: pen.at, end: next}) {
            return false
        }

        pen.at, data = next, data[pointBytes:]
    }

    return true
}

// box accepts rectangular GCBOX and GBOX orders. Rounded corners require
// their own geometry and cannot be represented by a square box.
func (pen *metPen) box(op byte, data []byte) bool {
    const (
        prefix   = 2                     // Flags and reserved byte.
        boxBytes = prefix + 2 * pointBytes // Second corner and axes.
        both     = metBoxFill | metBoxBoundary
    )

    if len(data) < boxBytes || data[1] != 0 {
        return false
    }

    flags := data[0]
    data = data[prefix:]

    if op == metBox {
        pen.at, data = pointPair(data), data[pointBytes:]
    }

    if len(data) != 2 * pointBytes || pointPair(data[pointBytes:]) != (pair{}) {
        return false
    }

    order := graphicOrder{kind: orderBox, start: pen.at, end: pointPair(data)}

    switch flags {
        case metBoxFill:
            order.box = drawFill

        case metBoxBoundary:
            order.box = drawOutline

        case both:
            order.box = drawOutlineFill

        default:
            return false
    }

    pen.at = order.end

    return pen.add(order)
}

// arc imports a full ellipse either as a stroke or as a single-contour area.
func (pen *metPen) arc(op byte, data []byte) bool {
    if op == metFullArc && len(data) >= pointBytes {
        pen.at, data = pointPair(data), data[pointBytes:]
    }

    if len(data) != dwordBytes || pen.filled {
        return false
    }

    axes := pen.axes
    axes.dx, axes.dy = float64(pen.at[0]), float64(pen.at[1])
    radius := fixedValue(int(le.Uint32(data)))
    points, ok := ellipsePoints(axes, radius, 0, 2 * math.Pi)

    if !ok || len(points) == 0 {
        return false
    }

    mode := drawOutline

    if pen.area != 0 {
        mode, pen.filled = pen.area, true
    }

    return pen.add(graphicOrder{kind: orderContour, contour: points, box: mode})
}

// setCell uses the existing PM font metrics for the integer cell extents.
func (pen *metPen) setCell(cell pair) bool {
    if cell[0] < 0 || cell[1] < 0 || cell[0] > maxSurfaceAxis || cell[1] > maxSurfaceAxis {
        return false
    }

    if cell[1] != 0 {
        pen.face.Em = cell[1]
    }

    pen.face.BoxWidth = cell[0]

    return true
}

// text joins adjacent continuation orders before measuring the CP850 text.
// Chunk boundaries must not change glyph positions or line advance.
func (pen *metPen) text(op byte, data []byte, rest *metReader) bool {
    if op != metContinueText {
        if len(data) < pointBytes {
            return false
        }

        pen.at, data = pointPair(data), data[pointBytes:]
    }

    label := append([]byte(nil), data...)

    for len(*rest) > 0 && (*rest)[0] == metContinueText {
        _, chunk := rest.parameter()

        if chunk == nil || len(chunk) > maxGPITextBytes - len(label) {
            return false
        }

        label = append(label, chunk...)
    }

    metrics := pen.face.Metrics()
    run := &TextRun{
        Window: pen.h,
        Y:      -metrics.Descent,
        Text:   decode(label),
        Color:  pen.style.fallbackInk,
        Font:   pen.face,
    }

    if pen.style.direct && run.Color >= 0 {
        run.resolved = run.Color + 1
    }

    if !pen.add(graphicOrder{kind: orderText, start: pen.at, text: run}) {
        return false
    }

    if op == metMoveText {
        pen.at[0] += metrics.Width(run.Text)
    }

    return true
}
