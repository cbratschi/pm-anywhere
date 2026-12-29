package pm

import (
    "image"
    "image/color"
)

// pointerArtwork holds the fixed colors and the separate screen-dependent
// inverse pixels of a PM pointer. All coordinates are top-left relative.
type pointerArtwork struct {
    pixels  *image.RGBA
    inverse *image.Alpha
    hotspot image.Point
}

// PointerImage returns the original custom pointer and its hotspot in pels
// from the top left. The image is read-only and nil for predefined shapes.
// Pixels requiring the destination stay transparent here.
func (m *Machine) PointerImage() (*image.RGBA, image.Point) {
    artwork := m.selectedPointer()

    return artwork.pixels, artwork.hotspot
}

// PointerInversion returns the read-only mask of pels where both PM mask
// bits are set. A compositor must invert the actual destination there.
// Ordinary pointers return nil. An RGBA-only cursor cannot show these pels.
func (m *Machine) PointerInversion() *image.Alpha {
    return m.selectedPointer().inverse
}

// selectedPointer resolves the current HPOINTER. Keep just one LX resource
// decoded since a guest can cycle through unbounded selection requests.
func (m *Machine) selectedPointer() pointerArtwork {
    handle := m.PointerHandle()

    if pointerTag(handle) != resourcePointerTag || m.Image == nil {
        return m.pointers[handle].artwork
    }

    key, ok := m.pointerKey(handle)

    if !ok {
        return pointerArtwork{}
    }

    if m.resourceShape != key | resourcePointerBase {
        file := m.Image.pointerData(key)
        m.resourceArtwork = readPointerPlane(file).decode(file)
        m.resourceShape = key | resourcePointerBase
    }

    return m.resourceArtwork
}

// pointerPlane describes a validated pointer or icon within an RT_POINTER.
// The mask begins with the bottom-up XOR rows followed by the AND rows.
type pointerPlane struct {
    iconPlane
    hotspot image.Point // Guest coordinates measured from the lower left.
    icon    bool        // IC and CI entries have POINTERINFO.fPointer false.
}

// maxPointerSide matches the supported RT_POINTER icon dimensions. PM uses
// a double-height, single-plane, one-bit mask for both PT and CP pointers.
const (
    maxPointerSide = 256
    maskHalves     = 2
    maskDepth      = 1
)

// readPointerPlane follows forward BITMAPARRAYFILEHEADER links and prefers
// the full-color variant at normal size, with PT as a monochrome fallback.
func readPointerPlane(file []byte) pointerPlane {
    const (
        arrayBytes = 14 // BITMAPARRAYFILEHEADER bytes preceding bfh.
        nextOffset = 6  // Absolute offNext from the start of the resource.
    )

    var best pointerPlane

    for offset := 0; offset <= len(file) - arrayBytes; {
        start, next := offset, 0

        if string(file[offset:offset + wordBytes]) == "BA" {
            start += arrayBytes
            next = int(le.Uint32(file[offset + nextOffset:]))
        }

        candidate := pointerEntry(file, start)

        if candidate.preferredTo(best.iconPlane) {
            best = candidate
        }

        if next < offset + arrayBytes {
            break
        }

        offset = next
    }

    return best
}

// pointerEntry validates an OS/2 BITMAPFILEHEADER and its mask extent
// before any bitmap data is read. Both offBits fields use absolute offsets.
func pointerEntry(file []byte, start int) pointerPlane {
    const (
        fileHeader   = 26 // BITMAPFILEHEADER including BITMAPINFOHEADER.
        paletteBytes = 6  // Black and white RGB triples following the mask.
        hotspotX     = 6
        hotspotY     = 8
        offBits      = 10
        infoOffset   = 14
        widthOffset  = 18
        heightOffset = 20
        planesOffset = 22
        depthOffset  = 24
        onePlane     = 1 // BITMAPINFOHEADER.cPlanes.
    )

    raw := file[start:]

    if len(raw) < fileHeader + paletteBytes ||
        le.Uint32(raw[infoOffset:]) != coreHeaderBytes ||
        le.Uint16(raw[planesOffset:]) != onePlane ||
        le.Uint16(raw[depthOffset:]) != maskDepth {
        return pointerPlane{}
    }

    side := int(le.Uint16(raw[widthOffset:]))
    height := int(le.Uint16(raw[heightOffset:]))
    x := int(le.Uint16(raw[hotspotX:]))
    y := int(le.Uint16(raw[hotspotY:]))

    if side > maxPointerSide || height != maskHalves * side || x >= side || y >= side {
        return pointerPlane{}
    }

    var plane iconPlane

    kind := string(raw[:wordBytes])

    switch kind {
        case "PT", "IC":
            bits := int(le.Uint32(raw[offBits:]))
            half := side * pointerStride(side)

            if bits < start + fileHeader + paletteBytes || bits > len(file) - maskHalves * half {
                return pointerPlane{}
            }

            plane = iconPlane{side: side, depth: maskDepth, mask: bits + half}

        case "CP", "CI":
            plane = readIconPlane(file, start)

        default:
            return pointerPlane{}
    }

    return pointerPlane{
        iconPlane: plane,
        hotspot:   image.Pt(x, y),
        icon:      kind == "IC" || kind == "CI",
    }
}

