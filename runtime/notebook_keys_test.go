package pm

import (
    "slices"
    "testing"
)

// TestNotebookCursor distinguishes the top page from the keyboard cursor
// and verifies page turns, scrolling, mnemonics and presentation parameters.
func TestNotebookCursor(t *testing.T) {
    const (
        minor   = bookTestFirst + 1
        second  = minor + 1
        last    = second + 1
        title   = "Screen"
        status  = "Page 1 of 2"
        flags   = kcVirtualKey | singleKey
        altPage = flags | kcAlt
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMajor | bkaStatusTextOn)
    book := m.books[h]
    item := m.controls[h].dialogItem

    m.write(bookTestMajor, []byte("~Screen\x00"))
    m.write(bookTestText, []byte(status + "\x00"))

    if m.send(h, bkmSetTabText, bookTestFirst, bookTestMajor) != pmTrue ||
        m.send(h, bkmSetStatusLineText, bookTestFirst, bookTestText) != pmTrue {
        t.Fatal("the title or status was rejected")
    }

    book.pages = append(book.pages,
        bookPage{style: bkaMinor, tab: "Details"},
        bookPage{style: bkaMajor, tab: "~Other"},
        bookPage{style: bkaMajor, tab: "~Last"},
    )
    book.active = bookTestFirst
    m.focus = h
    m.windows.parameters = map[pair][]byte{
        {h, ppForegroundColor}:       le.AppendUint32(nil, bitmapTestGreen),
        {h, ppHiliteBackgroundColor}: le.AppendUint32(nil, bitmapTestRed),
    }

    key := func(state, vk, sheet, cursor int) {
        t.Helper()

        m.send(h, wmChar, state, vk << wordBits)

        if book.active != sheet || book.cursorPage(true) != cursor {
            t.Fatalf(
                "VK %d changed sheet/cursor to %d/%d, want %d/%d",
                vk,
                book.active,
                book.cursorPage(true),
                sheet,
                cursor,
            )
        }
    }

    key(flags, vkLeft, bookTestFirst, bookTestFirst)
    key(flags | kcKeyUp, vkRight, bookTestFirst, bookTestFirst)
    key(flags, vkRight, bookTestFirst, second)

    other := notebookTab(t, m, item, second)
    view := ClientView{Width: item.W, Height: item.H}

    m.drawBook(&view, item, book)

    cursorOnOther := false
    mnemonic := false

    var heading, label, detail TextRun

    for _, run := range view.Runs {
        if run.Text == title {
            if run.Y < other.h {
                label = run
            } else {
                heading = run
            }
        }

        if run.Text == status {
            detail = run
        }
    }

    for _, mark := range view.Marks {
        if mark.Dotted && mark.RGB == bitmapTestRed {
            if mark.X < other.x || mark.X >= other.x + other.w {
                t.Fatal("cursor followed the active page instead of the arrow key")
            }

            cursorOnOther = true
        }

        if mark.X == label.X && mark.W == label.Font.Metrics().Width("S") &&
            mark.Y > label.Y && mark.Y < other.h && mark.RGB == label.RGB() {
            mnemonic = true
        }
    }

    if !cursorOnOther || !mnemonic || !label.Font.Bold || !heading.Font.Bold ||
        detail.Text != status || detail.Font.Bold || detail.RGB() != bitmapTestGreen ||
        detail.X <= heading.X + heading.Width() || heading.Y != detail.Y {
        t.Fatal("the current heading, status, cursor or mnemonic is missing")
    }

    key(flags, vkEnter, second, second)
    key(flags, vkUp, second, bookTestFirst)
    key(flags, vkSpace, bookTestFirst, bookTestFirst)
    key(altPage, vkPageDown, minor, bookTestFirst)
    key(flags, vkPageDown, second, second)
    key(altPage, vkPageUp, minor, bookTestFirst)
    key(flags, vkEnd, last, last)
    key(flags, vkDown, last, last)
    key(flags, vkHome, bookTestFirst, bookTestFirst)

    m.send(h, wmChar, kcChar | singleKey, 'o')

    if book.active != second {
        t.Fatal("lowercase mnemonic did not select the marked page")
    }

    m.send(h, wmChar, kcChar | kcShift | singleKey, 'S')

    if book.active != bookTestFirst {
        t.Fatal("uppercase mnemonic did not select the marked page")
    }

    //only a single full-length label and the adjacent navigation arrows fit
    item.W = registryWidth + registryHeight
    book.reveal = true

    for _, page := range []int{bookTestFirst, second, last} {
        if page != bookTestFirst {
            key(flags, vkRight, bookTestFirst, page)
        }

        notebookTab(t, m, item, page)

        tabs, _ := m.bookLayout(item, book)
        previous := slices.ContainsFunc(tabs, func(tab bookTab) bool {
            return tab.part == scrollTabs && tab.section < book.first
        })
        next := slices.ContainsFunc(tabs, func(tab bookTab) bool {
            return tab.part == scrollTabs && tab.section > book.first
        })

        if previous != (page != bookTestFirst) || next != (page != last) {
            t.Fatalf("wrong scroll targets at %d: %+v", page, tabs)
        }
    }

    key(flags, vkNewline, last, last)
}

// TestNotebookDemoInput drives the PMApp subclass without assigning focus
// or sending a synthetic BKM_TURNTOPAGE. The guest reports actual loads.
func TestNotebookDemoInput(t *testing.T) {
    const (
        second = bookTestFirst + 1
        third  = second + 1
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMBOOK")
    view := m.Canvas()

    var item dialogItem

    for _, control := range m.clientItems() {
        if control.Class == wcNotebook {
            item = control

            break
        }
    }

    if item.Handle == nullHandle {
        t.Fatal("the PMBOOK notebook is missing")
    }

    point := func(id int) (int, int) {
        t.Helper()

        tab := notebookTab(t, m, item, id)

        return tab.x + tab.w / 2, view.Height - tab.y - tab.h / 2
    }

    m.PressButton(point(second))

    if err := m.Click(point(third)); err != nil {
        t.Fatal(err)
    }

    _, pending := notebookDemoHandles(t, notebookReport(t, m), bookTestFirst)

    if pending != nullHandle {
        t.Fatal("a cross-tab release accepted the press")
    }

    clickTrace(t, m, "Now")

    if m.focus != item.Handle {
        t.Fatal("the tab click did not transfer PM focus")
    }

    if err := m.Key(noCharacter, vkRight, noModifiers); err != nil {
        t.Fatal(err)
    }

    _, pending = notebookDemoHandles(t, notebookReport(t, m), bookTestFirst)

    if pending != nullHandle {
        t.Fatal("cursor movement created the deferred dialog")
    }

    if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil {
        t.Fatal(err)
    }

    rows := notebookReport(t, m)
    _, later := notebookDemoHandles(t, rows, second)

    if later == nullHandle || rows[bookDemoEvents] != "Pending 2 Init 2 Selected 2" {
        t.Fatal("the pending and selected notifications failed to bracket initialization")
    }

    clickTrace(t, m, "Close")

    if !m.Stopped() {
        t.Fatal("the notebook consumed the Close button")
    }
}
