package pm

// pointBytes is the packed size of POINTL. The guest uses signed
// 32-bit coordinates and 16.16 fixed-point values independent of host DPI.
const (
    pointBytes       = 2 * dwordBytes
    rectBytes        = 2 * pointBytes // RECTL stores lower-left and upper-right corners.
    copyPointCount   = 3              // Two destination corners and the source origin.
    ropSourceCopy    = 0xcc           // ROP_SRCCOPY
    gpiAltError      = -1             // GPI_ALTERROR
    maxGPITextBytes  = 4096           // Bound glyph work for one immediate text draw.
    maxMeasuredBytes = wordMask       // Maximum input count for text measurement.
    defaultSetID     = 0              // LCID_DEFAULT
    maxSetID         = 254            // Last assignable logical font or bitmap identifier.
)

// clrBackground and the other OS/2 CLR_* values are signed logical color
// indices. Keep the negative system colors separate from the default palette.
const (
    clrWhite      = -2 // CLR_WHITE.
    clrBlack      = -1 // CLR_BLACK.
    clrBackground = 0  // CLR_BACKGROUND.
    clrBlue       = 1  // CLR_BLUE.
    clrRed        = 2  // CLR_RED.
    clrGreen      = 4  // CLR_GREEN.
    clrYellow     = 6  // CLR_YELLOW.
    clrNeutral    = 7  // CLR_NEUTRAL.
    clrDarkGray   = 8  // CLR_DARKGRAY.
    clrDarkBlue   = 9  // CLR_DARKBLUE.
)

// textCenter and related flags are OS/2 character alignment and draw options.
const (
    textCenter     = 0x03   // TA_CENTER.
    textTop        = 0x0200 // TA_TOP.
    textHalf       = 0x0300 // TA_HALF.
    textBaseline   = 0x0400 // TA_BASE.
    textBottom     = 0x0500 // TA_BOTTOM.
    textUnderscore = 0x0200 // CHS_UNDERSCORE.
)

// onePoint is the POINTL count for move and single-line requests.
const onePoint = 1

// gpiSetCurrentPosition moves the pen without drawing.
func (m *Machine) gpiSetCurrentPosition(p params) int {
    return m.vector(p[0], p[1], onePoint, false)
}

// gpiMove sets the pen to the supplied world coordinate.
func (m *Machine) gpiMove(p params) int {
    return m.gpiSetCurrentPosition(p)
}

// gpiLine draws a segment and advances the pen, using a direct worker surface when
// possible.
func (m *Machine) gpiLine(p params) int {
    if m.workerFrame && m.rasterStroke(p) {
        return pmTrue
    }

    return m.vector(p[0], p[1], onePoint, true)
}

// gpiPolyLine draws the requested sequence of connected segments.
func (m *Machine) gpiPolyLine(p params) int {
    return m.vector(p[0], p[2], p[1], true)
}

// gpiBox draws a box, falling back to the transformed path for unsupported worker
// modes.
func (m *Machine) gpiBox(p params) int {
    if m.workerFrame && m.rasterBox(p) {
        return pmTrue
    }

    return m.drawBox(p)
}

// gpiQueryCurrentPosition writes the current presentation-space position.
func (m *Machine) gpiQueryCurrentPosition(p params) int {
    pos := m.positions[p[0]]

    m.words(p[1], pos[0], pos[1])

    return pmTrue
}

// gpiCharString validates the byte count and draws from the current position.
func (m *Machine) gpiCharString(p params) int {
    if p[1] < 0 || p[1] > maxGPITextBytes || p[1] != 0 && p[2] == nullPointer {
        return gpiAltError
    }

    //a nil point selects the current position on both rendering paths
    p[1], p[2], p[3] = nullPointer, p[1], p[2]

    return m.gpiCharStringAt(p)
}

// gpiCharStringAt draws at a specified or current point and returns the byte count.
func (m *Machine) gpiCharStringAt(p params) int {
    if m.workerFrame && m.rasterText(p) {
        return p[2]
    }

    return m.drawText(p[0], p[1], p[2], p[3], false)
}

// gpiCharStringPos draws positioned text from the current pen location.
func (m *Machine) gpiCharStringPos(p params) int {
    return m.gpiCharStringPosAt(params{p[0], nullPointer, p[1], p[2], p[3], p[4], p[5]})
}

