package pm

import (
    "bytes"
    "image"
    "image/color"
    "sort"

    "golang.org/x/image/bmp"
)

// iconWindow identifies the frame currently supplying the guest caption.
// A WinProcessDlg frame shares its owner's presentation and window data.
func (p *Presentation) iconWindow() int {
    if p.modal != nil && p.modal.frame != 0 {
        return p.modal.frame
    }

    return p.frameHWND
}

// iconPointer returns the frame's chosen pointer, an explicit clear marker
// or zero for the default resource. A secondary frame inherits its owner's
// pointer only until it receives its own WM_SETICON.
func (p *Presentation) iconPointer(hwnd int) int {
    pointer := p.values[pair{hwnd, framePointer}]

    if pointer == 0 && hwnd != p.frameHWND {
        return p.values[pair{p.frameHWND, framePointer}]
    }

    return pointer
}

// usesFrameIcon reports whether the frame can inherit a resource icon.
// A standard frame loads the icon only with FCF_ICON. A dialog template
// uses its own resource ID independently of frame creation flags.
func (p *Presentation) usesFrameIcon() bool {
    return p.templateWindow || p.systemClasses[p.frameHWND] != wcFrame || p.frameFlags & fcfIcon != 0
}

// frameIconMessage sets or queries a pointer for a single PM frame.
// Clearing a pointer suppresses both the owner and resource fallbacks.
func (m *Machine) frameIconMessage(hwnd, msg, pointer int) int {
    if msg == wmSetIcon {
        //a signed MRESULT can carry an opaque HPOINTER with bit 31 set
        pointer = int(uint32(pointer))

        if pointer == nullHandle {
            pointer = clearedIcon
        }

        m.values[pair{hwnd, framePointer}] = pointer

        m.observeFrame(hwnd, msg)

        return pmTrue
    }

    return m.queryFrameIcon(m.Presentation, hwnd)
}

// queryFrameIcon resolves the owning frame's selected handle or original
// module resource without changing its current presentation.
func (m *Machine) queryFrameIcon(view *Presentation, hwnd int) int {
    if current := view.iconPointer(hwnd); current != nullHandle {
        if current == clearedIcon {
            return nullHandle
        }

        return current
    }

    if !view.usesFrameIcon() {
        return nullHandle
    }

    return m.frameResourcePointer(view.resourceModule, view.ResourceID)
}

// IconID returns the active frame's RT_POINTER identifier. A dialog can
// replace its initial frame icon with a pointer loaded by WinLoadPointer.
func (p *Presentation) IconID() int {
    pointer := p.iconPointer(p.iconWindow())

    if pointer == clearedIcon || pointer == nullHandle && !p.usesFrameIcon() {
        return nullHandle
    }

    if pointerTag(pointer) != resourcePointerTag {
        return p.ResourceID
    }

    return pointer & wordMask
}

// systemFrameIcon lies outside the unsigned RT_POINTER resource ID range.
// Only host display requests use this value. WM_QUERYICON stays unchanged.
const systemFrameIcon = -1

// FrameIconID identifies the icon for Image.Icon, including its module.
// The guest-visible IconID stays 16-bit. A fixed dialog with no matching
// resource uses the PM miniature until WM_SETICON selects or clears one.
func (p *Presentation) FrameIconID() int {
    pointer := p.iconPointer(p.iconWindow())

    if pointer == clearedIcon {
        return nullHandle
    }

    if pointerTag(pointer) == resourcePointerTag {
        if key, ok := p.pointerKey(pointer); ok {
            return key
        }

        return pointer & wordMask
    }

    if pointer == nullHandle && (p.ResourceID == nullHandle || p.missingDialogIcon) && p.FixedDialog() {
        return systemFrameIcon
    }

    if pointer == nullHandle && !p.usesFrameIcon() || uint(p.ResourceID) > wordMask {
        return nullHandle
    }

    return pointerResource(p.resourceModule, p.ResourceID)
}

