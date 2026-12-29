package pm

import (
    "encoding/binary"
    "image"
    "math"

    "golang.org/x/text/encoding/charmap"
)

// maxMetafileRecorders bounds concurrent OD_METAFILE contexts. Divide the
// virtual file budget between them so an unclosed DC cannot grow indefinitely.
const (
    maxMetafileRecorders = 8
    maxMetafileOrders    = maxFile / maxMetafileRecorders
)

// PMORD.H graphics orders in the Intel32 representation. All orders here
// have an opcode, an unsigned byte count and the indicated payload.
const (
    metColor        = 0xa6 // OCODE_GSICOL, 24-bit index in a generated RGB table.
    metLine         = 0xc1 // OCODE_GLINE, two absolute POINTLs.
    metBox          = 0xc0 // OCODE_GBOX, flags, reserved, two corners and two axes.
    metBoxFill      = 0x40 // GCBOX_FILL
    metBoxBoundary  = 0x20 // GCBOX_BOUNDARY
    metCell         = 0x33 // OCODE_GSCC, ORDERL_GSCC.
    metText         = 0xc3 // OCODE_GCHST, absolute POINTL and CP850 bytes.
    metContinueText = 0x83 // OCODE_GCCHST, continue at the current position.
    metOrderPrefix  = 2    // Opcode and length.
)

// metafilePage records one device-space picture. Failure is sticky so that
// closing the DC cannot yield a truncated, apparently successful drawing.
type metafilePage struct {
    orders []byte
    bounds image.Rectangle
    failed bool
}

// metafileOutput follows GpiAssociate, including a temporary reassociation
// while replaying an existing segment chain.
func (p *Presentation) metafileOutput(h int) *metafilePage {
    if space := p.spaces[h]; space != nil {
        return p.recorders[space.device]
    }

    return nil
}

// include extends the closed picture frame by a device point. Leave room
// for the exclusive upper edge in the signed LONG picture descriptor.
func (page *metafilePage) include(pt pair) {
    for _, coordinate := range pt {
        if coordinate < math.MinInt32 || coordinate >= math.MaxInt32 {
            page.failed = true

            return
        }
    }

    page.bounds = page.bounds.Union(image.Rect(pt[0], pt[1], pt[0] + 1, pt[1] + 1))
}

// add appends one short-form graphics order or invalidates the page.
func (page *metafilePage) add(op byte, data []byte) {
    if page.failed || len(data) > byteMask || len(page.orders) + metOrderPrefix + len(data) > maxMetafileOrders {
        page.failed = true

        return
    }

    page.orders = append(page.orders, op, byte(len(data)))
    page.orders = append(page.orders, data...)
}

// ink sets a direct RGB color using the bit generator defined in the CAT.
func (page *metafilePage) ink(rgb int) {
    const (
        specify    = 0 // SICOL_SPECIFY, explicit color.
        greenShift = byteBits
        redShift   = 2 * byteBits
    )

    page.add(metColor, []byte{specify, byte(rgb), byte(rgb >> greenShift), byte(rgb >> redShift)})
}

// metPoint appends one Intel32 POINTL to an order parameter list.
func metPoint(data []byte, pt pair) []byte {
    data = le.AppendUint32(data, uint32(pt[0]))

    return le.AppendUint32(data, uint32(pt[1]))
}

// line records a cosmetic line at explicit coordinates.
func (page *metafilePage) line(a, b pair, rgb int) {
    page.include(a)
    page.include(b)
    page.ink(rgb)
    page.add(metLine, metPoint(metPoint(nil, a), b))
}

// box records a square-cornered fill or outline. Issuing each part
// separately preserves independent area and line attributes.
func (page *metafilePage) box(a, b pair, flags byte, rgb int) {
    const reserved = 0 // Second byte of ORDERL_GCBOX.

    data := metPoint(metPoint([]byte{flags, reserved}, a), b)

    page.include(a)
    page.include(b)
    page.ink(rgb)
    page.add(metBox, metPoint(data, pair{}))
}

// text resolves alignment at the source and preserves CP850 labels as
// selectable character strings. Subsequent chunks use the current position.
func (page *metafilePage) text(run TextRun, underline bool) {
    const (
        firstChunk = byteMask - pointBytes
        cellSuffix = 2 * wordBytes + 2 // Fractional extents, default flags and reserved byte.
    )

    if page.failed || run.Text == "" {
        return
    }

    encoded, err := charmap.CodePage850.NewEncoder().Bytes([]byte(run.Text))

    if err != nil {
        page.failed = true

        return
    }

    metrics := run.Font.Metrics()
    margin, _ := run.Font.Overhang()
    x, y := run.Left() + margin, run.Y + metrics.Descent
    cell := metPoint(nil, pair{run.Font.BoxWidth, run.Font.Size()})
    length := min(firstChunk, len(encoded))

    page.include(pair{run.Left(), run.Y})
    page.include(pair{run.Left() + run.Width() - 1, run.Y + metrics.Height() - 1})
    page.ink(run.RGB())
    page.add(metCell, append(cell, make([]byte, cellSuffix)...))
    page.add(metText, append(metPoint(nil, pair{x, y}), encoded[:length]...))

    for rest := encoded[length:]; len(rest) > 0 && !page.failed; {
        n := min(len(rest), byteMask)

        page.add(metContinueText, rest[:n])

        rest = rest[n:]
    }

    if underline {
        base := y - metrics.Underline()

        page.line(pair{x, base}, pair{x + metrics.Width(run.Text), base}, run.RGB())
    }
}

