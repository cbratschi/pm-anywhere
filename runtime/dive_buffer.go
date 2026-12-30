package pm

import "image"

// DIVE_BUFFER_SCREEN selects automatic plane selection. This virtual display
// has one graphics plane and no overlay. DIVE reserves the low buffer IDs.
const (
    diveScreenBuffer    = 0
    diveFirstImage      = 0x10
    diveLUT8            = 0x3854554c // FOURCC_LUT8, one palette index per pixel.
    diveRGB4            = 0x34424752 // FOURCC_RGB4, red, green, blue, reserved in memory order.
    diveScreenFormat    = 0          // FOURCC_SCRN means the current display encoding.
    diveIndexBytes      = 1          // One byte per LUT8 pixel.
    diveAutomaticStride = 0          // Round the line size to a DWORD boundary.
)

// diveImage tracks the guest address and layout of one top-down image.
// Only allocated buffers belong to DIVE. Associations keep caller ownership.
type diveImage struct {
    address  int
    format   int
    size     image.Point
    stride   int // Bytes between the starts of adjacent rows.
    owned    bool
    accessed bool
}

// divePalette stores the packed RGB component of each OS/2 RGB2 entry.
type divePalette [maxPaletteEntries]uint32

// reset restores the virtual PM palette without consulting the host display.
func (palette *divePalette) reset() {
    clear(palette[:])

    for index, rgb := range pmPalette {
        palette[index] = uint32(rgb & rgbMask)
    }
}

// diveSetSourcePalette installs palette entries for indexed input pixels.
func (m *Machine) diveSetSourcePalette(p params) int {
    return m.setDivePalette(p, &m.display.source)
}

// diveSetDestinationPalette stores the output palette. The physical BGR4
// plane has no palette registers to change.
func (m *Machine) diveSetDestinationPalette(p params) int {
    return m.setDivePalette(p, &m.display.destination)
}

// setDivePalette copies a bounded RGB2 range, ignoring the flag byte.
// The physical and default palette selectors both refer to virtual PM.
func (m *Machine) setDivePalette(p params, palette *divePalette) int {
    const (
        physical = nullPointer // DIVE_PALETTE_PHYSICAL
        defaults = dwordMask   // DIVE_PALETTE_DEFAULT
    )

    if !m.display.valid(p[0]) {
        return diveInvalidInstance
    }

    start, count, entries := p[1], p[2], p[3]

    if start >= len(palette) || count > len(palette) - start {
        return diveInvalidPalette
    }

    if entries == defaults || entries == physical {
        palette.reset()

        return rcOK
    }

    raw := m.read(entries, count * dwordBytes)

    for i := range count {
        palette[start + i] = le.Uint32(raw[i * dwordBytes:]) & rgbMask
    }

    return rcOK
}

// valid reports whether the caller owns an open display handle.
func (d *diveDisplay) valid(handle int) bool {
    return handle != nullHandle && handle == d.handle
}

// diveFormat resolves FOURCC_SCRN to the linear screen's color encoding.
func diveFormat(format int) int {
    if format == diveScreenFormat {
        return diveBGR4
    }

    return format
}

// validDiveSize bounds both axes before multiplying the guest ULONG values.
func validDiveSize(size image.Point) bool {
    return size.X > 0 && size.Y > 0 && size.X <= maxSurfaceAxis && size.Y <= maxSurfaceAxis &&
        size.X * size.Y <= maxSurfacePixels
}

// diveAllocImageBuffer allocates a guest image or associates existing guest
// memory. A nonzero input ID replaces only a previous unlocked association.
func (m *Machine) diveAllocImageBuffer(p params) int {
    d := &m.display

    if !d.valid(p[0]) {
        return diveInvalidInstance
    }

    if p[1] == nullPointer {
        return diveInvalidPlane
    }

    buffer := &diveImage{
        address: p[6],
        format:  diveFormat(p[2]),
        size:    image.Pt(p[3], p[4]),
        stride:  p[5],
        owned:   p[6] == nullPointer,
    }

    if !validDiveSize(buffer.size) {
        return diveOutOfRange
    }

    bytesPerPixel := divePixelBytes

    switch buffer.format {
        case diveLUT8:
            bytesPerPixel = diveIndexBytes

        case diveBGR4, diveRGB4:

        default:
            return diveSourceFormat
    }

    minimum := buffer.size.X * bytesPerPixel

    if buffer.stride == diveAutomaticStride {
        buffer.stride = (minimum + dwordBytes - 1) & -dwordBytes
    }

    if buffer.stride < minimum || buffer.stride > maxFile / buffer.size.Y {
        return diveInvalidStride
    }

    length := buffer.stride * buffer.size.Y
    id := nullHandle

    if !buffer.owned {
        if buffer.address > virtualAddressLimit - length {
            return diveOutOfRange
        }

        id = m.word(p[1])
    }

    if id == nullHandle {
        if len(d.images) >= maxBitmaps {
            return diveTooManyBuffers
        }

        id = diveFirstImage

        for d.images[id] != nil {
            id++
        }
    } else {
        old := d.images[id]

        if old == nil || old.owned {
            return diveInvalidPlane
        }

        if old.accessed {
            return diveBufferBusy
        }
    }

    if buffer.owned {
        if m.allocatePages(p[1], length, false) != rcOK {
            return diveAllocationError
        }

        buffer.address = m.word(p[1])
    }

    if d.images == nil {
        d.images = make(map[int]*diveImage)
    }

    m.setDiveImage(id, buffer)

    m.words(p[1], id)

    return rcOK
}

// setDiveImage associates or removes an image number. Retire pending
// physical input before an application buffer or its guest pages disappear.
func (m *Machine) setDiveImage(id int, buffer *diveImage) {
    if m.display.videoID == id {
        m.stopVideo()
    }

    if buffer == nil {
        delete(m.display.images, id)
    } else {
        m.display.images[id] = buffer
    }
}

// diveFreeImageBuffer retires one inactive buffer. Caller-supplied memory
// is left mapped after its association is released.
func (m *Machine) diveFreeImageBuffer(p params) int {
    if !m.display.valid(p[0]) {
        return diveInvalidInstance
    }

    buffer := m.display.images[p[1]]

    if buffer == nil {
        return diveInvalidPlane
    }

    if buffer.accessed {
        return diveBufferBusy
    }

    if buffer.owned {
        m.freePages(buffer.address)
    }

    m.setDiveImage(p[1], nil)

    return rcOK
}

// diveBeginImageBufferAccess returns the guest pixel address, row stride
// in bytes and available line count through three flat output pointers.
func (m *Machine) diveBeginImageBufferAccess(p params) int {
    if !m.display.valid(p[0]) {
        return diveInvalidInstance
    }

    buffer := m.display.images[p[1]]

    if buffer == nil {
        return diveInvalidPlane
    }

    if buffer.accessed {
        return diveBufferBusy
    }

    if p[2] == nullPointer || p[3] == nullPointer || p[4] == nullPointer {
        return diveOutOfRange
    }

    m.words(p[2], buffer.address)
    m.words(p[3], buffer.stride)
    m.words(p[4], buffer.size.Y)

    buffer.accessed = true

    return rcOK
}

// diveEndImageBufferAccess balances one successful buffer access request.
func (m *Machine) diveEndImageBufferAccess(p params) int {
    if !m.display.valid(p[0]) {
        return diveInvalidInstance
    }

    buffer := m.display.images[p[1]]

    if buffer == nil {
        return diveInvalidPlane
    }

    if !buffer.accessed {
        return diveBufferIdle
    }

    buffer.accessed = false

    return rcOK
}
