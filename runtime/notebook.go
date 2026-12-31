package pm

import "strings"

// notebook tracks WC_NOTEBOOK page IDs and the topmost page.
type notebook struct {
    original      pair // Original notebook dimensions before fitting the child pages.
    client        pair // Dialog dimensions from the guest template.
    first         int  // First visible major tab when the strip overflows.
    reveal        bool // Scroll the newly selected page or cursor into view.
    cursor        int  // One-based keyboard selection, independent of the top page.
    pages         []bookPage
    active        int         // One-based page ID, or zero before the first selection.
    colors        map[int]int // Presentation colors by BKA selector.
    handle, id    int
    width, height int // Tab dimensions in logical pixels.
}

// bookPage binds the guest's tab and status labels to its child dialog.
type bookPage struct {
    window, style, data      int
    original                 *pair       // Natural extent before BKA_AUTOPAGESIZE, even if initially empty.
    dialog                   *bookDialog // Pending template released before WM_INITDLG.
    tab, status              string      // Primary label, using the major one when both tabs exist.
    minorTab                 string      // Distinct minor label on a page with both tab attributes.
    majorBitmap, minorBitmap int         // Guest-owned HBITMAPs, never copied or deleted here.
}

// tabBitmap selects the HBITMAP for the label displayed by this tab.
func (page bookPage) tabBitmap() int {
    if page.style & bkaMajor != 0 {
        return page.majorBitmap
    }

    return page.minorBitmap
}

// bookMessage handles append-order PM notebook pages and their attributes.
// IDs start at one. Zero denotes a missing page.
func (m *Machine) bookMessage(book *notebook, msg, a, b int) int {
    n := len(book.pages)

    switch msg {
        case bkmCalcPageRect:
            return m.calcBookPageRect(book, a, b)

        case bkmInsertPage:
            if n >= maxBookPages {
                return 0
            }

            book.pages = append(book.pages, bookPage{style: b & wordMask})

            return n + 1

        case bkmQueryPageCount:
            return n

        case bkmQueryPageID:
            switch b & wordMask {
                case bkaLast:
                    return n

                case bkaFirst:
                    return min(1, n)

                case bkaNext:
                    if a >= 0 && a < n {
                        return a + 1
                    }

                case bkaPrev:
                    if a > 1 && a <= n {
                        return a - 1
                    }

                case bkaTop:
                    return book.active
            }

            return 0

        case bkmSetNotebookColors: // BKM_SETNOTEBOOKCOLORS
            if book.colors == nil {
                book.colors = make(map[int]int)
            }

            book.colors[b] = a

            return 1

        case bkmSetDimensions:
            if b & (bkaMajorTab | bkaMinorTab) != 0 {
                previous := m.pageArea(book)
                book.width = min(maxTabWidth, a & wordMask)
                book.height = min(maxTabHeight, a >> wordBits & wordMask)

                if m.pageArea(book) != previous {
                    m.resizeNotebook(book)
                }
            }

            return 1
    }

    if a < 1 || a > n {
        switch msg {
            case bkmQueryPageData, bkmQueryPageWindowHWND, bkmQueryPageStyle,
                bkmQueryTabBitmap, bkmQueryTabText, bkmQueryStatusLineText:
                return bookErrInvalidParameters
        }

        return pmFalse
    }

    page := &book.pages[a - 1]

    switch msg {
        case bkmTurnToPage:
            m.turnPage(book, a)

        case bkmQueryPageData:
            return page.data

        case bkmQueryPageWindowHWND:
            return page.window

        case bkmSetPageData:
            page.data = b

        case bkmSetPageWindowHWND:
            page.setWindow(b, nil)

            m.associatePage(book, a)

        case bkmSetPageInfo, bkmQueryPageInfo:
            return m.bookPageInfo(book, a, b, msg == bkmQueryPageInfo)

        case bkmSetStatusLineText, bkmSetTabText:
            return m.setBookText(page, msg, b)

        case bkmQueryStatusLineText:
            return m.queryBookText(b, page.status)

        case bkmQueryTabText:
            return m.queryBookText(b, page.tab)

        case bkmSetTabBitmap:
            return m.setBookBitmap(page, b)

        case bkmQueryTabBitmap:
            return page.tabBitmap()

        case bkmQueryPageStyle:
            return page.style

        default:
            return 0
    }

    return 1
}