// Icon returns the richest supported application icon for a PM frame.
// Prefer full-size art over miniatures and keep the standard 32-pixel
// version at equal color depth. Missing or invalid resources return nil.
func (source *Image) Icon(id int) image.Image {
    if id == systemFrameIcon {
        return systemSymbol(frameSymbol[:])
    }

    return source.colorIcon(id, false)
}

// ApplicationIcon returns the first valid original application icon in
// resource order, with the standard system program icon as fallback.
func (source *Image) ApplicationIcon() image.Image {
    if icon := source.OriginalApplicationIcon(); icon != nil {
        return icon
    }

    return source.Icon(systemFrameIcon)
}

// OriginalApplicationIcon returns the first supported resource or nil.
// Hosts can then choose fallback artwork at their actual presentation size.
func (source *Image) OriginalApplicationIcon() image.Image {
    if source != nil {
        var ids []int

        for key := range source.resources {
            if key.kind == rtPointer {
                ids = append(ids, key.id)
            }
        }

        sort.Ints(ids)

        for _, id := range ids {
            if icon := source.Icon(id); icon != nil {
                return icon
            }
        }
    }

    return nil
}

// iconPlane describes a validated bottom-up OS/2 color icon or pointer.
// Both pixel offsets are absolute within the original RT_POINTER resource.
type iconPlane struct {
    side, depth  int
    mask, pixels int
    palette      []byte
    entryBytes   int // RGB triples in core headers, RGB2 quads in extended headers.
}

// iconBitsAt and iconInfoAt locate the absolute bit offset and the
// information header after the OS/2 bitmap type, size and hotspot.
const (
    iconBitsAt   = 10 // BITMAPFILEHEADER.offBits
    iconInfoAt   = iconBitsAt + dwordBytes
    iconRGBBytes = 3 // RGB stores blue, green and red without the RGB2 option byte.
)

// iconBitmap describes one validated packed CI or CP header. The color
// bitmap follows the mask header and its two palette entries.
type iconBitmap struct {
    width, height, depth        int
    pixels, palette, entryBytes int
}

// readIconBitmap decodes the short or long OS/2 bitmap dimensions.
// Older producers sometimes leave cbFix and the mask format fields zero.
func readIconBitmap(raw []byte) (iconBitmap, bool) {
    const (
        dimensionsAt  = dwordBytes                 // cx and cy follow cbFix.
        corePlanesAt  = dimensionsAt + 2 * wordBytes // Core cx and cy are unsigned shorts.
        planesAt      = dimensionsAt + 2 * dwordBytes
        compressionAt = planesAt + 2 * wordBytes
        onePlane      = 1 // Packed uncompressed pixels.
        uncompressed  = 0 // BCA_UNCOMP
        implicitCore  = 0 // Legacy BITMAPINFOHEADER with an unset cbFix.
    )

    if len(raw) < iconInfoAt + coreHeaderBytes {
        return iconBitmap{}, false
    }

    info := raw[iconInfoAt:]
    size := int(le.Uint32(info))
    b := iconBitmap{pixels: int(le.Uint32(raw[iconBitsAt:]))}

    switch size {
        case implicitCore, coreHeaderBytes:
            if size != implicitCore && le.Uint16(info[corePlanesAt:]) != onePlane {
                return iconBitmap{}, false
            }

            size = coreHeaderBytes
            b.width = int(le.Uint16(info[dimensionsAt:]))
            b.height = int(le.Uint16(info[dimensionsAt + wordBytes:]))
            b.depth = int(le.Uint16(info[coreHeaderBytes - wordBytes:]))
            b.entryBytes = iconRGBBytes

        case shortHeaderBytes, commonHeaderBytes, extendedHeaderBytes:
            if len(info) < size || le.Uint16(info[planesAt:]) != onePlane ||
                size >= commonHeaderBytes && le.Uint32(info[compressionAt:]) != uncompressed {
                return iconBitmap{}, false
            }

            b.width = int(le.Uint32(info[dimensionsAt:]))
            b.height = int(le.Uint32(info[dimensionsAt + dwordBytes:]))
            b.depth = int(le.Uint16(info[planesAt + wordBytes:]))
            b.entryBytes = dwordBytes

        default:
            return iconBitmap{}, false
    }

    b.palette = iconInfoAt + size

    return b, true
}

