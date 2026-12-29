package pm

import "strings"

// notebook tracks WC_NOTEBOOK page IDs and the topmost page.
type notebook struct {
    original      pair // Original notebook dimensions before fitting the child pages.
    client        pair // Dialog dimensions from the guest template.
    first         int  // First visible major tab when the strip overflows.
    reveal        bool // Scroll the newly selected page's major tab into view.
    pages         []bookPage
    active        int         // One-based page ID, or zero before the first selection.
    colors        map[int]int // Presentation colors by BKA selector.
    handle, id    int
    width, height int // Tab dimensions in logical pixels.
}

// bookPage binds the guest's tab and status labels to its child dialog.
type bookPage struct {
    window, style, data int
    tab, status         string
}

// bookMessage handles append-order PM notebook pages and their attributes.
// IDs start at one. Zero denotes a missing page.
func (m *Machine) bookMessage(book *notebook, msg, a, b int) int {
    n := len(book.pages)

    switch msg {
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
                book.width = min(maxTabWidth, a & wordMask)
                book.height = min(maxTabHeight, a >> wordBits & wordMask)
            }

            return 1
    }

    if a < 1 || a > n {
        return 0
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
            page.window = b

        case bkmSetStatusLineText:
            page.status = m.text(b)

        case bkmSetTabText:
            page.tab = m.text(b)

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

    if next > 0 && next <= len(book.pages) {
        book.active = next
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

    for current := p; current != nil; current = current.themeOwner() {
        current.ecs = theme == "ecs"

        if current.warp3 == legacy {
            continue
        }

        current.warp3 = legacy

        for i, item := range current.dialogItems {
            if book := current.books[item.Handle]; book != nil {
                current.sizeBook(&current.dialogItems[i], book)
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

// controlFace returns the dialog color shared with the host's frame chrome.
func (p *Presentation) controlFace() int {
    if p.ecs {
        return 0xd7d7d7
    }

    return 0xcccccc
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
        width = max(width, p.sizes[page.window][0])
        height = max(height, p.sizes[page.window][1])
        label := strings.ReplaceAll(page.tab, "~", "")
        labelWidth = max(labelWidth, normal.Width(label), bold.Width(label), bold.Width(page.status))
        book.width = max(book.width, metrics.Width(label) + 12)
    }

    book.height = max(book.height, metrics.Height() + 6)
    item.W, item.H = book.original[0], book.original[1]
    size := book.client

    if p.tabbed(*item) {
        book.reveal = true
        arrows := 2 * (p.tabHeight(*item) + 12)
        item.W = min(maxSurfaceAxis, max(item.W, width + 22, labelWidth + arrows + 32))
        item.H = min(maxSurfaceAxis, max(item.H, height + 2 * p.tabHeight(*item) + 30))
    } else {
        item.W = min(maxSurfaceAxis, max(item.W, width + book.width + 12))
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
    size := p.sizes[page.window]

    //a dialog template can be narrower than its controls before notebook layout
    for _, control := range p.pages[page.window] {
        size[0] = max(size[0], control.X + control.W)
    }

    if p.tabbed(item) {
        return p.tabLayout(item, book, size)
    }

    pageX, tabX := book.boundEdges(item)
    right := pageX + item.W - book.width
    y := item.Y + item.H
    first := book.active - 1

    for first > 0 && book.pages[first].style & bkaMajor == 0 {
        first--
    }

    front := first

    if book.pages[book.active - 1].tab != book.pages[first].tab {
        front = book.active - 1
    }

    for i, entry := range book.pages {
        if entry.style & bkaMajor == 0 &&
            (i <= first || !book.inSection(first, i) || entry.tab == book.pages[first].tab) {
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
                y:       item.Y + 8,
                w:       22,
                h:       20,
                page:    id,
                part:    pageTurn,
                section: i,
            })
        }
    }

    x := pageX + (item.W - book.width - size[0]) / 2
    y = item.Y + 24 + max(0, (item.H - 24 - size[1]) / 2)

    var items []dialogItem

    for _, control := range p.pages[page.window] {
        control.X += x
        control.Y += y
        items = append(items, control)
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

// drawBook draws the visible tabs, status text and original dialog controls.
func (p *Presentation) drawBook(v *ClientView, item dialogItem, book *notebook) {
    tabs, items := p.bookLayout(item, book)

    if book.active == 0 {
        return
    }

    if p.tabbed(item) {
        p.drawTabbedBook(v, item, book, tabs)
    } else {
        p.drawBoundBook(v, item, book, tabs)
    }

    for _, c := range items {
        if c.Style & wsVisible != 0 {
            p.drawItem(v, c)
            p.addField(v, c)
        }
    }
}

// bookBinding draws the PM solid spine or a row of metal loops on the edge
// opposite the tabs. Dimensions are logical pixels within the page stack.
func (v *ClientView) bookBinding(x, y, height int, spiral bool) {
    const (
        inset      = 2
        spine      = 4
        wire       = 1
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
        stack        = 6 // Two back pages, each offset by three logical pixels.
        sheetOffset  = stack / 2
        rim          = 1 // PM bevel width in logical pixels.
        inactiveTab  = 0xaaaaaa
        darkEdge     = 0x555555
        labelInset   = 4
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

        v.Runs = append(v.Runs, TextRun{
            Window: item.Handle,
            X:      tab.x + labelInset,
            Y:      top + (tab.h - font.Metrics().Height()) / 2,
            Text:   strings.ReplaceAll(tab.caption, "~", ""),
            Font:   font,
            Color:  clrBlack,
        })
    }

    if status := book.pages[book.active - 1].status; status != "" {
        v.Runs = append(v.Runs, TextRun{
            Window: item.Handle,
            X:      x + statusInset,
            Y:      v.Height - item.Y - statusHeight,
            Text:   status,
            Font:   font,
            Color:  clrBlack,
        })
    }
}
