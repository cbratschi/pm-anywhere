package pm

import (
    "image"
    "image/color"
    "image/draw"
)

// scanFormat describes an uncompressed OS/2 bitmap transfer buffer.
// A core header has three bytes per palette entry. RGB2 uses a fourth byte.
type scanFormat struct {
    header     int
    width      int
    height     int
    colors     int // Maximum number of entries in the caller's color table.
    depth      int
    stride     int
    entryBytes int
}

// bitmapScanFormat validates a caller's transfer header before computing
// row sizes. A zero cclrUsed requests all entries for an indexed image.
func (m *Machine) bitmapScanFormat(at int) (scanFormat, bool) {
    if at == 0 {
        return scanFormat{}, false
    }

    f := scanFormat{header: m.word(at), entryBytes: 4}

    var layout int

    switch f.header {
        case 12:
            dims := m.word(at + 4)
            f.width, f.height = dims & wordMask, dims >> wordBits
            layout = m.word(at + 8)
            f.entryBytes = 3

        case 16, 40, 64:
            f.width, f.height = m.word(at + 4), m.word(at + 8)
            layout = m.word(at + 12)

            if f.header >= 40 && m.word(at + 16) != 0 {
                return scanFormat{}, false
            }

        default:
            return scanFormat{}, false
    }

    f.depth = layout >> 16

    if layout & wordMask != 1 || f.width < 1 || f.width > maxSurfaceAxis {
        return scanFormat{}, false
    }

    switch f.depth {
        case 1, 4, 8:
            f.colors = 1 << f.depth

            if f.header >= 40 {
                if used := m.word(at + 32); used != 0 {
                    f.colors = min(used, f.colors)
                }
            }

        case 16, 24, 32:

        default:
            return scanFormat{}, false
    }

    f.stride = f.rowBytes()

    return f, true
}

// scanPalette reads RGB triples or RGB2 quads. It supplies the device
// palette for uninitialized bitmaps and pads unused indices with black.
func (m *Machine) scanPalette(f scanFormat, info int) color.Palette {
    if info == 0 {
        table := make(color.Palette, 1 << f.depth)
        colors, _ := scanColors(nil, f.depth)

        for i, rgb := range colors {
            table[i] = rasterColor(rgb)
        }

        return table
    }

    return f.palette(m.read(info + f.header, f.entryBytes * f.colors))
}

// rowBytes rounds a scan line up to the next DWORD boundary.
func (f scanFormat) rowBytes() int {
    return (f.width * f.depth + dwordBits - 1) / dwordBits * dwordBytes
}

// palette expands RGB or RGB2 entries. Unused indices map to opaque black.
func (f scanFormat) palette(entries []byte) color.Palette {
    table := make(color.Palette, 1 << f.depth)

    for i := range table {
        pixel := color.RGBA{A: byteMask}

        if i < f.colors {
            entry := entries[i * f.entryBytes:]
            pixel.R, pixel.G, pixel.B = entry[2], entry[1], entry[0]
        }

        table[i] = pixel
    }

    return table
}

// decodeScans unpacks the bottom row first and skips the padding after
// each line. Indexed pixels retain their original indices for readback.
func (m *Machine) decodeScans(f scanFormat, pixels, info int) image.Image {
    bounds := image.Rect(0, 0, f.width, f.height)

    var data []byte

    if pixels != 0 {
        data = m.read(pixels, f.stride * f.height)
    }

    if f.depth <= bitmapIndexed {
        return f.indexedScans(data, m.scanPalette(f, info))
    }

    dst := image.NewRGBA(bounds)

    if data == nil {
        draw.Draw(dst, bounds, image.Black, image.Point{}, draw.Src)

        return dst
    }

    for i := range f.height {
        row := data[i * f.stride:]
        out := dst.Pix[(f.height - 1 - i) * dst.Stride:]

        for x := range f.width {
            at := x * (f.depth / 8)
            pixel := out[x * 4 : x * 4 + 4]

            if f.depth == 16 {
                value := le.Uint16(row[at:])
                pixel[0] = expandFive(value >> 10)
                pixel[1] = expandFive(value >> 5)
                pixel[2] = expandFive(value)
            } else {
                pixel[0], pixel[1], pixel[2] = row[at + 2], row[at + 1], row[at]
            }

            pixel[3] = 255
        }
    }

    return dst
}

// indexedScans reads bottom-up, DWORD-aligned indexed rows from a bitmap
// resource or a GPI transfer. A nil buffer initializes every index to zero.
func (f scanFormat) indexedScans(data []byte, palette color.Palette) *image.Paletted {
    dst := image.NewPaletted(image.Rect(0, 0, f.width, f.height), palette)

    if data == nil {
        return dst
    }

    for i := range f.height {
        row := data[i * f.stride:]
        out := dst.Pix[(f.height - 1 - i) * dst.Stride:]

        if f.depth == bitmapIndexed {
            copy(out[:f.width], row)

            continue
        }

        for x := range f.width {
            bit := x * f.depth
            shift := byteBits - f.depth - bit % byteBits
            out[x] = row[bit / byteBits] >> shift & byte(1 << f.depth - 1)
        }
    }

    return dst
}