// readIconPlane validates both CI or CP headers and their bitmaps.
// The second half of the monochrome plane is the transparency mask.
func readIconPlane(file []byte, offset int) iconPlane {
    const (
        maskColors   = 1 << maskDepth
        implicitMask = 0 // Some core icon headers omit the one-bit mask depth.
    )

    raw := file[offset:]
    mask, ok := readIconBitmap(raw)

    if !ok || string(raw[:wordBytes]) != "CI" && string(raw[:wordBytes]) != "CP" ||
        mask.width <= 0 || mask.width > maxPointerSide || mask.height != maskHalves * mask.width ||
        mask.depth != maskDepth && (mask.entryBytes != iconRGBBytes || mask.depth != implicitMask) {
        return iconPlane{}
    }

    colorAt := mask.palette + maskColors * mask.entryBytes

    if colorAt > len(raw) {
        return iconPlane{}
    }

    plane, ok := readIconBitmap(raw[colorAt:])

    if !ok || plane.width != mask.width || plane.height != mask.width ||
        plane.depth != bitmapVGA && plane.depth != bitmapIndexed && plane.depth != bitmapBGR {
        return iconPlane{}
    }

    palette := colorAt + plane.palette
    end := palette

    if plane.depth != bitmapBGR {
        end += plane.entryBytes * (1 << plane.depth)
    }

    maskBytes := mask.width * pointerStride(mask.width)
    colorBytes := plane.width * pointerStride(plane.width * plane.depth)

    if len(raw) < end ||
        mask.pixels < offset + end || mask.pixels > len(file) - maskHalves * maskBytes ||
        plane.pixels < offset + end || plane.pixels > len(file) - colorBytes {
        return iconPlane{}
    }

    return iconPlane{
        side:       mask.width,
        depth:      plane.depth,
        mask:       mask.pixels + maskBytes,
        pixels:     plane.pixels,
        palette:    raw[palette:end],
        entryBytes: plane.entryBytes,
    }
}

// preferredTo favors full-size art, then color depth and the standard PM size.
func (plane iconPlane) preferredTo(other iconPlane) bool {
    if plane.side < 32 || other.side < 32 {
        return plane.side > other.side
    }

    if plane.depth != other.depth {
        return plane.depth > other.depth
    }

    return plane.side == 32 && other.side != 32
}

// colorIcon walks the bitmap array once and decodes only the chosen plane.
// GPI pointer crops use fixed 32-pixel coordinates even on high-DPI hosts.
func (source *Image) colorIcon(id int, pointer bool) image.Image {
    return decodeIconFile(source.pointerData(id), pointer)
}

// decodeIconFile selects the best compatible color plane from one icon array.
func decodeIconFile(file []byte, pointer bool) image.Image {
    side := anyIconSide

    if pointer {
        side = pointerSide
    }

    best := sizedIconPlane(file, side)

    if best.side == 0 {
        return nil
    }

    return best.decode(file)
}

// anyIconSide allows application icons to use the richest available size.
const anyIconSide = 0

// sizedIconPlane finds the best color plane at the requested side length.
// A missing size returns an empty plane so the caller can scale another one.
func sizedIconPlane(file []byte, side int) iconPlane {
    const (
        arrayBytes = 14 // BITMAPARRAYFILEHEADER bytes preceding the mask.
        nextOffset = 6  // Absolute offNext from the start of the resource.
    )

    var best iconPlane

    for offset := 0; offset <= len(file) - arrayBytes; {
        start, next := offset, 0

        if string(file[offset:offset + wordBytes]) == "BA" {
            start += arrayBytes
            next = int(le.Uint32(file[offset + nextOffset:]))
        }

        candidate := readIconPlane(file, start)

        if (side == anyIconSide || candidate.side == side) && candidate.preferredTo(best) {
            best = candidate
        }

        if next < offset + arrayBytes {
            break
        }

        offset = next
    }

    return best
}

