package pm

import (
    "bytes"
    "encoding/binary"
    "testing"
)

// metafileStream independently checks IBM's structured field boundaries and
// concatenates GAD data before verifying the two halves of its segment length.
func metafileStream(t *testing.T, data []byte) []byte {
    t.Helper()

    const (
        fieldHeader   = 8    // Structured field introducer.
        typeOffset    = 2    // D3 and two ID bytes after the big-endian length.
        introducer    = 0xd3 // Common class byte of the IBM structured field identifiers.
        maxField      = 32767
        segmentHeader = 16
        lowOffset     = 8 // Segment byte count, excluding the segment header.
        highOffset    = 14
    )

    //BDT, BRG, BCA, CAT, ECA, BGR, BEG, MCT, EEG, GDD, GAD, EGR, ERG, EDT
    fields := []uint16{
        0xa8a8, 0xa8c6, 0xa877, 0xb077, 0xa977, 0xa8bb, 0xa8c7,
        0xab77, 0xa9c7, 0xa6bb, 0xeebb, 0xa9bb, 0xa9c6, 0xa9a8,
    }

    var stream []byte

    for _, field := range fields {
        for {
            if len(data) < fieldHeader || data[typeOffset] != introducer ||
                binary.BigEndian.Uint16(data[typeOffset + 1:]) != field {
                t.Fatalf("missing structured field %#x", field)
            }

            n := int(binary.BigEndian.Uint16(data))

            if n < fieldHeader || n > maxField || n > len(data) {
                t.Fatalf("invalid field length %d", n)
            }

            if field == metGraphicsData {
                stream = append(stream, data[fieldHeader:n]...)
            }

            data = data[n:]

            if field != metGraphicsData || len(data) < fieldHeader ||
                binary.BigEndian.Uint16(data[typeOffset + 1:]) != field {
                break
            }
        }
    }

    if len(data) != 0 || len(stream) < segmentHeader || !bytes.HasPrefix(stream, []byte{0x70, 14}) {
        t.Fatal("missing segment or trailing data after EDT")
    }

    length := int(binary.BigEndian.Uint16(stream[lowOffset:])) |
        int(binary.BigEndian.Uint16(stream[highOffset:])) << wordBits

    if length != len(stream) - segmentHeader {
        t.Fatalf("declared length %d for %d bytes of orders", length, len(stream) - segmentHeader)
    }

    return stream[segmentHeader:]
}

// TestMetafileOutput records immediate GPI commands through both types of
// virtual device. No draw may escape to the visible worker surface.
func TestMetafileOutput(t *testing.T) {
    const (
        point = rasterPage
        label = point + pointBytes
        text  = "Gr\x81ezi" // CP850 encoded text.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    initial := bytes.Clone(m.surface.image.Pix)

    for _, kind := range []int{metafileDevice, metafileNoQuery} {
        dc := callOrdinal(t, m, "PMGPI.610", pmAnchor, kind)

        if dc == deviceError || callOrdinal(t, m, "PMGPI.351", h, dc) != pmTrue {
            t.Fatal("metafile context did not attach")
        }

        m.words(point, 5, 7)
        m.gpiMove(params{h, point})
        m.words(point, 19, 27)
        m.gpiSetColor(params{h, clrRed})
        m.write(label, []byte(text))

        if m.gpiLine(params{h, point}) != pmTrue ||
            m.gpiCharString(params{h, len(text), label}) != len(text) {
            t.Fatal("recording failed")
        }

        m.words(point, 31, 37)

        if m.gpiBox(params{h, drawOutline, point}) != pmTrue ||
            m.gpiAssociate(params{h, nullHandle}) != pmTrue {
            t.Fatal("box output or disassociation failed")
        }

        file := callOrdinal(t, m, "PMGPI.604", dc)
        orders := metafileStream(t, m.services.metafiles[file])

        //GSICOL explicit red (BGR), GLINE and two Intel32 points
        start := []byte{
            0xa6, 4, 0, 0, 0, 0xff,
            0xc1, 16, 5, 0, 0, 0, 7, 0, 0, 0, 19, 0, 0, 0, 27, 0, 0, 0,
        }

        if !bytes.HasPrefix(orders, start) || !bytes.Contains(orders, []byte(text)) ||
            !bytes.Contains(orders, []byte{0xc0, 26, 0x20, 0}) {
            t.Fatalf("incorrect PM graphics orders %x", orders)
        }

        if !bytes.Equal(initial, m.surface.image.Pix) || len(m.Labels) != 0 || len(m.marks[h]) != 0 ||
            callOrdinal(t, m, "PMGPI.604", dc) != deviceError {
            t.Fatal("a metafile operation reached the display or left an open context")
        }
    }
}

// TestMetafileSegments exercises GAD splits inside an order, segment sizes
// requiring a nonzero high word and failure without partial output.
func TestMetafileSegments(t *testing.T) {
    const (
        lines = 3000 // 24 bytes per colored line, crossing both 32 and 64 KiB.
        color = 0x4477bb
    )

    var page metafilePage

    for y := range lines {
        page.line(pair{-5, y}, pair{7, y}, color)
    }

    if !bytes.Equal(metafileStream(t, page.document()), page.orders) {
        t.Fatal("lost an order spanning a field boundary")
    }

    page.add(metText, make([]byte, byteMask + 1))

    if page.document() != nil {
        t.Fatal("an oversized command emitted a partial file")
    }

    m := newAPIMachine(t)
    dc := m.devOpenDC(params{pmAnchor, metafileDevice})
    recording := m.recorders[dc]
    recording.orders = make([]byte, maxMetafileOrders)

    recording.line(pair{}, pair{1, 1}, color)

    if m.devCloseDC(params{dc}) != deviceError || len(m.recorders) != 0 || len(m.services.metafiles) != 0 {
        t.Fatal("overflowing DC left an open device or exposed truncated data")
    }
}
