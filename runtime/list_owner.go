package pm

import (
    "image"
    "slices"
)

// ownerList distinguishes an LS_OWNERDRAW list box from the unrelated
// controls that use the same style bit in their own class.
func (c *standardControl) ownerList() bool {
    return c != nil && c.Class == wcListBox && c.Style & lsOwnerDraw != 0
}

// measureListItem sends WM_MEASUREITEM for a changed item. OS/2 uses
// one size for all rows. The low and high halves of the result are signed
// SHORT values in logical pels. A nonpositive result keeps default sizing.
func (m *Machine) measureListItem(c *standardControl, row int) {
    if !c.ownerList() || m.destroying[c.Handle] {
        return
    }

    c.port.page = nil
    owner := m.controlOwner(c.Handle)

    if owner == nullHandle || m.procs[owner] == nullPointer {
        return
    }

    size := m.send(owner, wmMeasureItem, c.ID & wordMask, row & wordMask)
    height := int(int16(size))
    width := int(int16(size >> wordBits))

    if m.controls[c.Handle] != c {
        return
    }

    if height > 0 && height <= maxSurfaceAxis {
        c.port.height = max(height, m.face(c.Handle).Metrics().Height())
    }

    if width > 0 && width <= maxSurfaceAxis && c.horizontalList() {
        c.port.width = width
    }
}

// The 32-bit OWNERITEM in PMWIN.H contains six ULONG or handle fields,
// a RECTL, a LONG row index and the item's application-defined handle.
const (
    ownerStateOffset    = 2 * dwordBytes // fsState follows HWND and HPS.
    ownerOldStateOffset = ownerStateOffset + 2 * dwordBytes
    noOwnerAttribute    = 0 // The menu attributes do not apply to list items.
)

// ownerRow records what the guest actually painted. A false drawn flag
// requests PM's default text even in an LS_OWNERDRAW control.
type ownerRow struct {
    selected bool
    drawn    bool
    inverted bool
    dirty    bool // A partial PM invalidation requested this row again.
}

// ownerPage holds only the visible state of the last list paint. The GPI
// marks and labels stay with the window and can be replayed at any density.
type ownerPage struct {
    layout listLayout
    rows   []ownerRow
}

// listLayout describes the inside of a list in lower-left PM coordinates.
// Width includes the horizontally scrollable part outside the clip.
type listLayout struct {
    bounds image.Rectangle
    left   int
    width  int
    top    int
    cell   int
    limit  int // Index just past the last partially visible row.
}

// ownerLayout resolves the current list extent, row origin and visible
// column range without querying a host widget or invoking guest code.
func (p *Presentation) ownerLayout(c *standardControl) listLayout {
    size := p.sizes[c.Handle]
    insetX, insetY := listRim, listRim
    box := image.Rectangle{
        Min: image.Pt(insetX, c.listBarHeight(size[1]) + insetY),
        Max: image.Pt(size[0] - ChoiceBarWidth - insetX, size[1] - insetY),
    }

    if box.Empty() || size[0] > maxSurfaceAxis || size[1] > maxSurfaceAxis {
        return listLayout{}
    }

    layout := listLayout{
        bounds: box,
        width:  box.Dx(),
        top:    max(0, c.topIndex()),
        cell:   p.listCellHeight(c.Handle, c),
    }

    if c.horizontalList() {
        layout.width = max(layout.width, p.listWidth(c))
        layout.left = min(c.port.left, layout.width - box.Dx())
    }

    layout.limit = min(len(c.items), layout.top + (box.Dy() + layout.cell - 1) / layout.cell)

    return layout
}

// invalidateRows records the rows touched by disjoint PM invalidations.
// Both the pending update and OWNERITEM rectangles use lower-left pels.
func (page *ownerPage) invalidateRows(parts []image.Rectangle) {
    if page == nil {
        return
    }

    layout := page.layout

    for _, part := range parts {
        area := part.Intersect(layout.bounds)

        if area.Empty() {
            continue
        }

        first := (layout.bounds.Max.Y - area.Max.Y) / layout.cell
        last := (layout.bounds.Max.Y - area.Min.Y - 1) / layout.cell

        for i := first; i <= last && i < len(page.rows); i++ {
            page.rows[i].dirty = true
        }
    }
}

// selectedItem returns the PM highlight independently of the list cursor.
func (c *standardControl) selectedItem(row int) bool {
    if c.multipleList() && c.list != nil {
        _, selected := slices.BinarySearch(c.list.rows, row)

        return selected
    }

    return c.selection == row
}

// prepareOwnerLists resolves visible owner draws before the host sees the
// new frame. A horizontal or vertical origin change invalidates the page.
func (m *Machine) prepareOwnerLists() {
    var handles []int

    for _, c := range m.controls {
        if c.ownerList() && c.Style & wsVisible != 0 && m.visibleField(c) &&
            !m.destroying[c.Handle] && !m.hiddenWindow(c.Handle) {
            handles = append(handles, c.Handle)
        }
    }

    slices.Sort(handles)

    for _, h := range handles {
        if c := m.controls[h]; c.ownerList() {
            m.drawListPage(c)
        }
    }
}

