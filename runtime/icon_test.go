package pm

import (
    "image/color"
    "testing"
)

// TestIconDepth checks the palette, packed pixels, AND mask and bottom-up
// orientation in a standalone CI icon and an Editor+ style bitmap array.
func TestIconDepth(t *testing.T) {
    for _, test := range []struct {
        depth  int
        header int
        index  byte
    }{
        {4, 0, 13},
        {8, 14, 213},
    } {
        mask := test.header + 58 + 3 * (1 << test.depth)
        pixels := mask + 256
        file := make([]byte, pixels + 32 * 32 * test.depth / 8)

        if test.header != 0 {
            copy(file, "BA")
        }

        raw := file[test.header:]

        copy(raw, "CI")
        le.PutUint32(raw[10:], uint32(mask))
        le.PutUint16(raw[18:], 32)
        le.PutUint16(raw[20:], 64)
        copy(raw[32:], "CI")
        le.PutUint32(raw[42:], uint32(pixels))
        le.PutUint16(raw[50:], 32)
        le.PutUint16(raw[52:], 32)
        le.PutUint16(raw[54:], 1)
        le.PutUint16(raw[56:], uint16(test.depth))
        copy(raw[61:], []byte{6, 5, 4})
        copy(raw[58 + 3 * int(test.index):], []byte{3, 2, 1})

        file[mask + 128] = 0x20

        if test.depth == 4 {
            file[pixels] = test.index << 4 | 1
        } else {
            file[pixels] = test.index
            file[pixels + 1] = 1
        }

        source := Image{resources: map[resourceID][]byte{{1, 1}: file}}

        icon := source.Icon(1)

        if icon == nil ||
            icon.At(0, 31) != (color.RGBA{1, 2, 3, 255}) ||
            icon.At(1, 31) != (color.RGBA{4, 5, 6, 255}) ||
            icon.At(2, 31) != (color.RGBA{}) {
            t.Fatalf("incorrect %d-bit icon pixels", test.depth)
        }

        source.resources[resourceID{1, 1}] = file[:len(file) - 1]

        if source.Icon(1) != nil {
            t.Fatalf("accepted truncated %d-bit icon", test.depth)
        }
    }
}

// TestIconArray verifies that later high-color art wins for application
// icons while GPI crops retain their 32-pixel plane. A cyclic directory
// or truncated color plane must leave earlier valid members usable.
func TestIconArray(t *testing.T) {
    const second = 120
    const mask = second + 840
    const pixels = mask + 256
    const largeMask = pixels + 512
    const largePixels = largeMask + 640

    file := make([]byte, largePixels + 40 * 40)

    putIconHeader(file, 32, 4, mask, pixels)
    le.PutUint32(file[6:], second)
    putIconHeader(file[second:], 40, 8, largeMask, largePixels)
    le.PutUint32(file[second + 6:], second)
    copy(file[second + 14 + 58:], []byte{3, 2, 1})

    source := Image{resources: map[resourceID][]byte{{1, 1}: file}}
    large := source.Icon(1)
    small := source.colorIcon(1, true)

    if large == nil ||
        large.Bounds().Dx() != 40 ||
        large.At(0, 0) != (color.RGBA{1, 2, 3, 255}) ||
        small == nil ||
        small.Bounds().Dx() != 32 {
        t.Fatal("incorrect application or pointer plane")
    }

    source.resources[resourceID{1, 1}] = file[:len(file) - 1]

    if fallback := source.Icon(1); fallback == nil || fallback.Bounds().Dx() != 32 {
        t.Fatal("missing fallback for incomplete array member")
    }
}

// putIconHeader writes one bitmap array directory entry with absolute offsets.
func putIconHeader(file []byte, side, depth, mask, pixels int) {
    raw := file[14:]

    copy(file, "BA")
    copy(raw, "CI")
    le.PutUint32(raw[10:], uint32(mask))
    le.PutUint16(raw[18:], uint16(side))
    le.PutUint16(raw[20:], uint16(2 * side))
    copy(raw[32:], "CI")
    le.PutUint32(raw[42:], uint32(pixels))
    le.PutUint16(raw[50:], uint16(side))
    le.PutUint16(raw[52:], uint16(side))
    le.PutUint16(raw[54:], 1)
    le.PutUint16(raw[56:], uint16(depth))
}

