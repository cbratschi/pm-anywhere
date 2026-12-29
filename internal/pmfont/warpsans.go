package pmfont

import (
    "bytes"
    "encoding/binary"
    "fmt"
    "strings"

    "golang.org/x/text/encoding/charmap"
)

// A local cache contains only the metrics and CP850 glyphs needed by PM.
// It is independent of OS/2 DLLs and never belongs in a distributable build.
const cacheMagic = "PMAFONT1"

// strike stores ink in the high bits of each scanline, left to right.
// Only 9 point WarpSans regular and bold at 96/120 dpi are imported.
type strike struct {
    Fields   [46]uint16
    Advances [256]byte
    Rows     [256][16]uint16
}

// family holds two regular strikes followed by the two bold strikes.
type family [4]*Metrics

// CacheSize is the exact on-disk and loopback payload size.
var CacheSize = len(cacheMagic) + 4 * binary.Size(strike{})

// EncodeWarpSans converts FOCA column-major bitmaps into row masks. No
// executable pages, paths, or non-font resources are copied to the cache.
func EncodeWarpSans(resources [4][]byte) ([]byte, error) {
    var data bytes.Buffer

    data.WriteString(cacheMagic)

    for i, raw := range resources {
        s, err := decodeFOCA(raw, i)

        if err != nil {
            return nil, fmt.Errorf("WarpSans resource %d: %w", 300 + i, err)
        }

        if err = binary.Write(&data, binary.LittleEndian, s); err != nil {
            return nil, err
        }
    }

    return data.Bytes(), nil
}

// decodeFOCA accepts only the variable-width, six-byte character records
// used by DSPRES. Offsets in those records start at the font signature.
func decodeFOCA(raw []byte, i int) (*strike, error) {
    word := func(at int) int { return int(binary.LittleEndian.Uint16(raw[at:])) }
    long := func(at int) int { return int(binary.LittleEndian.Uint32(raw[at:])) }
    name := "WarpSans"

    if i < 0 && len(raw) >= 92 {
        name = strings.TrimRight(string(raw[60:92]), "\x00")
    }

    if i >= 2 {
        name += " Bold"
    }

    if len(raw) < 216 + 256 * 6 || len(raw) > 65536 || long(0) != 0xfffffffe || long(4) != 20 ||
        string(raw[8:17]) != "OS/2 FONT" || long(20) != 1 || long(24) != 168 ||
        string(bytes.TrimRight(raw[60:92], "\x00")) != name || long(188) != 2 ||
        long(192) != len(raw) - 216 || word(196) != 0x42 || word(198) != 0x81 || word(200) != 6 ||
        long(len(raw) - 8) != 0xffffffff || long(len(raw) - 4) != 8 {
        return nil, fmt.Errorf("unexpected bitmap format")
    }

    s := new(strike)

    for j := range s.Fields {
        s.Fields[j] = uint16(word(92 + 2 * j))
    }

    h := word(204)

    if h < 1 ||
        h > 16 ||
        (i >= 0 && h != 14 + 2 * (i % 2)) ||
        word(214) != word(100) ||
        word(134) != 0 ||
        word(136) < 255 {
        return nil, fmt.Errorf("unexpected cell geometry")
    }

    for c := range s.Advances {
        off, w := long(216 + 6 * c), word(220 + 6 * c)

        if w < 1 || w > 16 || off < 216 + 256 * 6 || off + h * ((w + 7) / 8) > len(raw) - 8 {
            return nil, fmt.Errorf("invalid glyph %d", c)
        }

        s.Advances[c] = byte(w)

        for y := range h {
            row := uint16(raw[off + y]) << 8

            if w > 8 {
                row |= uint16(raw[off + h + y])
            }

            s.Rows[c][y] = row & (0xffff << (16 - w))
        }
    }

    if i < 0 {
        return s, nil
    }

    return s, s.validate(i)
}

