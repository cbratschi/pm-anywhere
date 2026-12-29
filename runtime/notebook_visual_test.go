package pm

import (
    "slices"
    "testing"
)

// notebookTab finds a page's actual label, excluding arrows and folds which
// can have the same target ID. Positions remain in PM client coordinates.
func notebookTab(t *testing.T, m *Machine, item dialogItem, id int) bookTab {
    t.Helper()

    tabs, _ := m.bookLayout(item, m.books[item.Handle])

    for _, tab := range tabs {
        if tab.part == majorTab && tab.page == id {
            return tab
        }
    }

    t.Fatalf("page %d has no visible tab among %+v", id, tabs)

    return bookTab{}
}

// TestNotebookTabContour checks the raised and recessed edge and the exposed
// foot against the two System Properties sheets from Warp 4. The top and
// bottom versions share the same outline and pointer bounds.
func TestNotebookTabContour(t *testing.T) {
    const (
        second    = bookTestFirst + 1
        strip     = 19 // Pels from the first white highlight to the sheet.
        step      = 1  // Raised edge clears the other bevel by one pel.
        leftFoot  = 2  // Filled shoulder extends beyond the tab origin.
        rightFoot = 3
        zoom      = logicalDPI * 3 / 2
    )

    //BKM_SETTABCOLOR specifies the ten automatic high-color entries
    colors := []int{
        0x55dbff, 0x80dbaa, 0x8092ff, 0xd5b6aa, 0xffffaa,
        0xaa92aa, 0xff9255, 0xffdb55, 0xffb6aa, 0xffdbaa,
    }

    if !slices.Equal(tabColors[:], colors) {
        t.Fatalf("unexpected PM automatic palette %#x", tabColors)
    }

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMajor)
    item := m.controls[h].dialogItem
    book := m.books[h]
    book.pages[0].tab = "One"
    book.pages = append(book.pages, bookPage{style: bkaMajor, tab: "Two"})
    book.active = bookTestFirst

    for _, style := range []int{bksTabbedDialog, bksTabbedDialog | bksMajorTabBottom} {
        item.Style = style
        active := notebookTab(t, m, item, bookTestFirst)
        back := notebookTab(t, m, item, second)
        top := item.H - active.y - active.h
        edge, direction := top, step

        if style & bksMajorTabBottom != 0 {
            edge, direction = top + active.h - step, -step
        }

        view := ClientView{Width: item.W, Height: item.H}

        m.drawBook(&view, item, book)

        pixels := view.ControlLayer(logicalDPI)
        middle := back.x + back.w / 2

        if pixels == nil || active.h != strip ||
            pixels.RGBAAt(active.x + active.w / 2, edge) != rasterColor(scrollHighlight) ||
            pixels.RGBAAt(middle, edge + direction) != rasterColor(scrollHighlight) ||
            pixels.RGBAAt(middle, edge) == rasterColor(scrollHighlight) ||
            m.tabHit(item, back, middle, item.H - 1 - edge) {
            t.Fatalf("wrong raised or recessed edge at y=%d for %+v and %+v", edge, active, back)
        }

        for row, inset := range []int{0, 1, 1, 2, 3} {
            y := edge + direction * (strip + row)
            left := active.x - leftFoot + inset
            right := active.x + active.w + rightFoot - inset

            for _, x := range []int{left - 1, left, right - 1, right} {
                if m.tabHit(item, active, x, item.H - 1 - y) != (x >= left && x < right) {
                    t.Fatalf("wrong hit at (%d,%d), expected [%d,%d)", x, y, left, right)
                }
            }

            if pixels.RGBAAt(left, y) != rasterColor(colors[0]) ||
                pixels.RGBAAt(right - 1, y) != rasterColor(colors[0]) {
                t.Fatalf("missing colored shoulder on row %d of %+v", row, active)
            }
        }

        high := view.ControlLayer(zoom)
        x := textPixel(active.x, zoom)
        y := textPixel(edge + direction * strip, zoom)

        if high == nil || high.RGBAAt(x, y) != rasterColor(colors[0]) {
            t.Fatalf("missing scaled shoulder at %d dpi", zoom)
        }
    }
}

