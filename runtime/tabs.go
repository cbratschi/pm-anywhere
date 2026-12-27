package pm

import (
    "image"
    "strings"

    "pmanywhere/internal/pmfont"
)

// tabPart identifies an input region shared by notebook painting and clicks.
type tabPart int

// Notebook controls have separate actions for browsing tabs and turning pages.
const (
    majorTab tabPart = iota
    scrollTabs
    pageTurn
    forwardFold
    backwardFold
)

// tabPageOverlap is the part of each Warp 4 tab tucked under the sheet,
// in logical pixels. Only the front tab covers the sheet's beveled edge.
const tabPageOverlap = 5

// hit tests a lower-left PM point, including the diagonal page fold.
func (tab bookTab) hit(x, y, h int, bottom bool) bool {
    y -= tab.y

    if y < 0 || y >= tab.h {
        if h > 0 && tab.front {
            depth := -y - 1

            if bottom {
                depth = y - tab.h
            }

            return depth >= 0 && depth < tabPageOverlap &&
                x >= tab.x && x < tab.x + tab.w
        }

        return false
    }

    if h > 0 && (tab.part == majorTab || tab.part == scrollTabs) {
        row := tab.h - 1 - y

        if bottom {
            row = y
        }

        left, right := tab.tabSides(row, h)

        return x >= left && x < right
    }

    x -= tab.x

    if x < 0 || x >= tab.w {
        return false
    }

    switch tab.part {
        case forwardFold:
            return x + y >= tab.w

        case backwardFold:
            return x + y < tab.w
    }

    return true
}

// tabFont resolves notebook text from the guest's presentation space.
func (p *Presentation) tabFont(item dialogItem, bold bool) pmfont.Face {
    font := p.face(item.Handle)
    font.Bold = bold || font.Bold
    font.Em = max(font.Em, 15)

    return font
}

// tabHeight measures the visible strip outside the page on either edge.
func (p *Presentation) tabHeight(item dialogItem) int {
    return min(96, max(24, p.tabFont(item, true).Metrics().Height() + 8))
}

// tabLayout returns the visible strip and the active dialog in PM coordinates.
// A major page names a tab. Minor pages share that tab and turn at the fold.
func (p *Presentation) tabLayout(
    item dialogItem,
    book *notebook,
    size pair,
) ([]bookTab, []dialogItem) {
    h := p.tabHeight(item)
    base := item.Y + item.H - h
    bottom := item.Style & bksMajorTabBottom != 0
    pageY := item.Y

    if bottom {
        base = item.Y
        pageY += h
    }

    tabs := p.majorTabs(item, book, base, h)
    right := item.X + item.W - 14
    top := pageY + item.H - h - 14
    fold := bookTab{x: right - h, y: top - h, w: h, h: h}

    if book.active > 1 {
        fold.part, fold.page = backwardFold, book.active - 1
        tabs = append(tabs, fold)
    }

    if book.active < len(book.pages) {
        fold.part, fold.page = forwardFold, book.active + 1
        tabs = append(tabs, fold)
    }

    x := item.X + (item.W - size[0]) / 2
    y := pageY + (item.H - 2 * h - 8 - size[1]) / 2
    page := book.pages[book.active - 1]

    var items []dialogItem

    for _, control := range p.pages[page.window] {
        control.X += x
        control.Y += y
        items = append(items, control)
    }

    return tabs, items
}

// majorTabs lays out one scrollable row. Scrolling alone never sends a page
// notification. A page change reveals the selected section again.
func (p *Presentation) majorTabs(item dialogItem, book *notebook, y, h int) []bookTab {
    normal := p.tabFont(item, false).Metrics()
    bold := p.tabFont(item, true).Metrics()
    active, total := 0, 0

    var all []bookTab

    for i, page := range book.pages {
        if i > 0 && page.style & bkaMajor == 0 {
            continue
        }

        if i < book.active {
            active = len(all)
        }

        text := strings.ReplaceAll(page.tab, "~", "")
        width := max(h, max(normal.Width(text), bold.Width(text)) + 22)
        all = append(all, bookTab{
            y:       y,
            w:       width,
            h:       h,
            page:    i + 1,
            caption: text,
            section: len(all),
        })
        total += width
    }

    left, right := item.X + 5, item.X + item.W - 5
    arrow := min(h + 12, (right - left) / 3)
    overflow := total > right - left && len(all) > 1

    var tabs []bookTab

    if overflow {
        left += arrow
        right -= arrow
    }

    if !overflow {
        book.first = 0
    } else if book.reveal {
        book.first = min(book.first, active)
        used := all[active].w

        for i := active - 1; i >= book.first; i-- {
            used += all[i].w

            if used > right - left {
                book.first = i + 1

                break
            }
        }
    }

    book.reveal = false

    //reserve each label's bold width so selecting a tab cannot clip its neighbors
    limit := book.first
    remaining := right - left

    for limit < len(all) && all[limit].w <= remaining {
        remaining -= all[limit].w

        limit++
    }

    if limit == book.first {
        return nil
    }

    x := left

    var selected bookTab

    for i := book.first; i < limit; i++ {
        tab := all[i]
        tab.x = x

        if overflow {
            extra := remaining / (limit - i)
            tab.w += extra
            remaining -= extra
        }

        if tab.section == active {
            tab.front = true
            selected = tab
        } else {
            tabs = append(tabs, tab)
        }

        x += tab.w
    }

    if selected.page != 0 {
        tabs = append(tabs, selected)
    }

    if overflow {
        first := book.first
        next := first

        if limit < len(all) {
            next++
        }

        tabs = append(
            tabs,
            bookTab{
                x:       left - arrow,
                y:       y,
                w:       arrow,
                h:       h,
                part:    scrollTabs,
                section: max(0, first - 1),
            },
            bookTab{
                x:       right,
                y:       y,
                w:       arrow,
                h:       h,
                part:    scrollTabs,
                page:    1,
                section: next,
            },
        )
    }

    return tabs
}

