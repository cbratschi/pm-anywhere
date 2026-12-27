// Package ipf reads compiled OS/2 Information Presentation Facility books.
// It resolves local topics and images without opening files or running actions.
package ipf

import (
    "encoding/binary"
    "errors"
    "strings"

    "golang.org/x/text/encoding/charmap"
)

// errBook identifies unsupported or inconsistent HSP records.
var errBook = errors.New("invalid or unsupported OS/2 help book")

// le reads the packed little-endian fields in IPF records.
var le = binary.LittleEndian

// Book keeps offsets into the original, immutable virtual file. Open decodes
// the shared vocabulary once. Article expands only the requested topic.
type Book struct {
    Title  string
    Topics []Topic

    data   []byte
    words  []string
    cells  []byte // Four-byte file offsets indexed by a topic's cell numbers.
    panels map[uint16]int
    names  map[string]int
    images int
}

// Topic identifies a table of contents row. Hidden topics remain link targets.
type Topic struct {
    Title  string
    Level  int
    Hidden bool

    cells []byte // Little-endian cell numbers in display order.
}

// region returns a range inside data or nil for an invalid offset or length.
// It avoids adding guest lengths before validating them on 32-bit Wasm.
func region(data []byte, start, size int) []byte {
    if start < 0 || size < 0 || start > len(data) || size > len(data) - start {
        return nil
    }

    return data[start : start + size]
}

// offset reads a file position from an already validated header or table.
func offset(data []byte, pos int) int {
    return int(le.Uint32(data[pos:]))
}

// Open validates a version 2 help file. The caller must keep data immutable
// for the lifetime of the book. The limits bound indexes built from guest bytes.
func Open(data []byte) (*Book, error) {
    const headerSize = 155

    if len(data) < headerSize || len(data) > 16 << 20 ||
        string(data[:3]) != "HSP" || data[6] != 2 {
        return nil, errBook
    }

    size := int(le.Uint16(data[4:]))

    if size < headerSize || size > len(data) {
        return nil, errBook
    }

    encoding := codePage(region(data, offset(data, 83), offset(data, 87)))
    cells := region(data, offset(data, 64), 4 * int(le.Uint16(data[62:])))
    words := region(data, offset(data, 74), offset(data, 68))
    count := int(le.Uint16(data[72:]))

    if len(cells) == 0 || count == 0 || len(words) < count || len(words) > 2 << 20 {
        return nil, errBook
    }

    book := &Book{
        Title:  decode(encoding, data[107:headerSize]),
        data:   data,
        words:  make([]string, count),
        cells:  cells,
        panels: make(map[uint16]int),
        names:  make(map[string]int),
        images: offset(data, 78),
    }

    for i := range book.words {
        if len(words) == 0 || words[0] == 0 || int(words[0]) > len(words) {
            return nil, errBook
        }

        size := int(words[0])
        book.words[i] = decode(encoding, words[1:size])
        words = words[size:]
    }

    if !book.readTopics(encoding) ||
        !book.readResources(22) ||
        !book.readResources(28) {
        return nil, errBook
    }

    return book, nil
}

// codePage uses the IPF NLS country record when present. Older books often
// omit it and use the multilingual DOS character set.
func codePage(nls []byte) *charmap.Charmap {
    if len(nls) >= 12 && le.Uint16(nls) >= 12 && nls[2] == 0 {
        switch le.Uint16(nls[8:]) {
            case 437:
                return charmap.CodePage437

            case 852:
                return charmap.CodePage852

            case 866:
                return charmap.CodePage866

            case 1252:
                return charmap.Windows1252
        }
    }

    return charmap.CodePage850
}

// decode interprets length-delimited OEM text and stops at a padded NUL.
// IPFC uses the original screen glyph at code 7 for bullets.
func decode(encoding *charmap.Charmap, raw []byte) string {
    var text strings.Builder

    text.Grow(len(raw))

    for _, v := range raw {
        switch {
            case v == 0:
                return text.String()

            case v == 7:
                text.WriteRune('•')

            case v < 32:
                text.WriteByte(' ')

            default:
                text.WriteRune(encoding.DecodeByte(v))
        }
    }

    return text.String()
}

// readTopics validates each variable-length contents record against the
// declared contents section before reading its cell references and title.
func (b *Book) readTopics(encoding *charmap.Charmap) bool {
    count := int(le.Uint16(b.data[8:]))
    start := offset(b.data, 10)
    contents := region(b.data, start, offset(b.data, 14))
    index := region(b.data, offset(b.data, 18), count * 4)

    if count == 0 || count > 8192 || index == nil || len(contents) < 3 * count {
        return false
    }

    b.Topics = make([]Topic, count)

    for i := range b.Topics {
        pos := offset(index, 4 * i)

        if pos < start || pos - start >= len(contents) {
            return false
        }

        record := region(contents, pos - start, int(contents[pos - start]))

        if len(record) < 3 || record[1] & 0x20 != 0 {
            return false
        }

        end := 3 + 2 * int(record[2])

        if end > len(record) {
            return false
        }

        for j := 3; j < end; j += 2 {
            if int(le.Uint16(record[j:])) >= len(b.cells) / 4 {
                return false
            }
        }

        b.Topics[i] = Topic{
            Title:  decode(encoding, record[end:]),
            Level:  int(record[1] & 15),
            Hidden: record[1] & 0x40 != 0,
            cells:  record[3:end],
        }
    }

    return true
}

// readResources pairs numeric IDs or dictionary names with topic indexes.
// The corresponding header records begin at offsets 22 and 28.
func (b *Book) readResources(header int) bool {
    count := int(le.Uint16(b.data[header:]))

    if count == 0 {
        return true
    }

    table := region(b.data, offset(b.data, header + 2), count * 4)

    if table == nil {
        return false
    }

    for i := 0; i < count * 2; i += 2 {
        topic := int(le.Uint16(table[2 * count + i:]))

        if topic >= len(b.Topics) {
            return false
        }

        key := le.Uint16(table[i:])

        if header == 22 {
            b.panels[key] = topic

            continue
        }

        if int(key) >= len(b.words) {
            return false
        }

        b.names[strings.ToUpper(b.words[key])] = topic
    }

    return true
}

// Panel resolves the application's numeric help resource to a topic index.
func (b *Book) Panel(id uint16) (int, bool) {
    index, ok := b.panels[id]

    return index, ok
}

// NamedPanel resolves a symbolic help identifier without case distinctions.
func (b *Book) NamedPanel(name string) (int, bool) {
    index, ok := b.names[strings.ToUpper(name)]

    return index, ok
}

// First returns the first listed topic or zero for a fully hidden book.
func (b *Book) First() int {
    for i, topic := range b.Topics {
        if !topic.Hidden {
            return i
        }
    }

    return 0
}
