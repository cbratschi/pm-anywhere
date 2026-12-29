package ipf

import "golang.org/x/text/encoding/charmap"

// Keyword identifies a primary term or a subentry and its destination in
// the book's table of contents. Different words can lead to the same topic.
type Keyword struct {
    Text      string
    Topic     int
    Secondary bool
}

// readIndex reads the packed HSP index described by Inside INF, figure 13.
// Missing, malformed and unsupported optional indexes fall back to a
// directory of topic titles. A damaged record must never redirect a link.
func (b *Book) readIndex(encoding *charmap.Charmap) []Keyword {
    const (
        countOffset = 34      // HSP header nindex, a little-endian USHORT.
        indexOffset = 36      // indexstart, an absolute ULONG byte offset.
        sizeOffset  = 40      // indexlen in bytes.
        recordSize  = 5       // Length, level, extension count and a USHORT topic index.
        primary     = 1       // IPFC :i1.
        secondary   = 2       // IPFC :i2.
        noExtension = 0       // Only plain index records have no appended offsets.
        topicOffset = 3       // Zero-based TOC index after the three one-byte fields.
        maxIndex    = 2 << 20 // Limit index text to the dictionary's 2 MiB budget.
    )

    count := int(le.Uint16(b.data[countOffset:]))
    data := region(b.data, offset(b.data, indexOffset), offset(b.data, sizeOffset))

    if count == 0 || len(data) < count * recordSize || len(data) > maxIndex {
        return nil
    }

    entries := make([]Keyword, 0, count)

    for range count {
        if len(data) < recordSize {
            return nil
        }

        size, level, extensions := int(data[0]), data[1], data[2]
        target := int(le.Uint16(data[topicOffset:]))
        term := region(data, recordSize, size)

        if len(term) == 0 || extensions != noExtension || target >= len(b.Topics) ||
            level != primary && (level != secondary || len(entries) == 0) {
            return nil
        }

        text := decode(encoding, term)

        if text == "" {
            return nil
        }

        entries = append(entries, Keyword{
            Text:      text,
            Topic:     target,
            Secondary: level == secondary,
        })
        data = data[recordSize + size:]
    }

    return entries
}
