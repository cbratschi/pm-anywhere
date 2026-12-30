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

        return pmTrue
    }

    if current := m.iconPointer(hwnd); current != nullHandle {
        if current == clearedIcon {
            return nullHandle
        }

        return current
    }

    if !m.usesFrameIcon() {
        return nullHandle
    }

    return m.frameResourcePointer(m.resourceModule, m.ResourceID)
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
        plane.depth != bitmapVGA && plane.depth != bitmapIndexed {
        return iconPlane{}
    }

    palette := colorAt + plane.palette
    end := palette + plane.entryBytes * (1 << plane.depth)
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
    side, depth := plane.side, plane.depth
    maskStride := (side + 31) / 32 * 4
    stride := (side * depth + 31) / 32 * 4
    im := image.NewRGBA(image.Rect(0, 0, side, side))

    for y := range side {
        for x := range side {
            if file[plane.mask + y * maskStride + x / 8] & (128 >> (x % 8)) != 0 {
                continue
            }

            index := file[plane.pixels + y * stride + x * depth / 8]

            if depth == 4 {
                if x % 2 == 0 {
                    index >>= 4
                }

                index &= 15
            }

            offset := plane.entryBytes * int(index)
            bgr := plane.palette[offset : offset + iconRGBBytes]

            im.SetRGBA(x, side - 1 - y, color.RGBA{bgr[2], bgr[1], bgr[0], 255})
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

// indexedButton reads an uncompressed four-bit bitmap. OS/2 1.x
// BITMAPCOREHEADER images use BGR triples and OS/2 2.x uses RGB2 quads.
// Rows are DWORD aligned, bottom-up and packed with the left pixel in
// the high nibble. Invalid dimensions or truncated pixels return nil.
func indexedButton(raw []byte, width, height, palette, entrySize int) image.Image {
    if len(raw) < 14 {
        return nil
    }

    start := int(le.Uint32(raw[10:]))
    stride := ((width + 7) / 8) * 4

    if width < 1 || height < 1 || width > 256 || height > 256 ||
        start < palette + 16 * entrySize || start > len(raw) - height * stride {
        return nil
    }

    out := image.NewRGBA(image.Rect(0, 0, width, height))

    for y := range height {
        for x := range width {
            pair := raw[start + y * stride + x / 2]

            if x % 2 == 0 {
                pair >>= 4
            }

            i := palette + int(pair & 15) * entrySize

            out.SetRGBA(x, height - y - 1, color.RGBA{raw[i + 2], raw[i + 1], raw[i], 255})
        }
    }

    return out
}

// resourceBitmap reads a small OS/2 bitmap shared by controls and GPI.
// Both header versions use a 14-byte file header before the information block.
func resourceBitmap(raw []byte) image.Image {
    if len(raw) >= 26 && string(raw[:2]) == "BM" {
        switch le.Uint32(raw[14:]) {
            case 12:
                if le.Uint16(raw[22:]) == 1 && le.Uint16(raw[24:]) == 4 {
                    width, height := int(le.Uint16(raw[18:])), int(le.Uint16(raw[20:]))

                    return indexedButton(raw, width, height, 26, 3)
                }

            case 64:
                if len(raw) >= 78 &&
                    le.Uint16(raw[26:]) == 1 &&
                    le.Uint16(raw[28:]) == 4 &&
                    le.Uint32(raw[30:]) == 0 {
                    width, height := int(le.Uint32(raw[18:])), int(le.Uint32(raw[22:]))

                    return indexedButton(raw, width, height, 78, 4)
                }
        }
    }

    cfg, err := bmp.DecodeConfig(bytes.NewReader(raw))

    if err != nil || cfg.Width > 256 || cfg.Height > 256 {
        return nil
    }

    img, err := bmp.Decode(bytes.NewReader(raw))

    if err != nil {
        return nil
    }

    return img
}
