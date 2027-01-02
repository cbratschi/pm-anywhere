package pm

import (
    "fmt"
    "strconv"

    "pmanywhere/internal/pmfont"
)

// FIELDINFO uses the 32-bit PMSTDDLG.H layout. The optional bitmap flag on
// flTitle overrides the normal string title independently of flData.
const (
    fieldDataAt      = dwordBytes
    fieldTitleAt     = 2 * dwordBytes
    fieldTitleDataAt = 3 * dwordBytes
    fieldOffsetAt    = 4 * dwordBytes
    fieldNext        = 6 * dwordBytes // FIELDINFO.pNextFieldInfo.
    fieldWidthAt     = 7 * dwordBytes
    fieldBytes       = 8 * dwordBytes // sizeof(FIELDINFO).

    cfaRight        = 0x0002  // CFA_RIGHT
    cfaCenter       = 0x0004  // CFA_CENTER
    cfaInvisible    = 0x0040  // CFA_INVISIBLE
    cfaBitmapOrIcon = 0x0100  // CFA_BITMAPORICON
    cfaString       = 0x0800  // CFA_STRING
    cfaDate         = 0x2000  // CFA_DATE
    cfaTime         = 0x4000  // CFA_TIME
    cfaULong        = 0x20000 // CFA_ULONG

    decimalFieldBase = 10                        // CFA_ULONG is an unsigned decimal string.
    detailPadding    = 3                         // Pels between the text strip and each vertical edge.
    automaticField   = 0                         // Zero cxWidth requests a content-sized column.
    maxFieldOffset   = wordMask + 1 - dwordBytes // Last complete cell in a 64 KiB record.
)

// detailColumn holds the display information needed after guest code yields.
// The title and the record cells can request different text alignment.
type detailColumn struct {
    data, title int
    offset      int // Byte offset from the record's base address.
    width       int // Requested logical pels or automaticField.
}

// containerString accepts a bounded guest ASCIIZ string. A missing or stale
// optional title must not make a paint operation read unmapped memory.
func (m *Machine) containerString(address int) string {
    if address == nullPointer {
        return ""
    }

    data, terminated, valid := m.unicodeUnits(address, maxGuestText, singleUnit)

    if !valid || !terminated {
        return ""
    }

    return decode(data[:len(data) - singleUnit])
}

// readDetailColumn saves a visible column and its title. A hidden field
// remains in the control's query chain without occupying any display width.
func (m *Machine) readDetailColumn(view *containerView, field int) {
    if !m.guestBuffer(field, fieldBytes, readAccess) {
        return
    }

    column := detailColumn{
        data:   m.word(field + fieldDataAt),
        title:  m.word(field + fieldTitleAt),
        offset: m.word(field + fieldOffsetAt),
        width:  min(m.word(field + fieldWidthAt), maxSurfaceAxis),
    }

    if column.data & cfaInvisible != 0 {
        return
    }

    caption := ""

    if column.title & cfaBitmapOrIcon == 0 {
        caption = m.containerString(m.word(field + fieldTitleDataAt))
    }

    view.columns = append(view.columns, column)
    view.headings = append(view.headings, caption)
}

// detailCell snapshots the display value of one field. PSZ is indirect.
// ULONG, CDATE and CTIME are packed inline, each occupying one DWORD.
func (m *Machine) detailCell(record int, column detailColumn) string {
    if column.offset > maxFieldOffset || column.offset > m.addressLimit() - record - dwordBytes {
        return ""
    }

    at := record + column.offset

    if !m.guestBuffer(at, dwordBytes, readAccess) {
        return ""
    }

    switch {
        case column.data & cfaString != 0:
            return m.containerString(m.word(at))

        case column.data & cfaULong != 0:
            return strconv.FormatUint(uint64(uint32(m.word(at))), decimalFieldBase)

        case column.data & cfaDate != 0:
            //CDATE stores a day byte, a month byte and a little-endian year word
            date := m.read(at, dwordBytes)
            day, month := date[0], date[1]
            year := le.Uint16(date[2:])
            locale := m.localeFor(nullHandle)
            separator := locale.dateSeparator()

            if locale.country == countryUS {
                day, month = month, day
            }

            return fmt.Sprintf("%02d%s%02d%s%04d", day, separator, month, separator, year)

        case column.data & cfaTime != 0:
            //CTIME stores hours, minutes and seconds followed by one reserved byte
            clock := m.read(at, dwordBytes)

            return fmt.Sprintf("%02d:%02d:%02d", clock[0], clock[1], clock[2])
    }

    return ""
}

// detailWidth honors a guest-specified width. Otherwise measure the actual
// heading and cells, including the overhang used for high-density glyphs.
func (c *containerView) detailWidth(index int, column detailColumn, face pmfont.Face) int {
    if column.width != automaticField {
        return column.width
    }

    metrics := face.Metrics()
    width := metrics.Width(c.headings[index])

    for _, row := range c.rows {
        width = max(width, metrics.Width(row[index]))
    }

    left, right := face.Overhang()

    return width + left + right + 2 * detailPadding
}

// detailRun aligns the visible strip in a clipped column. A long value
// starts at the left inset so it cannot overwrite a neighboring cell.
func detailRun(run TextRun, flags, width int) TextRun {
    //clip each field to its column without changing other records' fonts
    run.X += detailPadding
    run.clipWidth = max(minCellClip, width - 2 * detailPadding)
    space := run.clipWidth - run.Width()

    switch {
        case flags & cfaRight != 0:
            run.X += space

        case flags & cfaCenter != 0:
            run.X += space / 2
    }

    return run
}