// expandFive repeats the high bits of one RGB555 channel to fill a byte.
func expandFive(value uint16) byte {
    channel := byte(value & 31)

    return channel << 3 | channel >> 2
}

// packedRGB extracts an opaque GPI color without exposing host pixel layout.
func packedRGB(c color.Color) int {
    r, g, b, _ := c.RGBA()

    return int(r >> 8) << 16 | int(g >> 8) << 8 | int(b >> 8)
}

// scanColors uses the original indexed palette where possible. Converting
// true color uses black/white, the PM palette or a deterministic 3:3:2 cube.
func scanColors(src image.Image, depth int) ([]int, *image.Paletted) {
    if depth > 8 {
        return nil, nil
    }

    table := make([]int, 1 << depth)

    if indexed, ok := src.(*image.Paletted); ok && len(indexed.Palette) <= len(table) {
        for i, value := range indexed.Palette {
            table[i] = packedRGB(value)
        }

        return table, indexed
    }

    switch depth {
        case 1:
            table[1] = 0xffffff

        case 4:
            copy(table, pmPalette[:])

        case 8:
            for i := range table {
                table[i] = (i >> 5) * 255 / 7 << 16 | (i >> 2 & 7) * 255 / 7 << 8 | (i & 3) * 85
            }
    }

    return table, nil
}

// scanIndex maps an RGB pixel into the same lookup table returned to the guest.
func scanIndex(rgb, depth int, table []int) int {
    switch depth {
        case 1:
            if (rgb >> 16) * 299 + (rgb >> 8 & 255) * 587 + (rgb & 255) * 114 >= 128000 {
                return 1
            }

            return 0

        case 4:
            return closestIndex(table, rgb)

        default:
            return rgb >> 16 & 0xe0 | rgb >> 11 & 0x1c | rgb >> 6 & 3
    }
}

// encodeScan packs one bottom-up row. Indexed pixels start at the high bit
// of each byte. Unused bits and doubleword alignment padding stay zero.
func (f scanFormat) encodeScan(
    row []byte,
    src image.Image,
    y int,
    table []int,
    indexed *image.Paletted,
) {
    left := src.Bounds().Min.X

    for x := range f.width {
        if f.depth <= 8 {
            index := 0

            if indexed != nil {
                index = int(indexed.ColorIndexAt(left + x, y))
            } else {
                index = scanIndex(packedRGB(src.At(left + x, y)), f.depth, table)
            }

            bit := x * f.depth
            row[bit / 8] |= byte(index << (8 - f.depth - bit % 8))

            continue
        }

        rgb := packedRGB(src.At(left + x, y))
        at := x * (f.depth / 8)

        if f.depth == 16 {
            pixel := rgb >> 9 & 0x7c00 | rgb >> 6 & 0x3e0 | rgb >> 3 & 0x1f

            le.PutUint16(row[at:], uint16(pixel))

            continue
        }

        row[at], row[at + 1], row[at + 2] = byte(rgb), byte(rgb >> 8), byte(rgb >> 16)
    }
}

// queryBitmapBits transfers complete scan lines of the selected memory bitmap.
// lScanStart zero identifies the bottom row, even for nonzero host origins.
func (m *Machine) queryBitmapBits(p params) int {
    src := m.bitmapSource(m.values[pair{p[0], psBitmap}])
    start, count := int(int32(p[1])), int(int32(p[2]))

    if src == nil || start < 0 || count < 0 || p[4] == 0 || count != 0 && p[3] == 0 {
        return -1
    }

    bounds := src.Bounds()
    f, ok := m.bitmapScanFormat(p[4])

    if !ok || f.width != bounds.Dx() {
        return -1
    }

    count = max(0, min(count, bounds.Dy() - start))

    if count * f.stride > maxFile {
        return -1
    }

    table, indexed := scanColors(src, f.depth)

    if len(table) != 0 {
        entries := make([]byte, f.entryBytes * f.colors)

        for i, rgb := range table[:f.colors] {
            at := i * f.entryBytes
            entries[at], entries[at + 1], entries[at + 2] = byte(rgb), byte(rgb >> 8), byte(rgb >> 16)
        }

        m.write(p[4] + f.header, entries)
    }

    buf := make([]byte, count * f.stride)

    for line := range count {
        row := buf[line * f.stride : (line + 1) * f.stride]

        f.encodeScan(row, src, bounds.Max.Y - 1 - start - line, table, indexed)
    }

    m.write(p[3], buf)

    return count
}
