package pm

import (
    "image"
    "slices"
)

// wsClipChildren prevents implicit propagation to child windows. An explicit
// TRUE in the PM API still requests a recursive update.
const wsClipChildren = 0x20000000 // WS_CLIPCHILDREN

// windowUpdate retains damage separately from the coalesced message queue.
// A full update follows size changes without allocating a rectangle slice.
// Partial updates contain disjoint rectangles in lower-left window coordinates.
type windowUpdate struct {
    full     bool
    parts    []image.Rectangle
    observed bool // The guest queried this revision before validating it.
    newer    bool // Another invalidation occurred after the last query.
    sending  bool // A synchronous update is inside the guest procedure.
}

// clientRect returns the local extent, including the virtual desktop.
func (p *Presentation) clientRect(hwnd int) image.Rectangle {
    size := p.sizes[hwnd]

    if hwnd == hwndDesktop {
        size = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
    }

    return image.Rectangle{Max: image.Pt(size[0], size[1])}
}

// regionBounds returns the smallest enclosing rectangle, or an empty RECTL.
func regionBounds(parts []image.Rectangle) image.Rectangle {
    var bounds image.Rectangle

    for _, r := range parts {
        bounds = bounds.Union(r)
    }

    return bounds
}

// invalidateAll records full damage without enqueueing a second WM_PAINT.
func (p *Presentation) invalidateAll(hwnd int) {
    if c := p.controls[hwnd]; c.ownerList() {
        c.port.page = nil
    }

    previous := p.updates[hwnd]
    p.updates[hwnd] = windowUpdate{full: true, newer: previous.observed || previous.newer}
}

// removePaint removes the coalesced notification and keeps the order of
// unrelated events, including mouse releases queued after a paint.
func (p *Presentation) removePaint(hwnd int) {
    for i, msg := range p.queue {
        if msg.event == (event{hwnd, paint}) {
            p.queue = slices.Delete(p.queue, i, i + 1)

            return
        }
    }
}

// finishUpdate retires only the damage known at entry. Guest callbacks can
// subsequently invalidate the same window while it is being painted.
func (p *Presentation) finishUpdate(hwnd int) {
    delete(p.updates, hwnd)

    p.removePaint(hwnd)
}

// updateParts returns the current disjoint damage in local coordinates.
// The caller must copy partial damage before handing it to a mutable region.
func (p *Presentation) updateParts(hwnd int) []image.Rectangle {
    area := p.updates[hwnd]

    if area.full {
        if bounds := p.clientRect(hwnd); !bounds.Empty() {
            return []image.Rectangle{bounds}
        }

        return nil
    }

    return area.parts
}

// observeUpdate starts a validation snapshot without consuming the paint.
func (p *Presentation) observeUpdate(hwnd int) []image.Rectangle {
    area := p.updates[hwnd]
    area.observed, area.newer = true, false
    p.updates[hwnd] = area

    return p.updateParts(hwnd)
}

// invalidateParts unions already clipped input with the pending damage.
// If a guest exceeds the region budget, repaint the window conservatively.
func (p *Presentation) invalidateParts(hwnd int, parts []image.Rectangle) {
    previous := p.updates[hwnd]

    if parts == nil || previous.full {
        p.invalidateAll(hwnd)
    } else {
        combined, ok := combineParts(previous.parts, parts, regionUnion)

        if !ok {
            p.invalidateAll(hwnd)
        } else {
            if c := p.controls[hwnd]; c.ownerList() {
                c.port.page.invalidateRows(parts)
            }

            p.updates[hwnd] = windowUpdate{
                parts: combined,
                newer: previous.observed || previous.newer,
            }
        }
    }

    p.enqueue(event{hwnd, paint}, p.pointer)
}

// validateParts subtracts a region from a stable snapshot. A rectangle
// validated against an older query must not consume a newer invalidation.
func (p *Presentation) validateParts(hwnd int, parts []image.Rectangle) {
    old := p.updates[hwnd]

    if old.newer || !old.full && len(old.parts) == 0 {
        return
    }

    if parts == nil {
        p.finishUpdate(hwnd)

        return
    }

    remaining, ok := subtractRegion(p.updateParts(hwnd), parts)

    if !ok {
        return
    }

    if len(remaining) == 0 {
        p.finishUpdate(hwnd)

        return
    }

    p.updates[hwnd] = windowUpdate{parts: remaining, observed: old.observed}

    p.enqueue(event{hwnd, paint}, p.pointer)
}

