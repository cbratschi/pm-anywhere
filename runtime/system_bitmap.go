package pm

import (
    "image"
    "image/draw"
)

// firstSystemCopy reserves the low byte of the system bitmap range for
// internal artwork IDs. Repeated lookups cannot exhaust the HWND serial.
const firstSystemCopy = systemBitmapBase + (1 << byteBits)

// systemGlyph marks a pristine system bitmap. The first modification through
// GPI replaces this read-only image with an ordinary writable bitmap.
type systemGlyph struct {
    image.Image
}

// releasedSystemBitmap reports whether an HBITMAP in the copy range has
// no live system allocation. Other bitmap and pointer handles are unrelated.
func (m *Machine) releasedSystemBitmap(handle int) bool {
    return handle >= firstSystemCopy && handle < firstSystemCopy + maxBitmaps &&
        m.services.bitmapCopies[handle] == nullHandle
}

// copySystemBitmap allocates an independent guest handle in the system
// bitmap range. The color choice sheet and monochrome glyphs share the same
// storage limit and can be selected into a memory presentation space.
func (m *Machine) copySystemBitmap(kind int) int {
    s := &m.services

    if len(s.bitmapCopies) >= maxBitmaps {
        return m.pmFailure(pmerrHeapExhausted)
    }

    if s.bitmapCopies == nil {
        s.bitmapCopies = make(map[int]int)
    }

    for range maxBitmaps {
        handle := firstSystemCopy + s.bitmapSlot
        s.bitmapSlot = (s.bitmapSlot + 1) % maxBitmaps

        if s.bitmapCopies[handle] != nullHandle {
            continue
        }

        var pixels image.Image

        depth := bitmapMono

        if kind == checkBoxes {
            pixels = m.choiceSheet()
            depth = bitmapVGA
        } else {
            pixels = systemBitmapGlyph(kind)
        }

        size := pixels.Bounds().Size()

        if !m.canStoreBitmap(size.X, size.Y) {
            return m.pmFailure(pmerrHeapExhausted)
        }

        m.bitmaps[handle] = pixels
        m.bitmapDepths[handle] = depth
        s.bitmapCopies[handle] = kind

        return handle
    }

    return m.pmFailure(pmerrHeapExhausted)
}

// systemBitmapGlyph draws a logical-size monochrome source for normal GPI
// operations. Tree strokes are in bottom-left coordinates. The arrow uses
// the same top-left coordinates and scan lines as the scalable control.
func systemBitmapGlyph(kind int) systemGlyph {
    side := treeBitmapSize

    if kind == comboDown {
        side = comboCell
    }

    dst := image.NewRGBA(image.Rect(0, 0, side, side))

    draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)

    if kind == comboDown {
        arrow := systemArrow(side / 2, side / 2, true, false, false)

        arrow.paintArrow(dst, logicalDPI)

        return systemGlyph{dst}
    }

    //the two signs share their frame and horizontal stem
    stroke := func(rect image.Rectangle) {
        rect.Min.Y, rect.Max.Y = side - rect.Max.Y, side - rect.Min.Y

        draw.Draw(dst, rect, image.Black, image.Point{}, draw.Src)
    }

    for _, frame := range treeFrame {
        stroke(frame)
    }

    if kind == treePlus {
        stroke(treePlusStem)
    }

    return systemGlyph{dst}
}

// choiceSheet draws SBMP_CHECKBOXES with the WC_BUTTON renderer. From
// the top, the rows contain boxes, radios and three-state indicators.
// Columns pair normal and selected states, first raised and then pressed.
// GPI converts its bottom-left source coordinates when reading the sheet.
func (p *Presentation) choiceSheet() *image.RGBA {
    const (
        boxRow = iota
        radioRow
        mixedRow
        rowCount
    )

    columns := [...]int{unchecked, checked, unchecked, checked}
    sheet := image.NewRGBA(image.Rect(0, 0, len(columns) * choiceSide, rowCount * choiceSide))
    face := image.NewUniform(rasterColor(p.controlFace()))

    draw.Draw(sheet, sheet.Bounds(), face, image.Point{}, draw.Src)

    for row := range rowCount {
        const pressedColumn = 2 // First of the two depressed variants.

        for column, state := range columns {
            glyph := choiceIndicator{
                radio: row == radioRow,
                state: state,
                ink:   pmColor(clrBlack),
                dark:  pmColor(sysClrButtonDark),
                light: pmColor(sysClrButtonLight),
            }

            if column >= pressedColumn {
                glyph.light, glyph.dark = glyph.dark, glyph.light
            }

            if row == mixedRow && state == checked {
                glyph.state = mixed
            }

            start := image.Pt(column * choiceSide, row * choiceSide)
            end := start.Add(image.Pt(choiceSide, choiceSide))

            glyph.draw(sheet, image.Rectangle{Min: start, Max: end}, start, end, logicalDPI)
        }
    }

    return sheet
}
