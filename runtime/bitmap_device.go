package pm

// OS/2 standard uncompressed bitmap depths, in bits per pel. Indexed
// bitmaps use a device palette. RGB555 stores three five-bit channels.
const (
    bitmapMono    = 1
    bitmapVGA     = 4
    bitmapIndexed = 8
    bitmapRGB555  = 16
    bitmapBGR     = 24
    bitmapBGRX    = 32
)

// gpiAltFailure records a PM error for a function that can return zero
// successfully and therefore reports failure with GPI_ALTERROR.
func (m *Machine) gpiAltFailure(code int) int {
    m.pmFailure(code)

    return gpiAltError
}

// gpiQueryBitmapDimension returns the optional physical SIZEL in tenths
// of a millimeter. An unset dimension is zero on both axes.
func (m *Machine) gpiQueryBitmapDimension(p params) int {
    bitmap, out := p[0], p[1]

    if m.bitmaps[bitmap] == nil {
        return m.pmFailure(pmerrInvHBitmap)
    }

    if !m.guestBuffer(out, pointBytes, writeAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    size := m.bitmapSizes[bitmap]

    m.words(out, size[0], size[1])

    return pmTrue
}

// gpiSetBitmapDimension attaches a physical size to the bitmap handle.
// The dimensions do not change the raster size, resolution or contents.
func (m *Machine) gpiSetBitmapDimension(p params) int {
    bitmap, in := p[0], p[1]

    if m.bitmaps[bitmap] == nil {
        return m.pmFailure(pmerrInvHBitmap)
    }

    if !m.guestBuffer(in, pointBytes, readAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    m.bitmapSizes[bitmap] = m.gpiPoint(in)

    return pmTrue
}

// gpiQueryNearestColor returns an undithered device RGB value. The loaded
// logical color table is independent of the physical bitmap palette.
func (m *Machine) gpiQueryNearestColor(p params) int {
    h, options, rgb := p[0], p[1], p[2]

    if m.checkedSpace(h) == nil {
        return m.gpiAltFailure(pmerrInvHPS)
    }

    if options != noColorOptions {
        return m.gpiAltFailure(pmerrInvColorOptions)
    }

    if rgb &^ rgbMask != 0 {
        return m.gpiAltFailure(pmerrInvRGBColor)
    }

    return m.deviceRGB(h, rgb)
}

// deviceRGB chooses the nearest color in a selected memory bitmap's format.
// A PM monochrome device maps only its reset color to white. An ordinary
// virtual display preserves all three eight-bit channels.
func (p *Presentation) deviceRGB(h, rgb int) int {
    id := p.values[pair{h, psBitmap}]
    depth := p.bitmapDepth(id)

    switch depth {
        case bitmapMono:
            if rgb == rgbMask {
                return rgbMask
            }

            return 0

        case bitmapVGA, bitmapIndexed:
            table, _ := scanColors(p.bitmaps[id], depth)

            return table[closestIndex(table, rgb)]

        case bitmapRGB555:
            const (
                channelMask = 31 // Five bits per red, green and blue channel.
                channels    = 3
            )

            result := 0

            for i := range channels {
                shift := i * byteBits
                component := rgb >> shift & byteMask
                level := (component * channelMask + byteMask / 2) / byteMask
                result |= int(expandFive(uint16(level))) << shift
            }

            return result
    }

    return rgb
}