// gpiCharStringPosAt draws positioned text with the requested underscore and returns
// its byte count.
func (m *Machine) gpiCharStringPosAt(p params) int {
    return m.drawText(p[0], p[1], p[4], p[5], p[3] & textUnderscore != 0)
}

// gpiBitBlt copies pixels between device-coordinate presentation spaces.
func (m *Machine) gpiBitBlt(p params) int {
    if m.workerFrame && m.rasterCopy(p) {
        return pmTrue
    }

    return m.bitmapBlit(p, false)
}

// gpiWCBitBlt handles icon planes or a world-coordinate bitmap transfer.
func (m *Machine) gpiWCBitBlt(p params) int {
    if _, icon := m.planes[p[1]]; icon ||
        pointerTag(p[1]) == resourceMaskTag || pointerTag(p[1]) == resourceColorTag ||
        p[1] >> wordBits == fileMaskTag || p[1] >> wordBits == fileColorTag {
        m.copyIcon(p)

        return pmTrue
    }

    return m.bitmapBlit(p, true)
}

// gpiSetBitmap selects a writable bitmap and returns the previous handle.
// A bitmap already in use leaves the existing selection unchanged.
func (m *Machine) gpiSetBitmap(p params) int {
    if m.releasedSystemBitmap(p[1]) {
        return m.gpiAltFailure(pmerrInvHBitmap)
    }

    if p[1] != nullHandle && m.bitmapUseOf(p[1]) != bitmapAvailable {
        return m.gpiAltFailure(pmerrBitmapInUse)
    }

    old := m.values[pair{p[0], psBitmap}]
    m.values[pair{p[0], psBitmap}] = p[1]

    return old
}

// gpiLoadBitmap loads an LX bitmap resource into the current guest.
func (m *Machine) gpiLoadBitmap(p params) int {
    source := m.dialogModule(p[1])

    if source == nil {
        return nullHandle
    }

    return m.storeImage(source.Resource(rtBitmap, p[2]))
}

// gpiCreateBitmap allocates a guest bitmap with optional initial scan lines.
func (m *Machine) gpiCreateBitmap(p params) int {
    const initialize = 0x0004 // CBM_INIT copies initial scan lines from guest memory.

    if p[2] & initialize == 0 {
        return m.bitmap(p[1], nullPointer, nullPointer)
    }

    return m.bitmap(p[1], p[3], p[4])
}

// gpiDeleteBitmap releases the bitmap and its associated planes only
// after all memory selections and pattern tags have been released.
func (m *Machine) gpiDeleteBitmap(p params) int {
    if p[0] == nullHandle || m.releasedSystemBitmap(p[0]) {
        return m.pmFailure(pmerrInvHBitmap)
    }

    switch m.bitmapUseOf(p[0]) {
        case bitmapSelected:
            return m.pmFailure(pmerrBitmapIsSelected)

        case bitmapTagged:
            return pmFalse
    }

    delete(m.services.bitmapCopies, p[0])
    delete(m.bitmaps, p[0])
    delete(m.bitmapDepths, p[0])
    delete(m.bitmapSizes, p[0])
    delete(m.planes, p[0])

    return pmTrue
}

// gpiQueryDeviceBitmapFormats lists supported plane and bit-depth combinations.
func (m *Machine) gpiQueryDeviceBitmapFormats(p params) int {
    return m.deviceBitmapFormats(p[1], p[2])
}

// gpiQueryBitmapBits transfers selected bitmap rows into a caller-supplied buffer.
func (m *Machine) gpiQueryBitmapBits(p params) int {
    return m.queryBitmapBits(p)
}

// gpiSetBitmapId attaches a logical pattern identifier to a bitmap.
func (m *Machine) gpiSetBitmapId(p params) int {
    return m.setBitmapID(p[0], p[1], p[2])
}

// gpiQueryBitmapInfoHeader writes the full packed header of a guest bitmap.
func (m *Machine) gpiQueryBitmapInfoHeader(p params) int {
    return m.bitmapInfo(p[0], p[1], false)
}

// gpiQueryBitmapParameters writes the compatible short header of a guest bitmap.
func (m *Machine) gpiQueryBitmapParameters(p params) int {
    return m.bitmapInfo(p[0], p[1], true)
}
