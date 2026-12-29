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

// tabArrowPadding leaves room beside the scroll triangle in PM pels.
const tabArrowPadding = 12

// A scroll control has no page ID. Its page field distinguishes the
// forward arrow from the backward arrow when checking a captured press.
const nextTabArrow = 1

// hit tests a lower-left PM point, including the diagonal page fold.
func (tab bookTab) hit(x, y, h int, bottom bool) bool {
    y -= tab.y

    if y < 0 || y >= tab.h {
        if h > 0 && tab.front {
            depth := -y - 1

            if bottom {
                depth = y - tab.h
            }

            if depth >= 0 && depth < tabPageOverlap {
                left, right := tab.footSides(depth)

                return x >= left && x < right
            }
        }

        return false
    }

    if h > 0 && (tab.part == majorTab || tab.part == scrollTabs) {
        row := tab.h - 1 - y

        if bottom {
            row = y
        }

        if tab.part == majorTab && !tab.front && row < tabBevel {
            return false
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

// tabHeight measures one full tab including the part overlapping the page.
// The fold at the corner uses the same full dimension.
func (p *Presentation) tabHeight(item dialogItem) int {
    return min(96, max(24, p.tabFont(item, true).Metrics().Height() + 8))
}

// tabLayout returns the visible strip and fold in PM coordinates.
// A major page names a tab. Minor pages share that tab and turn at the fold.
func (p *Presentation) tabLayout(item dialogItem, book *notebook) []bookTab {
    h := p.tabHeight(item)
    strip := h - tabPageOverlap
    base := item.Y + item.H - strip
    bottom := item.Style & bksMajorTabBottom != 0

    if bottom {
        base = item.Y
    }

    tabs := p.majorTabs(item, book, base, strip)

    const foldInset = 14 // Upper-right margin of the inset sheet in PM pels.

    right := item.X + item.W - foldInset
    top := base - foldInset

    if bottom {
        top = item.Y + item.H - foldInset
    }

    fold := bookTab{x: right - h, y: top - h, w: h, h: h}

    if book.active > 1 {
        fold.part, fold.page = backwardFold, book.active - 1
        tabs = append(tabs, fold)
    }

    if book.active < len(book.pages) {
        fold.part, fold.page = forwardFold, book.active + 1
        tabs = append(tabs, fold)
    }

    return tabs
}

// majorTabs lays out one scrollable row. Scrolling alone never sends a page
// notification. A page change reveals the selected section again.
func (p *Presentation) majorTabs(item dialogItem, book *notebook, y, h int) []bookTab {
    normal := p.tabFont(item, false).Metrics()
    bold := p.tabFont(item, true).Metrics()
    active := book.sectionPage(book.active)
    target := book.cursorPage(true)
    cursor, total := 0, 0

    var all []bookTab

    for i, page := range book.pages {
        if page.style & bkaMajor == 0 {
            continue
        }

        if i < target {
            cursor = len(all)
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

    if len(all) == 0 {
        return nil
    }

    const (
        inset        = 8 // Major tab origin relative to the Warp 4 panel, in PM pels.
        arrowSlots   = 3 // Two navigation targets and at least one tab.
        firstSection = 0 // The first major tab has no predecessor.
    )

    left, right := item.X + inset, item.X + item.W - inset
    arrow := min(h + tabArrowPadding, (right - left) / arrowSlots)
    overflow := total > right - left && len(all) > 1

    if !overflow {
        book.first = firstSection
    } else if book.reveal {
        book.first = min(book.first, cursor)
    }

    for _, tab := range all[:book.first] {
        total -= tab.w
    }

    //reserve arrows only for hidden sections and reveal the keyboard cursor
    //even when bringing it into view requires another scrolling arrow
    var limit, remaining int

    for {
        remaining = right - left

        if book.first > firstSection {
            remaining -= arrow
        }

        if total > remaining && book.first + 1 < len(all) {
            remaining -= arrow
        }

        if remaining <= 0 {
            return nil
        }

        limit = book.first

        for limit < len(all) && all[limit].w <= remaining {
            remaining -= all[limit].w

            limit++
        }

        if !book.reveal || cursor < limit || cursor == book.first {
            if limit == book.first {
                //the first label can exceed the available strip on its own
                all[limit].w = remaining
                remaining = 0

                limit++
            }

            break
        }

        total -= all[book.first].w

        book.first++
    }

    book.reveal = false

    var tabs []bookTab

    if book.first > firstSection {
        tabs = append(tabs, bookTab{
            x:       left,
            y:       y,
            w:       arrow,
            h:       h,
            part:    scrollTabs,
            section: book.first - 1,
        })

        left += arrow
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

        if tab.page == active {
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

    if limit < len(all) {
        tabs = append(tabs, bookTab{
            x:       right - arrow,
            y:       y,
            w:       arrow,
            h:       h,
            part:    scrollTabs,
            page:    nextTabArrow,
            section: book.first + 1,
        })
    }

    return tabs
}

// tabColors is the high-color BKV_AUTOTABCOLORS sequence documented in
// PM Reference III, BKM_SETTABCOLOR. Minor sheets keep the section's color.
var tabColors = [...]int{
    0x55dbff, 0x80dbaa, 0x8092ff, 0xd5b6aa, 0xffffaa,
    0xaa92aa, 0xff9255, 0xffdb55, 0xffb6aa, 0xffdbaa,
}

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
    strip := h - tabPageOverlap
    x, y, w, height := item.X, v.Height - item.Y - item.H, item.W, item.H - strip

    if item.Style & bksMajorTabBottom == 0 {
        y += strip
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
    v.controlEdge(
        x + sheetFrame,
        y + sheetFrame,
        w - 2 * sheetFrame,
        height - 2 * sheetFrame,
        scrollShadow,
        scrollHighlight,
    )
    v.controlEdge(
        x + sheetLedge,
        y + sheetLedge,
        w - 2 * sheetLedge,
        height - 2 * sheetLedge,
        scrollHighlight,
        scrollShadow,
    )

    for _, tab := range tabs {
        if tab.front || tab.part == scrollTabs {
            p.drawTab(v, item, book, tab)
        }
    }

    p.tabHeading(v, item, book, y, h)

    const (
        ruleStart   = 16 // Left margin above the application page, in PM pels.
        ruleMargins = 36 // Clear the page fold and both margins.
    )

    v.fillControl(x + ruleStart, y + h + headingRule, w - h - ruleMargins, tabBevel, scrollShadow)
    v.fillControl(x + ruleStart, y + h + headingLight, w - h - ruleMargins, tabBevel, scrollHighlight)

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

    //the double shadow ends beyond the colored shoulder on the sheet
    shadow := (tabShadow * min(h, max(0, row)) + h / 2) / h

    return tab.x + inset, tab.x + tab.w - inset + shadow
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

    if tab.part == majorTab && !tab.front {
        //only the raised edge clears the neighboring tabs by one pel
        v.fillControl(left, edge, right - left, tabBevel, p.controlFace())

        if bottom {
            edge -= tabBevel
        } else {
            edge += tabBevel
        }
    }

    v.fillControl(left + tabBevel, edge, right - left - 2 * tabBevel, tabBevel, scrollHighlight)

    if tab.front {
        tab.drawFoot(v, lip, rgb, bottom)
    }

    if tab.part == scrollTabs {
        v.tabArrow(x + tab.w / 2, y + h / 2, tab.page == nextTabArrow, tab.section != book.first)

        return
    }

    p.tabContent(v, item, book, tab)
}

// footSides follows the five exposed rows at the page seam in Warp 4's
// System Properties. The highlight ends at the seam, leaving the fill.
func (tab bookTab) footSides(depth int) (int, int) {
    inset := [tabPageOverlap]int{0, 1, 1, 2, 3}
    left, right := tab.tabSides(tab.h, tab.h)

    return left + tabBevel + inset[depth], right - tabShadow - inset[depth]
}

// drawFoot traces the contour once in logical coordinates. The shared
// vector painter rasterizes the diagonal corners at the requested DPI.
func (tab bookTab) drawFoot(v *ClientView, y, rgb int, bottom bool) {
    const rows = tabPageOverlap + 1 // Include both ends of the outline.

    var points [2 * rows]image.Point

    for i := range rows {
        left, right := tab.footSides(max(0, i - 1))
        edge := y + i

        if bottom {
            edge = y + tabPageOverlap - i
        }

        points[i] = image.Pt(left, edge)
        points[len(points) - 1 - i] = image.Pt(right, edge)
    }

    v.polygon(rgb, points[:]...)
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
