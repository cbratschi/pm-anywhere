package pmfont

import (
    "bytes"
    _ "embed"
    "encoding/binary"
    "sync"

    "golang.org/x/image/font/sfnt"
    "golang.org/x/text/encoding/charmap"
)

// The unmodified fonts carry both scalable outlines and hand-tuned screen
// bitmaps. Keep the original notice with binary redistributions.
//
//go:embed workplace/wpsu.ttf
var normalTTF []byte

//go:embed workplace/wpsub.ttf
var boldTTF []byte

// License includes the author's original documentation and SIL OFL 1.1.
//
//go:embed workplace/wpsu.txt
var License string

// embeddedFace shares a lazy outline parser with the bitmap table reader.
type embeddedFace struct {
    data []byte
    font func() *sfnt.Font
}

// workplace keeps the regular and bold Workplace Sans faces in font index order.
var workplace = [...]embeddedFace{
    {normalTTF, sync.OnceValue(func() *sfnt.Font { return parse(normalTTF) })},
    {boldTTF, sync.OnceValue(func() *sfnt.Font { return parse(boldTTF) })},
}

// WorkplaceSans returns a copy of the bundled font for process-local display
// registration. Never pass guest or privately selected font files to the host.
func WorkplaceSans(bold bool) []byte {
    if bold {
        return bytes.Clone(boldTTF)
    }

    return bytes.Clone(normalTTF)
}

// screen reads only the known EBLC index format 1 and EBDT image format 2
// in the two compiled fonts. No guest or user font enters this decoder.
// A different upstream layout falls back to scalable outlines.
func (f embeddedFace) screen(em, ascent int) *strike {
    be := binary.BigEndian
    word := func(b []byte) int { return int(be.Uint16(b)) }
    long := func(b []byte) int { return int(be.Uint32(b)) }

    var loc, data []byte

    for i := range word(f.data[4:]) {
        e := f.data[12 + 16 * i:]

        switch string(e[:4]) {
            case "EBLC":
                loc = f.data[long(e[8:]):]

            case "EBDT":
                data = f.data[long(e[8:]):]
        }
    }

    if loc == nil || data == nil {
        return nil
    }

    var size []byte

    for i := range long(loc[4:]) {
        r := loc[8 + 48 * i:]

        if int(r[44]) == em && int(r[45]) == em && r[46] == 1 {
            size = r

            break
        }
    }

    if size == nil {
        return nil
    }

    index := loc[long(size):]
    glyph := func(id int) []byte {
        for i := range long(size[8:]) {
            r := index[i * 8:]

            if id < word(r) || id > word(r[2:]) {
                continue
            }

            table := index[long(r[4:]):]

            if word(table) != 1 || word(table[2:]) != 2 {
                return nil
            }

            offsets := table[8 + 4 * (id - word(r)):]
            start := long(table[4:])

            return data[start + long(offsets) : start + long(offsets[4:])]
        }

        return nil
    }

    s := new(strike)

    var buf sfnt.Buffer

    fallback, _ := f.font().GlyphIndex(&buf, '?')

    for c := range s.Advances {
        id, _ := f.font().GlyphIndex(&buf, charmap.CodePage850.DecodeByte(byte(c)))
        g := glyph(int(id))

        if len(g) < 5 {
            g = glyph(int(fallback))
        }

        if len(g) < 5 {
            return nil
        }

        h, w := int(g[0]), int(g[1])
        left, top := int(int8(g[2])), ascent - int(int8(g[3]))
        s.Advances[c] = max(1, g[4])

        for bit := range h * w {
            x, y := left + bit % w, top + bit / w

            if x >= 0 && x < 16 && y >= 0 && y < 16 && g[5 + bit / 8] & (0x80 >> (bit % 8)) != 0 {
                s.Rows[c][y] |= 0x8000 >> x
            }
        }
    }

    return s
}