// pointerStride gives the byte count of a DWORD-aligned monochrome row.
func pointerStride(width int) int {
    return (width + dwordBits - 1) / dwordBits * dwordBytes
}

// decode expands a validated resource into a cursor with a top-left hotspot.
func (plane pointerPlane) decode(file []byte) pointerArtwork {
    const highBit = 1 << (byteBits - 1) // The leftmost pel occupies the high bit.

    side := plane.side

    if side == 0 {
        return pointerArtwork{}
    }

    artwork := pointerArtwork{hotspot: image.Pt(plane.hotspot.X, side - 1 - plane.hotspot.Y)}
    monochrome := plane.depth == maskDepth

    if monochrome {
        artwork.pixels = image.NewRGBA(image.Rect(0, 0, side, side))
    } else {
        artwork.pixels = plane.iconPlane.decode(file)
    }

    stride := pointerStride(side)
    half := side * stride

    for row := range side {
        for x := range side {
            index := plane.mask + row * stride + x / byteBits
            bit := byte(highBit >> (x % byteBits))
            and := file[index] & bit != 0
            xor := file[index - half] & bit != 0

            artwork.maskPixel(x, side - 1 - row, and, xor, monochrome)
        }
    }

    return artwork
}

// maskPixel applies the PM AND and XOR truth table at one top-left pel.
// Color pointers supply their own RGB values wherever the AND bit is clear.
func (artwork *pointerArtwork) maskPixel(x, y int, and, xor, monochrome bool) {
    if and {
        if xor {
            if artwork.inverse == nil {
                artwork.inverse = image.NewAlpha(artwork.pixels.Bounds())
            }

            artwork.inverse.SetAlpha(x, y, color.Alpha{A: byteMask})
        }

        return
    }

    if monochrome {
        value := color.RGBA{A: byteMask}

        if xor {
            value = color.RGBA{R: byteMask, G: byteMask, B: byteMask, A: byteMask}
        }

        artwork.pixels.SetRGBA(x, y, value)
    }
}

// snapshotPointer reads the two vertically stacked mask images plus an
// optional color bitmap. GPI images are already stored top down, so the
// AND rows come first. The PM hotspot remains bottom-left relative.
func (m *Machine) snapshotPointer(info pointerInfo) pointerArtwork {
    maskHandle, colorHandle := info[pointerMask], info[pointerColor]
    xHot, yHot := int(int32(info[pointerHotX])), int(int32(info[pointerHotY]))

    if pointerTag(maskHandle) == resourceMaskTag {
        file := m.pointerFile(maskHandle)
        plane := readPointerPlane(file)

        if xHot < 0 || xHot >= plane.side || yHot < 0 || yHot >= plane.side {
            return pointerArtwork{}
        }

        if colorHandle == nullHandle {
            plane.depth = maskDepth
        } else if plane.depth == maskDepth || colorHandle != maskHandle - maskPlaneOffset + colorPlaneOffset {
            return pointerArtwork{}
        }

        plane.hotspot = image.Pt(xHot, yHot)

        return plane.decode(file)
    }

    mask, colors := m.bitmaps[maskHandle], m.bitmaps[colorHandle]

    if mask == nil || m.bitmapDepth(maskHandle) != maskDepth {
        return pointerArtwork{}
    }

    bounds := mask.Bounds()
    width, height := bounds.Dx(), bounds.Dy() / maskHalves

    if width > maxPointerSide || height > maxPointerSide || bounds.Dy() != height * maskHalves ||
        xHot < 0 || xHot >= width || yHot < 0 || yHot >= height ||
        colorHandle != nullHandle && (colors == nil || colors.Bounds().Size() != image.Pt(width, height)) {
        return pointerArtwork{}
    }

    artwork := pointerArtwork{
        pixels:  image.NewRGBA(image.Rect(0, 0, width, height)),
        hotspot: image.Pt(xHot, height - 1 - yHot),
    }

    for y := range height {
        for x := range width {
            and := pointerMaskBit(mask, x + bounds.Min.X, y + bounds.Min.Y)
            xor := pointerMaskBit(mask, x + bounds.Min.X, y + bounds.Min.Y + height)

            if colors != nil && !and {
                origin := colors.Bounds().Min

                artwork.pixels.Set(x, y, colors.At(origin.X + x, origin.Y + y))
            }

            artwork.maskPixel(x, y, and, xor, colors == nil)
        }
    }

    return artwork
}

// pointerMaskBit preserves the original index of a one-bit GPI bitmap.
// A writable RGBA surface stores the corresponding black or white pel.
func pointerMaskBit(mask image.Image, x, y int) bool {
    if indexed, ok := mask.(*image.Paletted); ok {
        return indexed.ColorIndexAt(x, y) != 0
    }

    return packedRGB(mask.At(x, y)) != 0
}
