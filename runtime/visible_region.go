package pm

import (
    "image"
    "maps"
    "slices"
)

// WM_VRNDISABLED suspends drawing to a moving or hidden window.
// WM_VRNENABLED tells a subscribed client to query its new clip.
const (
    wmVRNDisabled = 0x007e
    wmVRNEnabled  = 0x007f
)

// winSetVisibleRegionNotify adds or removes a subscription on a live
// window. The initial visible region is reported once per registration.
func (m *Machine) winSetVisibleRegionNotify(p params) int {
    hwnd := p[0]
    view := m.messageFrame(hwnd)

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if p[1] == pmFalse {
        delete(view.visibility, hwnd)

        return pmTrue
    }

    if view.visibility == nil {
        view.visibility = make(map[int]bool)
    }

    if _, subscribed := view.visibility[hwnd]; !subscribed {
        view.visibility[hwnd] = false

        view.changeVisibility(hwnd, true)
    }

    return pmTrue
}

// changeVisibility notifies subscribed descendants in stable handle order.
// An invisible window remains disabled until the hierarchy becomes visible.
func (p *Presentation) changeVisibility(parent int, ready bool) {
    for _, hwnd := range slices.Sorted(maps.Keys(p.visibility)) {
        if !p.liveWindow(hwnd) || hwnd != parent && !p.isDescendant(hwnd, parent) {
            continue
        }

        enabled := ready && !p.visibleExtent(hwnd).Empty()

        if p.visibility[hwnd] == enabled {
            continue
        }

        p.visibility[hwnd] = enabled
        msg := wmVRNDisabled

        if enabled {
            msg = wmVRNEnabled
        }

        p.post(event{hwnd, msg})
    }
}

// visibleExtent clips a local window rectangle to the virtual desktop and
// each visible ancestor. An unattached object window has no display surface.
func (p *Presentation) visibleExtent(hwnd int) image.Rectangle {
    base := p.origin(hwnd)
    bounds := p.clientRect(hwnd)

    for depth, h := 0, hwnd; depth < maxWindowDepth; depth++ {
        if h == hwndDesktop {
            return bounds.Intersect(p.clipWindowRect(h, base))
        }

        if h == hwndObject || h == nullHandle || p.destroying[h] {
            return image.Rectangle{}
        }

        if style, ok := p.values[pair{h, qwlStyle}]; ok && style & wsVisible == 0 {
            return image.Rectangle{}
        }

        bounds = bounds.Intersect(p.ancestorBounds(h, p.clipWindowRect(h, base)))

        if h == p.frameHWND {
            return bounds.Intersect(p.clipWindowRect(hwndDesktop, base))
        }

        if h == p.clientHWND && p.parents[h] == nullHandle {
            return bounds
        }

        h = p.parents[h]
    }

    return image.Rectangle{}
}

// winQueryVisibleRegion replaces an existing GPI region with the currently
// visible parts of a window. It does not consume pending paint damage.
func (m *Machine) winQueryVisibleRegion(p params) int {
    hwnd := p[0]
    view := m.messageFrame(hwnd)

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if m.regionType(p[1]) == regionError {
        return m.pmFailure(pmerrInvRegion)
    }

    bounds := view.visibleExtent(hwnd)

    if bounds.Empty() {
        return m.replaceRegion(p[1], nil)
    }

    base := view.origin(hwnd)
    parts := []image.Rectangle{bounds}

    for child, parent := range view.parents {
        sibling := parent == view.parents[hwnd] && view.windowOrder(child) > view.windowOrder(hwnd)
        descendant := parent == hwnd && view.values[pair{hwnd, qwlStyle}] & wsClipChildren != 0

        if !sibling && !descendant || view.destroying[child] ||
            view.values[pair{child, qwlStyle}] & wsVisible == 0 {
            continue
        }

        next, ok := subtractRegion(parts, []image.Rectangle{view.clipWindowRect(child, base)})

        if !ok {
            return m.pmFailure(pmerrInvRegion)
        }

        parts = next
    }

    return m.replaceRegion(p[1], parts)
}