// turnPage sends PAGESELECTNOTIFY on the guest stack. The owner may veto
// a change by clearing the proposed page ID during BKN_PAGESELECTEDPENDING.
func (m *Machine) turnPage(book *notebook, id int) {
    if id == book.active {
        book.cursor = followBookPage
        book.reveal = true

        m.loadBookPage(book, id)

        return
    }

    sp0 := m.reg(sp)
    address := sp0 - 12
    parent := m.parents[book.handle]

    m.set(sp, address)

    defer m.set(sp, sp0)

    m.words(address, book.handle, book.active, id)
    m.send(parent, wmControl, book.id | bknPageSelectedPending << wordBits, address)

    next := m.word(address + 8)

    if next > 0 && next <= len(book.pages) && m.books[book.handle] == book {
        m.loadBookPage(book, next)

        if m.books[book.handle] != book {
            return
        }

        book.active = next
        book.cursor = followBookPage
        book.reveal = true

        m.send(parent, wmControl, book.id | bknPageSelected << wordBits, address)
    }
}

// SetControlTheme selects the PM controls for the active and suspended frames.
// CandyBarZ and eComStation decorate the frame around Warp 4 controls.
// A live change preserves the guest's page selection and input state.
func (p *Presentation) SetControlTheme(theme string) {
    legacy := theme == "warp3"

    if p.viewer != nil {
        p.viewer.translate()
    }

    if p.find != nil {
        p.find.translate()
    }

    for current := p; current != nil; current = current.themeOwner() {
        current.ecs = theme == "ecs"

        if current.warp3 == legacy {
            continue
        }

        current.warp3 = legacy

        for i, item := range current.dialogItems {
            if book := current.books[item.Handle]; book != nil {
                before := current.sizes[item.Handle]

                current.sizeBook(&current.dialogItems[i], book)

                //deliver changed trim to the guest on the next protected PM turn
                if after := current.sizes[item.Handle]; before != after || item.Style & bksTabbedDialog != 0 {
                    current.post(book.sizeEvent(before, after))
                }
            }
        }
    }
}

// themeOwner follows a program-built dialog's saved presentation before
// continuing through the older frames that share the same PM process.
func (p *Presentation) themeOwner() *Presentation {
    if owner := p.ModalOwner(); owner != nil {
        return owner
    }

    return p.previous
}

// warpControlFace is the Warp palette default for SYSCLR_DIALOGBACKGROUND.
const warpControlFace = 0xcccccc

// controlFace returns the dialog color shared with the host's frame chrome.
func (p *Presentation) controlFace() int {
    if p.ecs {
        return 0xd7d7d7
    }

    return warpControlFace
}

// tabbed checks BKS_TABBEDDIALOG, which Warp 3 does not recognize.
func (p *Presentation) tabbed(item dialogItem) bool {
    return !p.warp3 && item.Style & bksTabbedDialog != 0
}

// sizeBook fits the page and its tab strip using the original dialog units.
func (p *Presentation) sizeBook(item *dialogItem, book *notebook) {
    if book.active == 0 && len(book.pages) > 0 {
        book.active = 1
    }

    if book.original == (pair{}) {
        book.original = pair{item.W, item.H}
        book.client = p.sizes[p.clientHWND]
    }

    metrics := p.face(item.Handle).Metrics()
    width, height := 0, 0
    labelWidth := 0
    bold := p.tabFont(*item, true).Metrics()
    normal := p.tabFont(*item, false).Metrics()

    for _, page := range book.pages {
        extent := p.sizes[page.window]

        if page.original != nil {
            extent = *page.original
        }

        width = max(width, extent[0])
        height = max(height, extent[1])
        label := strings.ReplaceAll(page.tab, "~", "")
        labelWidth = max(labelWidth, normal.Width(label), bold.Width(label), bold.Width(page.status))
        book.width = max(book.width, metrics.Width(label) + 12)
    }

    book.height = max(book.height, metrics.Height() + 6)
    item.W, item.H = book.original[0], book.original[1]
    size := book.client

    insets := p.pageInsets(book)
    trim := insets.lower.Add(insets.upper)
    item.W = min(maxSurfaceAxis, max(item.W, width + trim.X))
    item.H = min(maxSurfaceAxis, max(item.H, height + trim.Y))

    if p.tabbed(*item) {
        book.reveal = true

        const (
            arrowCount   = 2  // One scroll button at each end of the strip.
            stripPadding = 32 // Space at the ends of the tab strip.
        )

        arrows := arrowCount * (p.tabHeight(*item) + tabArrowPadding)
        item.W = min(maxSurfaceAxis, max(item.W, labelWidth + arrows + stripPadding))
    }

    size[0] = min(maxSurfaceAxis, size[0] + item.W - book.original[0])
    size[1] = min(maxSurfaceAxis, size[1] + item.H - book.original[1])
    p.sizes[item.Handle] = pair{item.W, item.H}

    p.setDialogSize(size)
}

