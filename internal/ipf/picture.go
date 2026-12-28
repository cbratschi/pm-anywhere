package ipf

import (
    "bytes"
    "image"
    "image/color"
    "io"

    "golang.org/x/image/tiff/lzw"
)

// Picture decodes an indexed IPFC bitmap at the offset supplied by a Span.
// It rejects metafiles, unsupported depths and pictures exceeding pixelLimit.
func (b *Book) Picture(start, pixelLimit int) (*image.Paletted, error) {
    header := region(b.data, start, 26)

    if start < b.images || header == nil || string(header[:2]) != "bM" ||
        le.Uint32(header[14:]) != 12 || le.Uint16(header[22:]) != 1 {
        return nil, errBook
    }

    width := int(le.Uint16(header[18:]))
    height := int(le.Uint16(header[20:]))
    bits := int(le.Uint16(header[24:]))

    if width == 0 || height == 0 || width > 4096 || height > 4096 ||
        width * height > pixelLimit || bits != 1 && bits != 4 && bits != 8 {
        return nil, errBook
    }

    //the packed color table uses BGR triples even when offBits describes a newer header
    palette := make(color.Palette, 1 << bits)
    base := start + 26
    colors := region(b.data, base, 3 * len(palette))
    blocks := base + len(colors)
    size := region(b.data, blocks, 4)

    if colors == nil || size == nil {
        return nil, errBook
    }

    for i := range palette {
        rgb := colors[3 * i:]
        palette[i] = color.RGBA{
            R: rgb[2],
            G: rgb[1],
            B: rgb[0],
            A: 255,
        }
    }

    stride := (width * bits + 31) / 32 * 4
    data := region(b.data, blocks + 4, offset(size, 0))
    pixels := make([]byte, stride * height)

    if !readBlocks(data, pixels) {
        return nil, errBook
    }

    bitmap := image.NewPaletted(image.Rect(0, 0, width, height), palette)

    for y := range height {
        row := pixels[(height - 1 - y) * stride:]
        target := bitmap.Pix[y * bitmap.Stride:]

        for x := range width {
            shift := 8 - bits - (x * bits) % 8
            target[x] = row[x * bits / 8] >> shift & byte(len(palette) - 1)
        }
    }

    return bitmap, nil
}

// readBlocks validates each IPFC block against its expected uncompressed
// length. The final block may cover fewer rows than the preceding blocks.
func readBlocks(data, pixels []byte) bool {
    if len(data) < 2 || le.Uint16(data) == 0 {
        return false
    }

    const maxBlocks = 512

    blockSize := int(le.Uint16(data))

    //limit the number of decompressor allocations for very small blocks
    if len(pixels) > blockSize * maxBlocks {
        return false
    }

    data = data[2:]

    for len(pixels) > 0 {
        if len(data) < 3 {
            return false
        }

        size := int(le.Uint16(data))

        if size < 1 || size > len(data) - 2 {
            return false
        }

        count := min(len(pixels), blockSize)
        payload := data[3 : 2 + size]

        switch data[2] {
            case 0:
                if len(payload) != count {
                    return false
                }

                copy(pixels, payload)

            case 2:
                if !expandBlock(payload, pixels[:count]) {
                    return false
                }

            default:
                return false
        }

        pixels = pixels[count:]
        data = data[2 + size:]
    }

    return len(data) == 0
}

// expandBlock decodes an MSB-first stream. IPFC advances the LZW code
// width one entry early, as in TIFF. Reject both short and excess output.
func expandBlock(data, output []byte) bool {
    reader := lzw.NewReader(bytes.NewReader(data), lzw.MSB, 8)

    defer reader.Close()

    if _, err := io.ReadFull(reader, output); err != nil {
        return false
    }

    var extra [1]byte

    n, err := reader.Read(extra[:])

    return n == 0 && err == io.EOF
}