// tabColors repeats the Warp 4 pastel palette by major section.
var tabColors = [...]int{0xffaaaa, 0xaaffaa, 0x8090ff, 0xd4b6aa, 0xffffaa, 0x80d4ff, 0xffb6d4, 0xd4aaff}

// fillControl appends a solid rectangle in top-down client coordinates.
func (v *ClientView) fillControl(x, y, w, h, rgb int) {
    if w > 0 && h > 0 {
        v.Marks = append(v.Marks, Mark{X: x, Y: y, W: w, H: h, RGB: rgb})
    }
}

// controlEdge draws a single PM highlight and shadow around a rectangle.
func (v *ClientView) controlEdge(x, y, w, h, light, dark int) {
    v.fillControl(x, y, w, 1, light)
    v.fillControl(x, y, 1, h, light)
    v.fillControl(x + w - 1, y, 1, h, dark)
    v.fillControl(x, y + h - 1, w, 1, dark)
}

// drawTabbedBook paints the raised page, recessed content and folded corner.
// Tab text and page headings retain the guest font and original labels.
func (p *Presentation) drawTabbedBook(
    v *ClientView,
    item dialogItem,
    book *notebook,
    tabs []bookTab,
) {
    h := p.tabHeight(item)
    x, y, w, height := item.X, v.Height - item.Y - item.H, item.W, item.H - h

    if item.Style & bksMajorTabBottom == 0 {
        y += h
    }

    //paint every tab with the same outline, then cover the back tabs' feet
    for _, tab := range tabs {
        if tab.part == majorTab && !tab.front {
            p.drawTab(v, item, book, tab)
        }
    }

    seam := y

    if item.Style & bksMajorTabBottom != 0 {
        seam += height - tabPageOverlap
    }

    v.fillControl(x, seam, w, tabPageOverlap, p.controlFace())
    v.controlEdge(x, y, w, height, scrollHighlight, scrollShadow)
    v.controlEdge(x + 11, y + 11, w - 22, height - 22, 0x808080, 0xffffff)
    v.controlEdge(x + 12, y + 12, w - 24, height - 24, 0xffffff, 0x808080)

    for _, tab := range tabs {
        if tab.front || tab.part == scrollTabs {
            p.drawTab(v, item, book, tab)
        }
    }

    font := p.tabFont(item, true)
    page := book.pages[book.active - 1]
    title := page.status

    if title == "" {
        title = strings.ReplaceAll(page.tab, "~", "")
    }

    v.Runs = append(v.Runs, TextRun{
        Window:    item.Handle,
        X:         x + 16,
        Y:         y + 16 + (h - font.Metrics().Height()) / 2,
        Text:      title,
        Font:      font,
        Color:     -1,
        clipWidth: w - h - 42,
    })

    v.fillControl(x + 16, y + h + 20, w - h - 36, 1, 0x808080)
    v.fillControl(x + 16, y + h + 21, w - h - 36, 1, 0xffffff)

    if len(book.pages) > 1 {
        v.pageFold(x + w - 14 - h, y + 14, h, book.active > 1, book.active < len(book.pages))
    }
}

// tabSides returns the left and exclusive right edges of one scan line.
// Both sides flare toward the page and keep their slope on selection.
func (tab bookTab) tabSides(row, h int) (int, int) {
    const (
        maxSlant = 8 // Horizontal run per side in logical pixels.
        rise     = 3 // The default strip rises three pixels per pixel of run.
    )

    slant := min(maxSlant, h / rise)
    step := (slant * min(h, max(0, row)) + h / 2) / h
    inset := slant / 2 - step

    return tab.x + inset, tab.x + tab.w - inset
}

