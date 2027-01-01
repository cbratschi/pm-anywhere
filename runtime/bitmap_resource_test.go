package pm

import (
    "bytes"
    "image"
    "testing"
)

// coreFixture creates a three-pel-wide OS/2 BITMAPFILEHEADER with two
// bottom-up scan lines, deliberately nonzero padding and a BGR palette.
func coreFixture(depth int) []byte {
    const (
        header = 26 // BITMAPFILEHEADER including the 12-byte BITMAPINFOHEADER.
        triple = 3  // Bytes per RGB entry, blue first.
        width  = 3
        height = 2
        stride = 4 // Each fixture row fits in a single DWORD.
    )

    rows := map[int][]byte{
        bitmapMono:    {0xa0, 0xaa, 0xaa, 0xaa, 0x40, 0xbb, 0xbb, 0xbb},
        bitmapVGA:     {0x10, 0x10, 0xaa, 0xaa, 0x01, 0x00, 0xbb, 0xbb},
        bitmapIndexed: {1, 0, 1, 0xaa, 0, 1, 0, 0xbb},
    }
    start := header + (1 << depth) * triple
    raw := make([]byte, start + height * stride)

    copy(raw, "BM")
    le.PutUint32(raw[wordBytes:], uint32(len(raw)))
    le.PutUint32(raw[iconBitsAt:], uint32(start))
    copy(raw[iconInfoAt:], []byte{12, 0, 0, 0, width, 0, height, 0, 1, 0, byte(depth), 0})
    copy(raw[header:], []byte{0, 0, 0, 0xa2, 0x7b, 0x13})
    copy(raw[start:], rows[depth])

    return raw
}

// TestCoreResourceScans exercises the LX import and the PM control decoder
// with identical data. An unsupported palette must not consume a handle.
func TestCoreResourceScans(t *testing.T) {
    const (
        resource   = 71 // Arbitrary resource ordinal in the main module.
        natural    = 0  // Use the original dimensions in GpiLoadBitmap.
        ink        = 0x137ba2
        planeField = 22 // BITMAPFILEHEADER.bmp.cPlanes.
    )

    m := newAPIMachine(t)
    key := resourceID{rtBitmap, resource}
    expected := []byte{0, 1, 0, 1, 0, 1}

    for _, depth := range []int{bitmapMono, bitmapVGA, bitmapIndexed} {
        raw := coreFixture(depth)

        m.Image.resources = map[resourceID][]byte{key: raw}

        handle := callOrdinal(t, m, "PMGPI.399", m.clientHWND, nullHandle, resource, natural, natural)

        if handle == nullHandle || m.bitmapDepth(handle) != depth {
            t.Fatalf("could not load %d-bit core bitmap", depth)
        }

        for _, bitmap := range []image.Image{m.bitmaps[handle], resourceBitmap(raw)} {
            pixels, ok := bitmap.(*image.Paletted)

            if !ok || !bytes.Equal(pixels.Pix, expected) || packedRGB(pixels.At(1, 0)) != ink {
                t.Fatalf("incorrect indices or BGR color for %d-bit core bitmap", depth)
            }
        }

        count := len(m.bitmaps)
        extraPlane := bytes.Clone(raw)
        overlap := bytes.Clone(raw)

        le.PutUint16(extraPlane[planeField:], 2)
        le.PutUint32(overlap[iconBitsAt:], uint32(planeField))

        for _, invalid := range [][]byte{raw[:iconInfoAt], raw[:len(raw) - 1], extraPlane, overlap} {
            if m.storeImage(invalid) != nullHandle || resourceBitmap(invalid) != nil || len(m.bitmaps) != count {
                t.Fatalf("accepted malformed %d-bit core bitmap", depth)
            }
        }
    }
}

// TestStaticBitmapOrdinal checks that SS_BITMAP loads binary resource IDs
// from its template module and uses the native dimensions of the picture.
func TestStaticBitmapOrdinal(t *testing.T) {
    const (
        itemBytes  = 30            // Packed DLGTITEM without any trailing text.
        textLength = 4 * wordBytes // cchText follows status, children and class.
        textOffset = textLength + wordBytes
        width      = 3 // Dimensions of coreFixture in pels.
        height     = 2
    )

    m := moduleResources(t)
    module := m.Image.libraries[0].image
    item := dialogItem{ID: moduleDlgButton, Class: wcStatic, Style: wsVisible | ssBitmap}
    template := registryDialog([]dialogItem{item}, wsVisible)
    ordinal := []byte{0xff, moduleResourceID, 0}
    at := len(template) - itemBytes

    le.PutUint16(template[at + textLength:], uint16(len(ordinal)))
    le.PutUint16(template[at + textOffset:], uint16(len(template)))

    template = append(template, ordinal...)

    le.PutUint16(template, uint16(len(template)))

    module.resources[resourceID{rtDialog, registryDialogID}] = template
    module.resources[resourceID{rtBitmap, moduleResourceID}] = coreFixture(bitmapIndexed)

    root := callOrdinal(t, m, "PMWIN.924", hwndDesktop, hwndDesktop, nullPointer, firstDLLHandle, registryDialogID)
    handle := m.children[pair{root, item.ID}]
    control, ok := m.activeDialogItem(handle)

    if !ok || control.icon == nil || control.W != width || control.H != height || m.titles[handle] != "" {
        t.Fatalf("SS_BITMAP did not use the module artwork and dimensions: %+v", control)
    }
}

// TestChoiceSheetCopies checks the OS/2 row orientation and independent
// copies. A source-only blit of either check cell must yield WC_BUTTON pels.
func TestChoiceSheetCopies(t *testing.T) {
    const (
        columns  = 4
        rows     = 3
        checkRow = 2 // Top row in bottom-up PM coordinates.
    )

    m := newAPIMachine(t)
    first := m.winGetSysBitmap(params{hwndDesktop, sbmpCheckBoxes})
    second := m.winGetSysBitmap(params{hwndDesktop, sbmpCheckBoxes})
    sheet := m.bitmaps[first]
    other := m.bitmaps[second]

    if first == second || sheet == nil || other == nil || sheet == other || m.bitmapDepth(first) != bitmapVGA ||
        sheet.Bounds().Size() != image.Pt(columns * choiceSide, rows * choiceSide) {
        t.Fatal("invalid SBMP_CHECKBOXES copies")
    }

    for column, state := range []int{unchecked, checked} {
        view := &ClientView{Width: choiceSide, Height: choiceSide}
        expected := image.NewRGBA(image.Rect(0, 0, choiceSide, choiceSide))

        view.fillControl(0, 0, choiceSide, choiceSide, m.controlFace())
        view.choiceButton(0, 0, choiceSide, bsCheckbox, state, false)
        view.PaintAtDPI(expected, logicalDPI)

        origin := image.Pt(column * choiceSide, checkRow * choiceSide)
        cell := bitmapRows(expected.Bounds().Add(origin), sheet.Bounds().Dy())

        for y := range choiceSide {
            for x := range choiceSide {
                if packedRGB(sheet.At(cell.Min.X + x, cell.Min.Y + y)) != packedRGB(expected.At(x, y)) {
                    t.Fatalf("choice state %d differs from WC_BUTTON at %d,%d", state, x, y)
                }
            }
        }
    }
}
