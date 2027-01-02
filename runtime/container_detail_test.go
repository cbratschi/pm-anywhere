package pm

import (
    "slices"
    "testing"
)

// TestContainerDetailColumns exercises mixed FIELDINFO types with plain
// left-aligned titles, a hidden field and an explicit right-aligned width.
func TestContainerDetailColumns(t *testing.T) {
    const (
        first      = rasterPage
        hidden     = first + fieldBytes
        count      = hidden + fieldBytes
        record     = count + fieldBytes
        text       = record + recordCoreSize + 2 * dwordBytes
        capacity   = 64 // ASCIIZ bytes reserved for each fixture label.
        value      = text + capacity
        heading    = value + capacity
        label      = "Document"
        name       = "A long name"
        number     = "4294967295" // ULONG with every bit set.
        cfaLeft    = 1            // flTitle need not contain CFA_STRING.
        fixedWidth = 128          // Wider than the value so right alignment is observable.
        width      = 480          // Room for both columns without a divider.
        height     = 120
    )

    m := newRasterMachine(t, width, height)
    h := m.next()
    view := &containerView{
        fields:     []int{first, hidden, count},
        records:    []int{record},
        attributes: cvDetail | caDetailViewTitles,
    }
    m.containers = map[int]*containerView{h: view}

    m.putText(text, label, capacity)
    m.putText(value, name, capacity)
    m.putText(heading, "Bytes", capacity)
    m.words(first, fieldBytes, cfaString, cfaLeft, text, recordCoreSize)
    m.words(hidden, fieldBytes, cfaInvisible, cfaLeft, text, recordCoreSize)
    m.words(count, fieldBytes, cfaRight | cfaULong, cfaLeft, heading, recordCoreSize + dwordBytes)
    m.words(count + fieldWidthAt, fixedWidth)
    m.words(record + recordCoreSize, value, dwordMask)

    m.refreshContainer(view)

    if !slices.Equal(view.headings, []string{label, "Bytes"}) || len(view.rows) != 1 ||
        !slices.Equal(view.rows[0], []string{name, number}) {
        t.Fatalf("unexpected visible columns %q, %q", view.headings, view.rows)
    }

    canvas := &ClientView{}
    item := dialogItem{Handle: h, W: width, H: height}

    m.drawContainer(canvas, item, 0, 0)

    document, foundName := stripCaption(canvas, name)
    title, foundHeading := stripCaption(canvas, "Bytes")
    size, foundSize := stripCaption(canvas, number)

    if !foundName || !foundHeading || !foundSize || size.Left() <= title.Left() ||
        document.Width() < document.Font.Metrics().Width(name) ||
        document.Left() + document.Width() > title.Left() ||
        size.Left() + size.Width() > title.Left() + fixedWidth {
        t.Fatalf("detail text clipped, overlapping or incorrectly aligned: %v", canvas.Runs)
    }

    //a stale title pointer on the first visible column leaves its data readable
    m.words(first + fieldTitleDataAt, m.addressLimit())

    m.refreshContainer(view)

    if view.headings[0] != "" || view.rows[0][0] != name {
        t.Fatal("failed title lookup changed the data row")
    }
}

// TestContainerCalendar decodes CDATE and CTIME inline. The selected OS/2
// locale controls the order and punctuation of the date.
func TestContainerCalendar(t *testing.T) {
    const (
        record      = rasterPage
        dateOffset  = recordCoreSize
        clockOffset = dateOffset + dwordBytes
    )

    m := newAPIMachine(t)
    date := detailColumn{data: cfaDate, offset: dateOffset}
    clock := detailColumn{data: cfaTime, offset: clockOffset}

    //PMSTDDLG.H defines day, month, little-endian year and a separate CTIME
    m.write(record + dateOffset, []byte{29, 2, 0xd0, 0x07, 17, 4, 9, 0})

    for locale, want := range map[string]string{"en_US": "02/29/2000", "de_CH": "29.02.2000"} {
        m.nls.fallback = makeGuestLocale(locale)

        if got := m.detailCell(record, date); got != want {
            t.Errorf("%s date %q, expected %q", locale, got, want)
        }
    }

    if got := m.detailCell(record, clock); got != "17:04:09" {
        t.Fatalf("time %q", got)
    }
}