// drawListPage sends redraws with matching states and selection changes
// with the previous and new states. PM4 topic 1600 requires clearing the
// former highlight before applying the new one. Recheck the list after
// each guest call because an owner may destroy or repopulate its control.
func (m *Machine) drawListPage(c *standardControl) {
    h := c.Handle
    owner := m.controlOwner(h)
    layout := m.ownerLayout(c)

    if layout.bounds.Empty() {
        return
    }

    page := c.port.page
    repaint := page == nil || page.layout != layout

    if !repaint {
        unchanged := true

        for i, row := range page.rows {
            if row.dirty || row.selected != c.selectedItem(layout.top + i) {
                unchanged = false

                break
            }
        }

        if unchanged {
            return
        }
    }

    if repaint {
        m.clearText(h)

        page = &ownerPage{
            layout: layout,
            rows:   make([]ownerRow, layout.limit - layout.top),
        }
        c.port.page = page
    }

    if owner == nullHandle || m.procs[owner] == nullPointer {
        // A missing owner has the same default processing as a false return.
        for i := range page.rows {
            page.rows[i] = ownerRow{selected: c.selectedItem(layout.top + i)}
        }

        return
    }

    ps := m.borrowWindowPS(windowPS{target: h, relative: hwndTop, standard: true})

    if ps == nullHandle {
        c.port.page = nil

        return
    }

    serial := m.cachedSpaces[ps].serial

    defer m.releaseOwnerPS(ps, serial)

    for _, selecting := range []bool{false, true} {
        for i := range page.rows {
            index := layout.top + i
            selected := c.selectedItem(index)
            previous := page.rows[i]

            if repaint || previous.dirty {
                if selecting {
                    continue
                }

                previous = ownerRow{selected: selected}
            } else if selected != selecting || previous.selected == selected {
                continue
            }

            page.rows[i].dirty = false

            painted := m.drawListItem(c, owner, ps, layout, index, previous, selected)

            if m.controls[h] != c || c.port.page != page || m.destroying[h] {
                return
            }

            if m.cachedSpaces[ps].serial != serial || m.controlOwner(h) != owner {
                c.port.page = nil

                return
            }

            // The owner can invalidate this same row again in WM_DRAWITEM.
            painted.dirty = page.rows[i].dirty
            page.rows[i] = painted
        }

        if repaint {
            break
        }
    }
}

// releaseOwnerPS returns the list's borrowed PS only while it still
// identifies the original graphics state. An owner can destroy the list
// and obtain the recycled handle for another window during WM_DRAWITEM.
func (p *Presentation) releaseOwnerPS(h int, serial uint64) {
    if ps, live := p.cachedSpaces[h]; live && ps.serial == serial {
        p.freeCachedPS(h)
    }
}

// drawListItem fills a 32-bit OWNERITEM in this callback's notification
// slot. The owner can ask PM for selection inversion by returning different
// fsState and fsStateOld values even when it provided the full artwork.
func (m *Machine) drawListItem(
    c *standardControl,
    owner, ps int,
    layout listLayout,
    index int,
    previous ownerRow,
    selected bool,
) ownerRow {
    ptr := frameSWP + frameScratchSize + notificationStride * m.depth
    x := layout.bounds.Min.X - layout.left
    y := layout.bounds.Max.Y - (index - layout.top) * layout.cell
    data := nullHandle

    if index < len(c.handles) {
        data = c.handles[index]
    }

    m.words(ptr,
        c.Handle, ps, guestBool(selected), noOwnerAttribute,
        guestBool(previous.selected), noOwnerAttribute,
        x, y - layout.cell, x + layout.width, y, index, data,
    )

    drawn := m.send(owner, wmDrawItem, c.ID & wordMask, ptr) != pmFalse
    invert := m.word(ptr + ownerStateOffset) != m.word(ptr + ownerOldStateOffset)

    if previous.selected != selected && invert {
        invert = !previous.inverted
    }

    return ownerRow{selected: selected, drawn: drawn, inverted: drawn && invert}
}

// PrepareChoice resolves a scroll initiated by a host list before rendering
// its newly exposed rows. The owner procedure always runs within PM's
// callback budget. Ordinary lists and already painted pages require no CPU.
func (m *Machine) PrepareChoice(handle int) error {
    c := m.controls[handle]

    if !c.ownerList() || m.Busy() || m.stopped || !m.visibleField(c) ||
        m.destroying[handle] || m.hiddenWindow(handle) {
        return nil
    }

    if page := c.port.page; page != nil && page.layout == m.ownerLayout(c) {
        return nil
    }

    return m.runWindowQuery(func() {
        m.drawListPage(c)
    })
}

// paintListPage replays the owner's actual GPI commands into the list
// interior. Translate the full window once so partial rows preserve the
// original text baseline, bitmap source and exact device clipping.
func (p *Presentation) paintListPage(c *standardControl, view ChoiceRows, dst *image.RGBA, dpi, paper int) {
    page := c.port.page
    layout := page.layout
    size := p.sizes[c.Handle]
    origin := image.Pt(layout.bounds.Min.X, size[1] - layout.bounds.Max.Y + view.Offset)
    pane := clientPane{
        handle: c.Handle,
        box:    p.clientRect(c.Handle).Sub(origin),
        clip:   image.Rect(0, 0, view.Width, view.Height),
    }
    layer := ClientView{Width: view.Width, Height: view.Height, face: paper}

    p.paintPanes(&layer, []clientPane{pane}, [][]image.Rectangle{{pane.clip}})

    for i, state := range page.rows {
        if state.inverted {
            layer.Outline = append(layer.Outline, Mark{
                Y:   i * layout.cell - view.Offset,
                W:   view.Width,
                H:   layout.cell,
                RGB: rgbMask,
            })
        }
    }

    layer.PaintAtDPI(dst, dpi)
}