// TestDialogIconIsolation changes and clears a program-built dialog's
// pointer while its owner remains accessible from the same PM queue.
func TestDialogIconIsolation(t *testing.T) {
    const (
        dialog     = 740
        appIcon    = 12
        dialogIcon = 16
    )

    m := &Machine{Presentation: newPresentation()}

    m.winDefWindowProc(params{m.frameHWND, wmSetIcon, resourcePointerBase + appIcon})

    owner := *m.Presentation
    m.modal = &modalDialog{owner: &owner, frame: dialog}
    m.clientHWND = dialog

    if m.IconID() != appIcon {
        t.Fatal("program-built frame lost the original icon")
    }

    m.winDefDlgProc(params{dialog, wmSetIcon, resourcePointerBase + dialogIcon})

    if m.IconID() != dialogIcon || owner.IconID() != appIcon {
        t.Fatal("the dialog changed its owner's icon")
    }

    m.winDefDlgProc(params{dialog, wmSetIcon, 0})

    current := m.winDefDlgProc(params{dialog, wmQueryIcon})
    parent := m.winDefWindowProc(params{m.frameHWND, wmQueryIcon})

    if current != 0 || m.IconID() != 0 || parent != resourcePointerBase + appIcon {
        t.Fatal("an explicit clear affected the wrong frame", current, parent)
    }

    m.modal = nil
    m.clientHWND = owner.clientHWND

    if m.IconID() != appIcon {
        t.Fatal("closing the dialog replaced the application icon")
    }
}

// TestIconExtendedHeader checks the two BITMAPFILEHEADER2 records in
// a 40-pel CI resource. Its mask rows are padded to two DWORDs.
func TestIconExtendedHeader(t *testing.T) {
    const (
        side              = 40 // Warp large application icon in pels.
        last              = side - 1
        infoAt            = 14 // Type, size, hotspot and offBits.
        bitsAt            = infoAt - dwordBytes
        planesAt          = infoAt + 3 * dwordBytes
        compressionAt     = planesAt + 2 * wordBytes
        header            = infoAt + extendedHeaderBytes
        maskPalette       = 2 * dwordBytes // Black and white RGB2 entries.
        colorAt           = header + maskPalette
        palette           = colorAt + header
        mask              = palette + maxPaletteEntries * dwordBytes
        half              = side * 2 * dwordBytes
        pixels            = mask + 2 * half
        singlePlane       = 1
        resource          = 1    // RT_POINTER identifier in the synthetic module.
        ink               = 7    // Index with distinct blue, green, red and unused bytes.
        transparentSecond = 0x40 // Leftmost pel occupies bit seven.
        compressed        = 1    // BCA_RLE8 cannot be read as flat rows.
    )

    file := make([]byte, pixels + side * side)
    headerAt := func(offset, height, depth, bits int) {
        raw := file[offset:]

        copy(raw, "CI")
        le.PutUint32(raw[bitsAt:], uint32(bits))
        le.PutUint32(raw[infoAt:], extendedHeaderBytes)
        le.PutUint32(raw[infoAt + dwordBytes:], side)
        le.PutUint32(raw[infoAt + 2 * dwordBytes:], uint32(height))
        le.PutUint16(raw[planesAt:], singlePlane)
        le.PutUint16(raw[planesAt + wordBytes:], uint16(depth))
    }

    headerAt(0, 2 * side, bitmapMono, mask)
    headerAt(colorAt, side, bitmapIndexed, pixels)
    copy(file[palette + ink * dwordBytes:], []byte{3, 2, 1, 4})

    file[mask + half] = transparentSecond
    file[pixels] = ink
    file[pixels + 1] = ink

    source := Image{resources: map[resourceID][]byte{{rtPointer, resource}: file}}
    icon := source.OriginalApplicationIcon()

    if icon == nil || icon.Bounds().Dx() != side ||
        icon.At(0, last) != (color.RGBA{R: 1, G: 2, B: 3, A: byteMask}) ||
        icon.At(1, last) != (color.RGBA{}) {
        t.Fatal("extended color icon lost its RGB2 palette or AND mask")
    }

    if decodeIconFile(file[:len(file) - 1], false) != nil {
        t.Fatal("accepted truncated BITMAPFILEHEADER2 pixels")
    }

    le.PutUint32(file[colorAt + compressionAt:], compressed)

    if source.OriginalApplicationIcon() != nil {
        t.Fatal("accepted compressed pixels as flat rows")
    }
}
