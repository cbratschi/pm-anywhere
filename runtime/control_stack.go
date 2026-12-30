package pm

import (
    "image"
    "slices"
)

// stackPath records ancestor ranks from the root to the selected child.
// Putting the parent first paints its background below all descendants.
func (p *Presentation) stackPath(h int, path *[maxWindowDepth]int) []int {
    start := len(path)

    for h != nullHandle && h != hwndDesktop && start > 0 {
        start--

        path[start] = p.windowOrder(h)
        h = p.windowParent(h)
    }

    return path[start:]
}

// compareControls orders controls from back to front. The rank of the first
// different ancestor decides which nested panel receives a shared point.
func (p *Presentation) compareControls(a, b dialogItem) int {
    return p.compareWindows(a.Handle, b.Handle)
}

// compareWindows uses the first pair of differing siblings in the PM tree.
// A parent's own contents always precede those of its children.
func (p *Presentation) compareWindows(a, b int) int {
    if p.windowParent(a) == p.windowParent(b) {
        return p.windowOrder(a) - p.windowOrder(b)
    }

    var left, right [maxWindowDepth]int

    return slices.Compare(p.stackPath(a, &left), p.stackPath(b, &right))
}

// paintOrder returns the live back-to-front stack, leaving the caller's
// resource order and its keyboard navigation list untouched.
func (p *Presentation) paintOrder(items []dialogItem) []dialogItem {
    if !slices.IsSortedFunc(items, p.compareControls) {
        items = slices.Clone(items)

        slices.SortStableFunc(items, p.compareControls)
    }

    return items
}

// controlArea returns the visible PM rectangle of a control within its
// ancestors. The host's top-left conversion happens after this intersection.
func (p *Presentation) controlArea(item dialogItem) image.Rectangle {
    h := item.Handle
    left, bottom := item.X, item.Y
    top := bottom + item.H
    box := image.Rect(left, bottom, left + item.W, top)

    if item.Class == wcComboBox && !item.simpleCombo() {
        //the entry is at the upper edge of the original list rectangle
        box.Min.Y = top - p.comboHeight(h, item.H)
        bottom = top - max(item.H, p.sizes[h][1])
    }

    for range maxWindowDepth {
        parent := p.windowParent(h)

        if parent == nullHandle || parent == p.clientHWND || parent == hwndDesktop ||
            parent == p.frameHWND || parent == p.floating {
            return box
        }

        origin := p.origins[h]
        size := p.sizes[parent]
        left -= origin[0]
        bottom -= origin[1]
        box = box.Intersect(image.Rect(left, bottom, left + size[0], bottom + size[1]))

        if box.Empty() {
            return image.Rectangle{}
        }

        h = parent
    }

    return image.Rectangle{}
}

// pickControl returns the uppermost stock control or notebook tab at a
// PM client point. A disabled control still occludes the control underneath.
// Page children participate with their active page's position and ancestry.
func (m *Machine) pickControl(client int, items []dialogItem, x, y int) (dialogItem, bookTab) {
    var top dialogItem
    var tab bookTab

    front := func(item dialogItem) bool {
        return top.Handle == nullHandle || m.compareControls(top, item) < 0
    }

    for _, item := range items {
        if item.Style & wsVisible == 0 {
            continue
        }

        book := m.books[item.Handle]

        if book == nil {
            if m.controlHit(item, x, y) && front(item) {
                top = item
            }

            continue
        }

        tabs, page := m.bookLayout(item, book)

        for _, child := range page {
            if m.controlHit(child, x, y) && front(child) {
                top = child
            }
        }

        if !front(item) {
            continue
        }

        //the active tab overlaps its neighbors along the slanted ends
        for i := len(tabs) - 1; i >= 0; i-- {
            if m.tabHit(item, tabs[i], x, y) {
                top, tab = item, tabs[i]

                break
            }
        }
    }

    if top.Handle != nullHandle {
        var panels []clientPane

        if client == m.clientHWND && m.hasClientPanes() {
            panels = m.clientPanes(m.InBrowser())
        } else if client != nullHandle && client != m.clientHWND && client == m.toolbarHandle() {
            panels = m.stripPanes(client)
        }

        //a registered panel can cover a stock control with its margin alone
        point := image.Pt(x, m.sizes[client][1] - 1 - y)

        for _, pane := range panels {
            if point.In(pane.clip) && m.compareWindows(top.Handle, pane.handle) < 0 {
                return dialogItem{}, bookTab{}
            }
        }
    }

    return top, tab
}

// controlPlane builds the rectangular face and effective ancestor clip of
// one PM child. Group boxes and decorative static controls are transparent.
func (p *Presentation) controlPlane(item dialogItem, height int) clientPane {
    nominal := image.Rect(item.X, height - item.Y - item.H, item.X + item.W, height - item.Y)
    area := p.controlArea(item)
    clip := image.Rect(area.Min.X, height - area.Max.Y, area.Max.X, height - area.Min.Y)

    if item.Style & wsVisible == 0 || item.W <= 0 || item.H <= 0 {
        clip = image.Rectangle{}
    }

    kind := item.Style & staticKindMask

    return clientPane{
        handle: item.Handle,
        box:    nominal,
        clip:   clip,
        transparent: item.Class == wcStatic && kind != ssText &&
            (kind < ssFgndRect || kind > ssBkgndRect),
    }
}

// controlClips interleaves stock controls and guest-painted windows before
// computing occlusion. The painter receives disjoint areas in client pels.
// A nil stock clip denotes the entire face. An empty non-nil one hides it.
func (p *Presentation) controlClips(v *ClientView, items []dialogItem, custom []clientPane) [][]image.Rectangle {
    stock, panels := p.controlRegions(v.Height, items, custom)

    p.staticPaintClips(v, items, custom, stock)

    if len(custom) != 0 {
        p.paintPanes(v, custom, panels)
    }

    return stock
}

// controlRegions computes the disjoint visible parts in each input's
// original order without painting. A nil stock clip means full exposure.
// Separately hosted buttons and the control painter share this same stack.
func (p *Presentation) controlRegions(
    height int,
    items []dialogItem,
    custom []clientPane,
) ([][]image.Rectangle, [][]image.Rectangle) {
    if len(items) == 0 {
        return nil, exposedPanes(custom)
    }

    panes := make([]clientPane, len(items), len(items) + len(custom))

    for i, item := range items {
        panes[i] = p.controlPlane(item, height)
    }

    var visible, panels [][]image.Rectangle

    if len(custom) == 0 {
        visible = exposedPanes(panes)
    } else {
        planes := append(panes, custom...)
        order := make([]int, len(planes))

        for i := range order {
            order[i] = i
        }

        slices.SortStableFunc(order, func(i, j int) int {
            return p.compareWindows(planes[i].handle, planes[j].handle)
        })

        sorted := make([]clientPane, len(planes))

        for i, index := range order {
            sorted[i] = planes[index]
        }

        visible = make([][]image.Rectangle, len(planes))

        for i, parts := range exposedPanes(sorted) {
            visible[order[i]] = parts
        }

        panels = visible[len(items):]
        visible = visible[:len(items)]
    }

    for i, pane := range panes {
        visible[i] = controlRegion(pane.box, visible[i])
    }

    return visible, panels
}