// bookTab describes the painted and clickable bounds of a tab or navigation control.
type bookTab struct {
    x, y, w, h int
    page       int
    caption    string
    part       tabPart
    front      bool // The tab attached to the top sheet, independent of its dimensions.
    section    int  // Major tab index, independent of the number of minor pages.
}

// boundEdges returns the left edges of the bound page and its tab strip
// in logical pixels. Both drawing and hit testing use this origin.
func (b *notebook) boundEdges(item dialogItem) (page, tabs int) {
    if item.Style & bksMajorTabLeft != 0 {
        return item.X + b.width, item.X
    }

    return item.X, item.X + item.W - b.width
}

// bookLayout shares bottom-left PM rectangles between drawing and hit testing.
// Major tabs stay visible. Minor pages use the active section and page buttons.
func (p *Presentation) bookLayout(item dialogItem, book *notebook) ([]bookTab, []dialogItem) {
    if book.active < 1 {
        return nil, nil
    }

    var tabs []bookTab

    page := book.pages[book.active - 1]
    items := p.pageControls(item, book)

    if p.tabbed(item) {
        return p.tabLayout(item, book), items
    }

    pageX, tabX := book.boundEdges(item)
    right := pageX + item.W - book.width
    y := item.Y + item.H
    first := book.sectionPage(book.active) - 1
    front := first

    if page.style & bkaMinor != 0 {
        front = book.active - 1
    }

    for i, entry := range book.pages {
        if entry.style & bkaMajor == 0 &&
            (entry.style & bkaMinor == 0 || i < first || !book.inSection(first, i)) {
            continue
        }

        y -= book.height

        if y < item.Y {
            break
        }

        tabs = append(tabs, bookTab{
            x:       tabX,
            y:       y,
            w:       book.width,
            h:       book.height,
            page:    i + 1,
            caption: entry.tab,
            part:    majorTab,
            front:   i == front,
            section: i,
        })
    }

    for i := range 2 {
        id := book.active + 2 * i - 1

        if id > 0 && id <= len(book.pages) {
            tabs = append(tabs, bookTab{
                x:       right - 53 + i * 22,
                y:       item.Y + boundButtonY,
                w:       22,
                h:       boundButtonHeight,
                page:    id,
                part:    pageTurn,
                section: i,
            })
        }
    }

    return tabs, items
}

// inSection reports whether two page indices belong to the same major tab.
func (b *notebook) inSection(first, index int) bool {
    for i := first + 1; i <= index; i++ {
        if b.pages[i].style & bkaMajor != 0 {
            return false
        }
    }

    return true
}

// drawBook paints the tabs and status, then returns the positioned controls
// of the current page for the same stacking pass as any other dialog.
func (p *Presentation) drawBook(v *ClientView, item dialogItem, book *notebook) []dialogItem {
    tabs, items := p.bookLayout(item, book)

    if book.active == 0 {
        return nil
    }

    if p.tabbed(item) {
        p.drawTabbedBook(v, item, book, tabs)
    } else {
        p.drawBoundBook(v, item, book, tabs)
    }

    return items
}

