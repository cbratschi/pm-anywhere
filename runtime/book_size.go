package pm

import (
    "image"
    "math"
)

// The tabbed sheet has two one-pel frames and a two-pel separator. These
// are the shared painter's PM coordinates, independent of the host DPI.
const (
    sheetFrame   = 11
    sheetLedge   = sheetFrame + tabBevel
    sheetInset   = sheetLedge + tabBevel
    headingRule  = 20 // Below the heading row, relative to the sheet.
    headingLight = headingRule + tabBevel
)

// A bound page leaves the binding on the side opposite the tabs and the
// two rear sheets at the tab edge. The lower row holds the page buttons.
const (
    boundStack        = 6
    boundSpineInset   = 2
    boundSpine        = 4
    boundButtonY      = 8
    boundButtonHeight = 20
)

// bookInsets describes the space reserved for the notebook's own controls
// below and to the left, and above and to the right of the application page.
type bookInsets struct {
    lower, upper image.Point
}

// pageInsets measures the rendered tab strip, heading or bound stack.
// The strip overlaps the sheet. That overlap is counted only once.
func (p *Presentation) pageInsets(book *notebook) bookInsets {
    h := book.handle
    item := dialogItem{Handle: h, Style: p.values[pair{h, qwlStyle}]}

    if p.tabbed(item) {
        height := p.tabHeight(item)
        strip := height - tabPageOverlap
        insets := bookInsets{
            lower: image.Pt(sheetInset, sheetInset),
            upper: image.Pt(sheetInset, height + headingLight + tabBevel),
        }

        if item.Style & bksMajorTabBottom != 0 {
            insets.lower.Y += strip
        } else {
            insets.upper.Y += strip
        }

        return insets
    }

    left := boundSpineInset + boundSpine + tabBevel
    right := book.width + boundStack + tabBevel

    if item.Style & bksMajorTabLeft != 0 {
        left, right = right, left
    }

    return bookInsets{
        lower: image.Pt(left, boundButtonY + boundButtonHeight),
        upper: image.Pt(right, tabBevel),
    }
}

// convert changes one valid signed PM RECTL to the other coordinate space.
// Validate before adding to keep behavior identical on both host widths.
func (insets bookInsets) convert(r image.Rectangle, toPage bool) (image.Rectangle, bool) {
    low, high := insets.lower, insets.upper

    if r.Empty() {
        return image.Rectangle{}, false
    }

    if toPage {
        if int64(r.Max.X) - int64(r.Min.X) <= int64(low.X + high.X) ||
            int64(r.Max.Y) - int64(r.Min.Y) <= int64(low.Y + high.Y) {
            return image.Rectangle{}, false
        }

        r.Min = r.Min.Add(low)
        r.Max = r.Max.Sub(high)
    } else {
        if r.Min.X < math.MinInt32 + low.X || r.Min.Y < math.MinInt32 + low.Y ||
            r.Max.X > math.MaxInt32 - high.X || r.Max.Y > math.MaxInt32 - high.Y {
            return image.Rectangle{}, false
        }

        r.Min = r.Min.Sub(low)
        r.Max = r.Max.Add(high)
    }

    return r, true
}

// calcBookPageRect implements BKM_CALCPAGERECT. A true bPage shrinks a
// notebook rectangle in place. A false bPage expands a page rectangle.
func (m *Machine) calcBookPageRect(book *notebook, address, toPage int) int {
    if !m.guestBuffer(address, rectBytes, readAccess | writeAccess) {
        return pmFalse
    }

    rect, ok := m.pageInsets(book).convert(m.gpiRect(address), toPage != pmFalse)

    if !ok {
        return pmFalse
    }

    m.putGPIRect(address, rect)

    return pmTrue
}

// pageArea computes the notebook-local application page rectangle. The
// notebook may still be empty while the guest creates its children.
func (p *Presentation) pageArea(book *notebook) image.Rectangle {
    size := p.sizes[book.handle]

    if size[0] > maxSurfaceAxis || size[1] > maxSurfaceAxis {
        return image.Rectangle{}
    }

    area, _ := p.pageInsets(book).convert(image.Rectangle{Max: image.Pt(size[0], size[1])}, true)

    return area
}