// clippedParts copies a disjoint region into window coordinates. A nil
// source denotes the entire window. A non-nil empty result covers no pixels.
func clippedParts(parts []image.Rectangle, bounds image.Rectangle) []image.Rectangle {
    if parts == nil {
        return nil
    }

    local := make([]image.Rectangle, 0, len(parts))

    for _, r := range parts {
        if cut := r.Intersect(bounds); !cut.Empty() {
            if cut == bounds {
                return nil
            }

            local = append(local, cut.Sub(bounds.Min))
        }
    }

    return local
}

// updateOperation selects the effect on each affected window in the subtree.
type updateOperation func(*Presentation, int, []image.Rectangle)

// changeUpdate clips the input to each window before applying the same
// operation to descendants. The depth limit also bounds malformed hierarchies.
func (p *Presentation) changeUpdate(
    hwnd int,
    local []image.Rectangle,
    descendants bool,
    change updateOperation,
    depth int,
) {
    if depth >= maxWindowDepth || local != nil && len(local) == 0 {
        return
    }

    change(p, hwnd, local)

    if !descendants && p.values[pair{hwnd, qwlStyle}] & wsClipChildren != 0 {
        return
    }

    for _, child := range p.windowChildren(hwnd) {
        bounds := p.windowRect(child)

        if bounds.Empty() {
            continue
        }

        parts := clippedParts(local, bounds)

        p.changeUpdate(child, parts, descendants, change, depth + 1)
    }
}

// applyUpdate validates the target and translates a null input into full damage.
func (m *Machine) applyUpdate(p params, parts []image.Rectangle, change updateOperation) int {
    view := m.messageFrame(p[0])

    if !view.liveWindow(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    local := clippedParts(parts, view.clientRect(p[0]))

    view.changeUpdate(p[0], local, p[2] != pmFalse, change, 0)

    return pmTrue
}

// updateRect reads a guest RECTL. A null pointer selects the entire window.
func (m *Machine) updateRect(at int) []image.Rectangle {
    if at == nullPointer {
        return nil
    }

    return []image.Rectangle{m.gpiRect(at)}
}

// winInvalidateRect adds the requested pixels to the pending update region.
func (m *Machine) winInvalidateRect(p params) int {
    return m.applyUpdate(p, m.updateRect(p[1]), (*Presentation).invalidateParts)
}

// winInvalidateRegion copies the supplied GPI region, or invalidates the
// complete window for NULLHANDLE. Empty regions leave the queue unchanged.
func (m *Machine) winInvalidateRegion(p params) int {
    if p[1] == nullHandle {
        return m.applyUpdate(p, nil, (*Presentation).invalidateParts)
    }

    switch m.regionType(p[1]) {
        case regionError:
            return m.pmFailure(pmerrInvRegion)

        case regionEmpty:
            return pmTrue
    }

    return m.applyUpdate(p, m.regionParts(p[1]), (*Presentation).invalidateParts)
}

// winValidateRect removes only pixels covered by the guest's validation.
func (m *Machine) winValidateRect(p params) int {
    return m.applyUpdate(p, m.updateRect(p[1]), (*Presentation).validateParts)
}

// winQueryUpdateRect reports the current update bounds. A fully valid
// window returns FALSE and an empty rectangle, independent of its geometry.
func (m *Machine) winQueryUpdateRect(p params) int {
    view := m.messageFrame(p[0])

    if !view.liveWindow(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    bounds := regionBounds(view.observeUpdate(p[0]))

    if p[1] != nullPointer {
        m.putGPIRect(p[1], bounds)
    }

    if bounds.Empty() {
        return pmFalse
    }

    return pmTrue
}

// winQueryUpdateRegion copies the pending rectangles to a live guest region
// and returns its GPI complexity, preserving any holes in the update.
func (m *Machine) winQueryUpdateRegion(p params) int {
    view := m.messageFrame(p[0])

    if !view.liveWindow(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if m.regionType(p[1]) == regionError {
        return m.pmFailure(pmerrInvRegion)
    }

    return m.replaceRegion(p[1], slices.Clone(view.observeUpdate(p[0])))
}

// winUpdateWindow delivers a pending paint synchronously in the owning frame.
// The delivery guard also covers a paint already removed by WinGetMsg.
func (m *Machine) winUpdateWindow(p params) int {
    hwnd := p[0]
    view := m.messageFrame(hwnd)

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    pending := view.updates[hwnd]

    if pending.sending || !pending.full && len(pending.parts) == 0 {
        return pmTrue
    }

    view.removePaint(hwnd)

    pending.sending = true
    view.updates[hwnd] = pending

    m.sendWindowMessage(params{hwnd, paint})

    //a nested invalidation or partial validation replaces the pending revision
    if view.updates[hwnd].sending {
        view.finishUpdate(hwnd)
    }

    return pmTrue
}