// Structured field codes and fixed parameter lists follow Appendix F of
// the OS/2 Warp PM Programming Reference, Volume II. The outer field lengths
// and segment lengths are big endian. The picture uses little-endian LONGs.
const (
    metBeginDocument    = 0xa8a8
    metBeginGroup       = 0xa8c6
    metBeginColorTable  = 0xa877
    metColorTable       = 0xb077
    metEndColorTable    = 0xa977
    metBeginGraphics    = 0xa8bb
    metBeginEnvironment = 0xa8c7
    metMapColorTable    = 0xab77
    metEndEnvironment   = 0xa9c7
    metDescriptor       = 0xa6bb
    metGraphicsData     = 0xeebb
    metEndGraphics      = 0xa9bb
    metEndGroup         = 0xa9c6
    metEndDocument      = 0xa9a8
    metHeaderBytes      = 8     // Length, D3, identifier, flags and sequence number.
    metMaxFieldData     = 32759 // Maximum GAD payload in the interchange format.
)

// metField appends a complete, unsegmented structured field.
func metField(data []byte, code uint16, payload []byte) []byte {
    const (
        identifier = 0xd3
        flags      = 0 // No padding or segmentation.
        sequence   = 0 // Reserved for segmented fields.
    )

    data = binary.BigEndian.AppendUint16(data, uint16(metHeaderBytes + len(payload)))
    data = append(data, identifier)
    data = binary.BigEndian.AppendUint16(data, code)
    data = append(data, flags)
    data = binary.BigEndian.AppendUint16(data, sequence)

    return append(data, payload...)
}

// descriptor defines a two-dimensional PU_PELS picture in device units.
// The window covers all recorded orders, including offscreen tree branches.
func (page *metafilePage) descriptor() []byte {
    const (
        inchesPerUnit = 10            // UOM = 0, ten inches.
        fixedUnity    = 1 << wordBits // FIXED 1.0 for the identity transform.
        flatAxis      = 0             // Z resolution in a 2D picture.
    )

    dpi := deviceCaps[capFontResolution] * inchesPerUnit
    bounds := page.bounds

    if bounds.Empty() {
        bounds = image.Rect(0, 0, linePel, linePel)
    }

    //GDD parameter catalog: drawing subset, 2D absolute pels, Intel32, ten inches
    data := []byte{0xf7, 7, 0xb0, 0, 0, 0x23, 1, 1, 5, 0xf6, 40, 0x60, 0, 5, 0}
    data = metPoint(data, pair{dpi, dpi})
    data = le.AppendUint32(data, flatAxis)
    data = metPoint(data, pair{bounds.Min.X, bounds.Max.X})
    data = metPoint(data, pair{bounds.Min.Y, bounds.Max.Y})
    data = metPoint(data, pair{})

    //set default parameter format, then M11, M12, M21, M22, M41 and M42
    data = append(data, 0x21, 7, 8, 0xe0, 0, 0x8f, 0, 5, 5, 0x21, 28, 7, 0xcc, 0x0c, 0x8f)
    data = metPoint(data, pair{fixedUnity, 0})
    data = metPoint(data, pair{0, fixedUnity})

    return metPoint(data, pair{})
}

// document wraps the orders in an OS/2 graphics object with an RGB bit
// generator. A failed recording has no document. No fonts are embedded.
func (page *metafilePage) document() []byte {
    const (
        documentName = "00000001"
        groupName    = "00000002"
        colorName    = "00000004"
        pictureName  = "00000007"
    )

    if page.failed {
        return nil
    }

    //BDT interchange triplets for the default PM CP850 character set
    begin := append([]byte(documentName), 0, 0, 5, 0x18, 3, 0x0c, 0, 6, 1, 3, 0xd4, 3, 0x52, 3, 0x65, 0)
    data := metField(nil, metBeginDocument, begin)
    data = metField(data, metBeginGroup, []byte(groupName))
    data = metField(data, metBeginColorTable, []byte(colorName))

    //CAT reset followed by an RGB triple generator with eight bits per channel
    data = metField(data, metColorTable, []byte{0x40, 0, 0, 10, 2, 0, 1, 0, 0, 0, 8, 8, 8})
    data = metField(data, metEndColorTable, []byte(colorName))
    data = metField(data, metBeginGraphics, []byte(pictureName))
    data = metField(data, metBeginEnvironment, []byte(pictureName))

    //MCT maps the preceding color table by its external resource name
    mapping := append([]byte{0, 14, 12, 2, 0x84, 0}, colorName...)
    data = metField(data, metMapColorTable, mapping)
    data = metField(data, metEndEnvironment, []byte(pictureName))
    data = metField(data, metDescriptor, page.descriptor())

    //begin visible chained segment one with a split 32-bit length
    segment := []byte{0x70, 14, 0, 0, 0, 1, 0x70, 0}
    segment = binary.BigEndian.AppendUint16(segment, uint16(len(page.orders)))
    segment = append(segment, make([]byte, dwordBytes)...)
    segment = binary.BigEndian.AppendUint16(segment, uint16(len(page.orders) >> wordBits))
    segment = append(segment, page.orders...)

    for len(segment) > 0 {
        n := min(len(segment), metMaxFieldData)
        data = metField(data, metGraphicsData, segment[:n])
        segment = segment[n:]
    }

    data = metField(data, metEndGraphics, []byte(pictureName))
    data = metField(data, metEndGroup, []byte(groupName))

    return metField(data, metEndDocument, []byte(documentName))
}
