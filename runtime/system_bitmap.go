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
// bitmap range. The check box atlas currently provides only header metrics.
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

        if kind != checkBoxes {
            glyph := systemBitmapGlyph(kind)
            size := glyph.Bounds().Size()

            if !m.canStoreBitmap(size.X, size.Y) {
                return m.pmFailure(pmerrHeapExhausted)
            }

            m.bitmaps[handle] = glyph
            m.bitmapDepths[handle] = bitmapMono
        }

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