// validate bounds all dimensions and verifies the expected font identity
// before a local cache can influence layout or glyph allocation.
func (s *strike) validate(i int) error {
    a := s.Fields
    hi := uint16(i % 2)

    if a[1] != 850 || a[2] != 12 + 3 * hi || a[4] != 12 + hi || a[5] != 2 + hi || a[13] != 14 + 2 * hi ||
        a[19] != 96 + 24 * hi || a[20] != a[19] || a[25] != 90 || a[17] != uint16(5 + 2 * (i / 2)) ||
        a[10] < 1 || a[11] > 16 || a[10] > a[11] || a[41] > a[5] {
        return fmt.Errorf("invalid WarpSans metrics")
    }

    for _, w := range s.Advances {
        if w < 1 || w > 16 {
            return fmt.Errorf("invalid WarpSans advance")
        }
    }

    return nil
}

// InstallWarpSans selects a private cache for subsequently created windows.
// Decode and trace both sizes and weights before replacing the active family.
// A nil cache selects the independently bundled fallback.
func InstallWarpSans(data []byte) error {
    if data == nil {
        active.Store(nil)

        return nil
    }

    if len(data) != CacheSize || !bytes.HasPrefix(data, []byte(cacheMagic)) {
        return fmt.Errorf("invalid WarpSans cache")
    }

    r := bytes.NewReader(data[len(cacheMagic):])
    fonts := new(family)

    for i := range fonts {
        s := new(strike)

        if err := binary.Read(r, binary.LittleEndian, s); err != nil {
            return err
        }

        if err := s.validate(i); err != nil {
            return err
        }

        a := s.Fields
        m := &Metrics{
            Ascent:   int(a[warpAscent]),
            Descent:  int(a[warpDescent]),
            MaxWidth: int(a[warpMaximum]),
            Average:  int(a[warpAverage]),
            bitmap:   s,
            Source:   warpFamily,
            Bold:     a[warpWeight] == warpBold,
        }

        for j, w := range s.Advances {
            m.widths[j] = int(w)
        }

        if err := m.buildWarpVector(); err != nil {
            return err
        }

        fonts[i] = m
    }

    active.Store(&fontSet{warp: *fonts})

    return nil
}

// Physical returns original OS/2 font fields when a true FOCA strike is
// selected. The caller receives a copy and cannot modify cached metrics.
func (m *Metrics) Physical() ([46]uint16, bool) {
    if m.bitmap != nil && m.bitmap.Fields[1] == 850 {
        return m.bitmap.Fields, true
    }

    return [46]uint16{}, false
}

// addBitmap imports standalone OS/2 CP850 FOCA files with variable-width
// column data. Preserve the native cell size of this non-scalable face.
func (set *fontSet) addBitmap(raw []byte) error {
    if len(set.faces) >= maxFaces {
        return fmt.Errorf("too many font faces")
    }

    s, err := decodeFOCA(raw, -1)

    if err != nil {
        return err
    }

    const (
        familyOffset   = 28 // FOCAMETRICS.szFamilyname follows the font header.
        faceOffset     = 60 // FOCAMETRICS.szFacename.
        registryOffset = 92 // First field after the two fixed names.
    )

    decoder := charmap.CodePage850.NewDecoder()
    family, _ := decoder.String(string(bytes.TrimRight(raw[familyOffset:faceOffset], "\x00")))
    full, _ := decoder.String(string(bytes.TrimRight(raw[faceOffset:registryOffset], "\x00")))

    if family == "" {
        family = full
    }

    if full == "" {
        full = family
    }

    a := s.Fields
    h := int(a[4]) + int(a[5])

    if family == "" ||
        a[1] != 850 ||
        h < 1 ||
        h > 16 ||
        h != int(binary.LittleEndian.Uint16(raw[204:])) ||
        a[11] > 16 ||
        a[10] > a[11] ||
        a[41] > a[5] {
        return fmt.Errorf("unsupported OS/2 bitmap metrics or code page")
    }

    m := &Metrics{
        Source:   full,
        Ascent:   int(a[4]),
        Descent:  int(a[5]),
        MaxWidth: int(a[11]),
        Average:  int(a[10]),
        Bold:     a[17] >= 7,
        Italic:   a[30] & 1 != 0,
        bitmap:   s,
    }

    for j, w := range s.Advances {
        m.widths[j] = int(w)
    }

    set.faces = append(set.faces, &userFace{family: family, full: full, bold: m.Bold, italic: m.Italic, screen: m})

    return nil
}