// setWindow changes the association without treating a second registration
// of the same HWND as a new natural dialog size.
func (page *bookPage) setWindow(window int, dialog *bookDialog) {
    if page.window != window {
        page.original = nil
    }

    page.window = window
    page.dialog = dialog
}

// associatePage records the original size before any automatic resizing.
// A page shared by several IDs retains a single original dialog extent.
func (m *Machine) associatePage(book *notebook, id int) {
    if m.books[book.handle] != book || id < firstBookPage || id > len(book.pages) {
        return
    }

    page := &book.pages[id - 1]
    h := page.window

    if h == nullHandle || page.style & bkaAutoPageSize == 0 {
        return
    }

    if page.original == nil {
        extent := m.sizes[h]
        page.original = &extent

        for i, other := range book.pages {
            if i != id - 1 && other.window == h && other.original != nil {
                page.original = other.original

                break
            }
        }
    }

    m.positionBookPage(book, h)
}

// positionBookPage moves and resizes the associated PM window. Its parent
// may differ from the notebook, so map the lower left into parent coordinates.
func (m *Machine) positionBookPage(book *notebook, h int) {
    if h == book.handle || h == m.clientHWND || h == m.frameHWND ||
        m.parents[h] == nullHandle || !m.liveWindow(h) || m.isDescendant(book.handle, h) {
        return
    }

    area := m.pageArea(book)

    if area.Empty() {
        return
    }

    pos := pair{area.Min.X, area.Min.Y}
    extent := pair{area.Dx(), area.Dy()}

    if parent := m.parents[h]; parent != book.handle {
        base, other := m.origin(book.handle), m.origin(parent)

        for axis := range pos {
            mapped := int64(base[axis]) - int64(other[axis]) + int64(pos[axis])

            if mapped < math.MinInt32 || mapped > math.MaxInt32 {
                return
            }

            pos[axis] = int(mapped)
        }
    }

    var flags int

    if m.origins[h] != pos {
        flags |= swpMove
    }

    if m.sizes[h] != extent {
        flags |= swpSize
    }

    if flags != 0 {
        m.setWindowPosition(params{h, nullHandle, pos[0], pos[1], extent[0], extent[1], flags})
    }
}

// resizeNotebook notifies the current owner of a changed application area.
// BKN_NEWPAGESIZE passes the notebook HWND in mp2. The owner can associate
// or destroy a page during this call, so read current handles afterward.
func (m *Machine) resizeNotebook(book *notebook) {
    h := book.handle
    owner := m.controlOwner(h)

    if owner != nullHandle {
        m.sendWindowMessage(params{owner, wmControl, m.windowID(h) | bknNewPageSize << wordBits, h})
    }

    for i := range len(book.pages) {
        if m.books[h] != book || !m.liveWindow(h) || i >= len(book.pages) {
            break
        }

        page := book.pages[i]

        if page.style & bkaAutoPageSize != 0 && page.window != nullHandle {
            m.positionBookPage(book, page.window)
        }
    }
}

// pageControls translates the active page from its live parent coordinates.
// Manual pages keep the guest's placement, including the zero origin.
func (p *Presentation) pageControls(item dialogItem, book *notebook) []dialogItem {
    h := book.pages[book.active - 1].window

    if len(p.pages[h]) == 0 {
        return nil
    }

    at, base := p.origin(h), p.origin(book.handle)
    x := item.X + at[0] - base[0]
    y := item.Y + at[1] - base[1]
    items := make([]dialogItem, 0, len(p.pages[h]))

    for _, child := range p.pages[h] {
        child.X += x
        child.Y += y
        items = append(items, child)
    }

    return items
}

// sizeEvent packs the old and new PM client sizes for the notebook class.
// Both dimensions are bounded in PM pels by the shared layout.
func (book *notebook) sizeEvent(before, after pair) event {
    return event{
        book.handle,
        size,
        before[0] & wordMask | before[1] << wordBits,
        after[0] & wordMask | after[1] << wordBits,
    }
}