// bookBinding draws the PM solid spine or a row of metal loops on the edge
// opposite the tabs. Dimensions are logical pixels within the page stack.
func (v *ClientView) bookBinding(x, y, height int, spiral bool) {
    const (
        inset      = boundSpineInset
        spine      = boundSpine
        wire       = tabBevel
        pitch      = 9 // Space occupied by one loop and its gap.
        hole       = 3
        loopWidth  = inset + spine + wire
        deepShadow = 0x333333
    )

    if !spiral {
        v.fillControl(x + inset, y, spine, height, scrollShadow)
        v.fillControl(x + inset + spine, y, wire, height, scrollHighlight)

        return
    }

    for top := y + inset; top + hole + wire <= y + height; top += pitch {
        v.fillControl(x + inset, top, hole, hole + wire, deepShadow)
        v.fillControl(x, top + wire, loopWidth, hole, scrollShadow)
        v.fillControl(x + wire, top + wire, loopWidth - 2 * wire, wire, scrollHighlight)
        v.fillControl(x + wire, top + hole, loopWidth - 2 * wire, wire, deepShadow)
    }
}

// drawBoundBook paints the classic PM notebook with a bound edge,
// stacked back pages, square section tabs and paired page buttons.
func (p *Presentation) drawBoundBook(v *ClientView, item dialogItem, book *notebook, tabs []bookTab) {
    const (
        stack        = boundStack // Two back pages, each offset by three logical pixels.
        sheetOffset  = stack / 2
        rim          = 1 // PM bevel width in logical pixels.
        inactiveTab  = 0xaaaaaa
        darkEdge     = 0x555555
        statusInset  = 10
        statusHeight = 24
    )

    x, _ := book.boundEdges(item)
    y, w, h := v.Height - item.Y - item.H, item.W - book.width, item.H
    leftTabs := item.Style & bksMajorTabLeft != 0
    face := p.controlFace()

    //all tabs reach the same front-sheet edge, even when hidden behind it
    paintTab := func(tab bookTab) {
        overlap := stack + rim
        left := tab.x - overlap
        join, rgb := left, inactiveTab

        if leftTabs {
            left = tab.x
            join = left + tab.w + overlap - 2 * rim
        }

        if tab.front {
            rgb = face
        }

        top := v.Height - tab.y - tab.h

        v.fillControl(left, top, tab.w + overlap, tab.h, rgb)
        v.controlEdge(left, top, tab.w + overlap, tab.h, scrollHighlight, darkEdge)

        if tab.front {
            v.fillControl(join, top + rim, 2 * rim, tab.h - 2 * rim, rgb)
        }
    }

    for _, tab := range tabs {
        if tab.part == majorTab && !tab.front {
            paintTab(tab)
        }
    }

    for offset := stack; offset >= 0; offset -= sheetOffset {
        edge := x + offset

        if leftTabs {
            edge = x + stack - offset
        }

        v.fillControl(edge, y + offset, w - stack, h - stack, face)
        v.controlEdge(edge, y + offset, w - stack, h - stack, scrollHighlight, darkEdge)
    }

    binding := x

    if leftTabs {
        binding = x + w - stack - rim
    }

    v.bookBinding(binding, y + rim, h - stack - 2 * rim, item.Style & bksSpiralBind != 0)

    font := p.face(item.Handle)

    for _, tab := range tabs {
        top := v.Height - tab.y - tab.h

        if tab.part == pageTurn {
            v.controlEdge(tab.x, top, tab.w, tab.h, scrollHighlight, darkEdge)
            v.tabArrow(tab.x + tab.w / 2, top + tab.h / 2, tab.page > book.active, true)

            continue
        }

        if tab.front {
            paintTab(tab)
        }

        p.tabContent(v, item, book, tab)
    }

    if page := book.pages[book.active - 1]; page.style & bkaStatusTextOn != 0 && page.status != "" {
        v.Runs = append(v.Runs, TextRun{
            Window:   item.Handle,
            X:        x + statusInset,
            Y:        v.Height - item.Y - statusHeight,
            Text:     page.status,
            Font:     font,
            resolved: p.editorColors(item.Handle).ink + 1,
        })
    }
}