// TestNotebookTabBitmap uses an actual memory DC and a bottom-up GPI upload.
// The two-dimensional corner pattern must survive both page orientations,
// the bound theme, and a later guest paint of the same HBITMAP.
func TestNotebookTabBitmap(t *testing.T) {
    const (
        zoom  = logicalDPI * 3 / 2
        pixel = 1 // First or last physical pel inside the tab.
        bound = 0 // Default notebook without BKS_TABBEDDIALOG.
        minor = bookTestFirst + 1
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMajor)
    item := m.controls[h].dialogItem
    book := m.books[h]
    book.active = bookTestFirst
    ps, bitmap := bitmapTestSpace(t, m, bitmapBGR)

    bitmapTestFormat(m, bitmapTestWidth, bitmapTestHeight, bitmapBGRX)
    m.words(bitmapTestPixels,
        bitmapTestBlue, bitmapTestBlue, rgbMask, rgbMask,
        bitmapTestBlack, bitmapTestBlack, bitmapTestBlack, bitmapTestBlack,
        bitmapTestRed, bitmapTestRed, bitmapTestGreen, bitmapTestGreen,
    )

    upload := func() {
        t.Helper()

        rows := callOrdinal(
            t,
            m,
            "PMGPI.602",
            ps,
            firstScan,
            bitmapTestHeight,
            bitmapTestPixels,
            bitmapTestInfo,
        )

        if rows != bitmapTestHeight {
            t.Fatalf("uploaded %d rows to the tab bitmap", rows)
        }
    }

    upload()

    if m.send(h, bkmSetTabBitmap, bookTestFirst, bitmap) != pmTrue ||
        m.send(h, bkmSetDimensions, registryWidth | registryHeight << wordBits, bkaMajorTab) != pmTrue {
        t.Fatal("failed to associate a tab bitmap and dimensions")
    }

    for _, style := range []int{bksTabbedDialog, bksTabbedDialog | bksMajorTabBottom, bound} {
        item.Style = style
        tab := notebookTab(t, m, item, bookTestFirst)
        rect := tab.tabInterior(item.H, style != bound)
        view := ClientView{Width: item.W, Height: item.H}

        m.drawBook(&view, item, book)

        if len(view.Runs) != 0 || rect.Dx() <= bitmapTestWidth || rect.Dy() <= bitmapTestHeight {
            t.Fatalf("bitmap acquired a text label or failed to stretch in %+v", tab)
        }

        for _, dpi := range []int{logicalDPI, zoom, maxControlDPI} {
            pixels := view.ControlLayer(dpi)
            x, y := textPixel(rect.Min.X, dpi), textPixel(rect.Min.Y, dpi)
            right, bottom := textPixel(rect.Max.X, dpi) - pixel, textPixel(rect.Max.Y, dpi) - pixel

            if pixels == nil || pixels.RGBAAt(x, y) != rasterColor(bitmapTestRed) ||
                pixels.RGBAAt(right, y) != rasterColor(bitmapTestGreen) ||
                pixels.RGBAAt(x, bottom) != rasterColor(bitmapTestBlue) ||
                pixels.RGBAAt(right, bottom) != rasterColor(rgbMask) ||
                pixels.RGBAAt(x - pixel, y) == rasterColor(bitmapTestRed) {
                t.Fatalf("HBITMAP lost its corners or covered the bevel at %d dpi on %+v", dpi, tab)
            }
        }
    }

    //a minor page with a separate bitmap must not disappear because both
    //major and minor text labels are empty
    if m.send(h, bkmSetTabBitmap, bookTestFirst, nullHandle) != pmTrue ||
        m.send(h, bkmInsertPage, bookTestNoPage, bkaMinor | bkaLast << wordBits) != minor {
        t.Fatal("failed to prepare a bitmap-only minor page")
    }

    m.words(bitmapTestOut, bookTestBytes, bfaMinorTabBitmap)
    m.words(bitmapTestOut + bpiMinorBitmap, bitmap)

    if m.send(h, bkmSetPageInfo, minor, bitmapTestOut) != pmTrue {
        t.Fatal("BKM_SETPAGEINFO lost the minor HBITMAP")
    }

    book.active = minor
    tab := notebookTab(t, m, item, minor)
    rect := tab.tabInterior(item.H, false)
    before := ClientView{Width: item.W, Height: item.H}
    after := ClientView{Width: item.W, Height: item.H}

    m.drawBook(&before, item, book)
    m.write(bitmapTestPixels, make([]byte, bitmapTestWidth * bitmapTestHeight * dwordBytes))
    upload()
    m.drawBook(&after, item, book)

    x, y := rect.Min.X, rect.Min.Y

    if before.ControlLayer(logicalDPI).RGBAAt(x, y) != rasterColor(bitmapTestRed) ||
        after.ControlLayer(logicalDPI).RGBAAt(x, y) != rasterColor(bitmapTestBlack) ||
        m.send(h, bkmQueryTabBitmap, minor, nullPointer) != bitmap {
        t.Fatal("the bitmap reference or the previous immutable frame changed")
    }
}

// TestNotebookTabAttributes distinguishes tab styles from empty or repeated
// labels. Only a bound book shows minor tabs. Untabbed pages remain reachable
// through page turns and must never manufacture a blank major tab.
func TestNotebookTabAttributes(t *testing.T) {
    const (
        bound    = 0 // Default bound notebook.
        untabbed = 0 // No BKA_MAJOR or BKA_MINOR attribute.
        minor    = bookTestFirst + 1
        next     = minor + 1
        flags    = kcVirtualKey | singleKey
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, untabbed)
    book := m.books[h]
    item := m.controls[h].dialogItem
    book.pages = append(book.pages, bookPage{style: bkaMinor}, bookPage{style: bkaMinor})
    book.active = bookTestFirst
    book.width, book.height = registryWidth, registryHeight

    tabs, _ := m.bookLayout(item, book)

    if slices.ContainsFunc(tabs, func(tab bookTab) bool { return tab.part == majorTab }) {
        t.Fatal("a new notebook added a tab without BKA_MAJOR")
    }

    item.Style = bound
    m.values[pair{h, qwlStyle}] = wsVisible | bound
    book.active = minor
    m.focus = h

    notebookTab(t, m, item, minor)
    notebookTab(t, m, item, next)
    m.send(h, wmChar, flags, vkRight << wordBits)

    if book.active != minor || book.cursorPage(false) != next {
        t.Fatal("a repeated minor label incorrectly merged the two minor pages")
    }

    m.send(h, wmChar, flags, vkSpace << wordBits)

    if book.active != next {
        t.Fatal("Space did not accept the selected minor tab")
    }
}
