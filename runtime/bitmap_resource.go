package pm

import "image"

// indexedResource validates an uncompressed OS/2 BITMAPFILEHEADER or
// BITMAPFILEHEADER2. RGB triples follow a core header, RGB2 quads a long
// header. The file offset is absolute and includes both header and palette.
// Callers enforce their own pixel budgets before allocating an image.
func indexedResource(raw []byte) (scanFormat, int, bool) {
    const (
        usedAt      = 8 * dwordBytes // BITMAPINFOHEADER2.cclrUsed, from cbFix.
        fullPalette = 0              // Use all entries implied by cBitCount.
    )

    b, ok := readIconBitmap(raw)

    if !ok || string(raw[:wordBytes]) != "BM" ||
        b.width <= 0 || b.width > maxSurfaceAxis || b.height <= 0 || b.height > maxSurfaceAxis ||
        b.depth != bitmapMono && b.depth != bitmapVGA && b.depth != bitmapIndexed {
        return scanFormat{}, 0, false
    }

    info := raw[iconInfoAt:]
    size := int(le.Uint32(info))

    if size != coreHeaderBytes && size != shortHeaderBytes && size != extendedHeaderBytes {
        return scanFormat{}, 0, false
    }

    f := scanFormat{
        header:     size,
        width:      b.width,
        height:     b.height,
        depth:      b.depth,
        colors:     1 << b.depth,
        entryBytes: b.entryBytes,
    }

    if size == extendedHeaderBytes {
        used := le.Uint32(info[usedAt:])

        if used > uint32(f.colors) {
            return scanFormat{}, 0, false
        }

        if used != fullPalette {
            f.colors = int(used)
        }
    }

    f.stride = f.rowBytes()

    if b.pixels < b.palette + f.colors * f.entryBytes ||
        b.pixels > len(raw) - f.stride * f.height {
        return scanFormat{}, 0, false
    }

    return f, b.pixels, true
}

// resourceScans keeps the original indices for GpiQueryBitmapBits and
// presents the same palette to the PM control renderer.
func (f scanFormat) resourceScans(raw []byte, offset int) image.Image {
    return f.indexedScans(raw[offset:], f.palette(raw[iconInfoAt + f.header:offset]))
}
