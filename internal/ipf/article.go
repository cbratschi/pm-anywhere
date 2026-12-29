package ipf

// Span represents one word, line break, automatic panel or inline picture.
// A line break contains one newline, a paragraph break contains two.
type Span struct {
    Text      string
    Space     bool // Insert a space before this word unless it starts a line.
    Indent    int  // Left margin in text columns.
    Bold      bool
    Italic    bool
    Fixed     bool
    Link      int  // Local topic index, or -1 outside a link.
    Automatic bool // IPFC automatic link. The destination supplies the content.
    Split     bool // An automatically opened child panel alongside the main topic.
    Picture   int  // Absolute file offset, or zero for text.
    Centered  bool
}

// decoder retains formatting and pending word spacing across cell boundaries.
type decoder struct {
    book      *Book
    style     Span
    spans     []Span
    automatic bool // IPFC toggles automatic spacing before punctuation.
    pending   bool
    expanded  int // Decoded text bytes.
    consumed  int // Encoded bytes, including skipped escape records.
}

// Article expands a single topic through its local and global dictionaries.
// It rejects malformed references and limits repeated expansion of shared cells.
func (b *Book) Article(index int) ([]Span, error) {
    if index < 0 || index >= len(b.Topics) {
        return nil, errBook
    }

    d := decoder{
        book:      b,
        style:     Span{Link: -1},
        automatic: true,
    }
    cells := b.Topics[index].cells

    for i := 0; i < len(cells); i += 2 {
        number := int(le.Uint16(cells[i:]))

        if !d.cell(offset(b.cells, 4 * number)) {
            return nil, errBook
        }
    }

    return d.spans, nil
}

// cell validates the local dictionary and expands one record. Only local
// topic links and inline images have actions. External commands are ignored.
func (d *decoder) cell(start int) bool {
    header := region(d.book.data, start, 8)

    if header == nil {
        return false
    }

    local := region(d.book.data, offset(header, 1), 2 * int(header[5]))
    text := region(d.book.data, start + 8, int(le.Uint16(header[6:])))

    if local == nil || text == nil || d.consumed + len(text) > 1 << 20 {
        return false
    }

    d.consumed += len(text)

    for len(text) != 0 {
        code := text[0]
        text = text[1:]

        switch code {
            case 0xfa:
                d.write("\n\n")

                d.automatic = !d.style.Fixed
                d.pending = false

            case 0xfb, 0xfe:
                d.write(" ")

                d.pending = false

            case 0xfc:
                d.automatic = !d.automatic

            case 0xfd:
                d.write("\n")

                d.automatic = !d.style.Fixed
                d.pending = false

            case 0xff:
                if len(text) < 2 || text[0] < 2 || int(text[0]) > len(text) {
                    return false
                }

                size := int(text[0])

                if !d.escape(text[1], text[2:size]) {
                    return false
                }

                text = text[size:]

            default:
                entry := int(code) * 2

                if entry >= len(local) {
                    return false
                }

                word := int(le.Uint16(local[entry:]))

                if word >= len(d.book.words) {
                    return false
                }

                d.write(d.book.words[word])

                d.pending = d.automatic
        }

        if d.expanded > 256 << 10 || len(d.spans) > 32768 {
            return false
        }
    }

    return true
}

// write attaches the pending gap to the next token. A spacing toggle
// between two words changes the gap after the second word.
func (d *decoder) write(text string) {
    part := d.style
    part.Space = d.pending
    part.Text = text

    d.spans = append(d.spans, part)
    d.expanded += len(text)
}

// escape handles the display records used by OS/2 help books. Skip unknown
// records by their declared length without interpreting executable payloads.
func (d *decoder) escape(code byte, data []byte) bool {
    switch code {
        case 0x02:
            if len(data) == 0 {
                return false
            }

            d.style.Indent = max(0, int(data[0]) - 1)

        case 0x04:
            if len(data) == 0 {
                return false
            }

            d.style.Italic = data[0] == 1 || data[0] == 4
            d.style.Bold = data[0] == 2 || data[0] == 4 || data[0] == 6

        case 0x05:
            const (
                targetBytes = 2 // Little-endian TOC index.
                flagBytes   = 2 // Optional IPFC link flags before viewport parameters.
                automatic   = 0x40
                split       = 0x80
            )

            if len(data) < targetBytes || int(le.Uint16(data)) >= len(d.book.Topics) {
                return false
            }

            target := int(le.Uint16(data))

            if len(data) >= targetBytes + flagBytes && data[targetBytes] & automatic != 0 {
                d.spans = append(d.spans, Span{
                    Link:      target,
                    Automatic: true,
                    Split:     data[targetBytes] & split != 0,
                })
            } else {
                d.style.Link = target
            }

        case 0x08:
            d.style.Link = -1

        case 0x0b, 0x0c:
            d.style.Fixed = code == 0x0b
            d.automatic = !d.style.Fixed
            d.pending = false

        case 0x0e:
            base := d.book.images

            if len(data) < 5 || base <= 0 || base >= len(d.book.data) {
                return false
            }

            relative := offset(data, 1)

            if relative < 0 || relative >= len(d.book.data) - base {
                return false
            }

            part := d.style
            part.Picture = base + relative
            part.Centered = data[0] & 4 != 0

            d.spans = append(d.spans, part)
            d.pending = false
    }

    return true
}