// drawTab draws the slanted tab body and its bevel at device resolution.
// The label retains the guest's original font metrics and hit region.
func (p *Presentation) drawTab(v *ClientView, item dialogItem, book *notebook, tab bookTab) {
    x, y := tab.x, v.Height - tab.y - tab.h
    h := tab.h
    bottom := item.Style & bksMajorTabBottom != 0
    rgb := tabColors[tab.section % len(tabColors)]

    if tab.part == scrollTabs {
        rgb = p.controlFace()
    }

    l, r := tab.tabSides(0, h)
    a, b := tab.tabSides(h, h)

    if bottom {
        l, a = a, l
        r, b = b, r
    }

    v.polygon(rgb, image.Pt(l, y), image.Pt(r, y), image.Pt(b, y + h), image.Pt(a, y + h))
    v.polygon(
        0xffffff,
        image.Pt(l, y),
        image.Pt(l + 1, y),
        image.Pt(a + 1, y + h),
        image.Pt(a, y + h),
    )
    v.polygon(
        0x808080,
        image.Pt(r - 2, y),
        image.Pt(r, y),
        image.Pt(b, y + h),
        image.Pt(b - 2, y + h),
    )

    edge := y
    lip := y + h

    if bottom {
        edge = y + h - 1
        lip = y - tabPageOverlap
    }

    left, right := tab.tabSides(0, h)

    v.fillControl(left + 1, edge, right - left - 3, 1, 0xffffff)

    if tab.part == majorTab {
        const (
            shoulder = 3 // The wider part of the tab foot at the page edge.
            tip      = 1 // Inset bottom corners leave a narrow tip.
        )

        wide, narrow := lip, lip + shoulder

        if bottom {
            wide, narrow = lip + tabPageOverlap - shoulder, lip
        }

        v.fillControl(x - shoulder, wide, tab.w + 2 * shoulder, shoulder, rgb)
        v.fillControl(x - tip, narrow, tab.w + 2 * tip, tabPageOverlap - shoulder, rgb)
    }

    if tab.part == scrollTabs {
        v.tabArrow(x + tab.w / 2, y + h / 2, tab.page == 1, tab.section != book.first)

        return
    }

    font := p.tabFont(item, tab.front)
    metrics := font.Metrics()
    left = max(6, (tab.w - metrics.Width(tab.caption)) / 2)

    if tab.w > left + 5 {
        v.Runs = append(v.Runs, TextRun{
            Window:    item.Handle,
            X:         x + left,
            Y:         y + (h - metrics.Height()) / 2,
            Text:      tab.caption,
            Font:      font,
            Color:     -1,
            clipWidth: tab.w - left - 4,
        })
    }
}

// tabArrow draws a horizontal PM scroll triangle around its center.
func (v *ClientView) tabArrow(x, y int, right, enabled bool) {
    color := 0x0000ff

    if !enabled {
        color = 0x808080
    }

    offset := 8

    if right {
        offset = -offset
    }

    v.polygon(
        color,
        image.Pt(x - offset, y),
        image.Pt(x + offset, y - 8),
        image.Pt(x + offset, y + 8),
    )
}

// pageFold draws the two triangular page-turn targets and their signs.
func (v *ClientView) pageFold(x, y, side int, previous, next bool) {
    v.fillControl(x, y, side, side, 0xcccccc)
    v.controlEdge(x, y, side, side, 0xffffff, 0x808080)
    v.fillControl(x + 3, y + side, side - 2, 2, 0x808080)

    v.polygon(
        0,
        image.Pt(x, y),
        image.Pt(x + side, y + side),
        image.Pt(x + side - 1, y + side),
        image.Pt(x, y + 1),
    )
    v.polygon(
        0xffffff,
        image.Pt(x, y + 1),
        image.Pt(x + side - 1, y + side),
        image.Pt(x + side - 2, y + side),
        image.Pt(x, y + 2),
    )

    if previous {
        v.fillControl(x + 3, y + side - 6, 6, 1, 0x555555)
        v.fillControl(x + 3, y + side - 5, 6, 1, 0xffffff)
    }

    if next {
        v.fillControl(x + side - 10, y + 6, 7, 1, 0x555555)
        v.fillControl(x + side - 7, y + 3, 1, 7, 0x555555)
        v.fillControl(x + side - 9, y + 5, 7, 1, 0xffffff)
        v.fillControl(x + side - 6, y + 2, 1, 7, 0xffffff)
    }
}