// decode expands packed palette indices and applies the AND mask.
// Both the mask and color rows are padded to a multiple of four bytes.
func (plane iconPlane) decode(file []byte) *image.RGBA {
    const (
        firstBit    = 1 << (byteBits - 1) // Mask bits start at the high end of each byte.
        nibbleMask  = 1 << bitmapVGA - 1
        pelsPerByte = byteBits / bitmapVGA
    )

    side, depth := plane.side, plane.depth
    maskStride := pointerStride(side)
    stride := pointerStride(side * depth)
    im := image.NewRGBA(image.Rect(0, 0, side, side))

    for y := range side {
        for x := range side {
            if file[plane.mask + y * maskStride + x / byteBits] & (firstBit >> (x % byteBits)) != 0 {
                continue
            }

            at := plane.pixels + y * stride + x * depth / byteBits
            source := file

            if depth != bitmapBGR {
                index := file[at]

                if depth == bitmapVGA {
                    if x % pelsPerByte == 0 {
                        index >>= bitmapVGA
                    }

                    index &= nibbleMask
                }

                source = plane.palette
                at = plane.entryBytes * int(index)
            }

            bgr := source[at : at + iconRGBBytes]

            im.SetRGBA(x, side - 1 - y, color.RGBA{bgr[2], bgr[1], bgr[0], byteMask})
        }
    }

    return im
}

// PointerIcon returns the visible artwork for a GPI pointer copy. The
// destination of a 20x20 crop may be smaller than its 32x32 source.
func (source *Image) PointerIcon(icon IconRun) image.Image {
    im := icon.artwork

    if im == nil {
        im, _ = source.colorIcon(icon.Resource, true).(*image.RGBA)
    } else if icon.Inverted {
        clone := image.NewRGBA(im.Bounds())

        copy(clone.Pix, im.Pix)

        im = clone
    }

    if im == nil || !icon.Source.In(im.Bounds()) || icon.Source.Empty() {
        return nil
    }

    if icon.Inverted {
        for y := icon.Source.Min.Y; y < icon.Source.Max.Y; y++ {
            for x := icon.Source.Min.X; x < icon.Source.Max.X; x++ {
                pixel := im.RGBAAt(x, y)

                if pixel.A != 0 {
                    im.SetRGBA(x, y, color.RGBA{^pixel.R, ^pixel.G, ^pixel.B, pixel.A})
                }
            }
        }
    }

    return im.SubImage(icon.Source)
}

// ButtonIcon returns the decoded toolbar bitmap or nil for missing,
// unsupported or oversized RT_BITMAP data.
func (im *Image) ButtonIcon(id int) image.Image {
    return resourceBitmap(im.Resource(rtBitmap, id))
}

// resourceBitmap bounds the decoded side of toolbar artwork. GPI uses its
// own surface and aggregate storage limits for the same file formats.
func resourceBitmap(raw []byte) image.Image {
    const maxButtonSide = 256 // Keep the existing per-axis limit for toolbar resources.

    if f, offset, ok := indexedResource(raw); ok {
        if f.width > maxButtonSide || f.height > maxButtonSide {
            return nil
        }

        return f.resourceScans(raw, offset)
    }

    cfg, err := bmp.DecodeConfig(bytes.NewReader(raw))

    if err != nil || cfg.Width > maxButtonSide || cfg.Height > maxButtonSide {
        return nil
    }

    img, err := bmp.Decode(bytes.NewReader(raw))

    if err != nil {
        return nil
    }

    return img
}
