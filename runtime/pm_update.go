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

// validatedWindow holds the disjoint damage left after a successful subtraction.
type validatedWindow struct {
    hwnd      int
    remaining []image.Rectangle
}

// validationPlan stages all affected windows before canceling any WM_PAINT.
// Descendants share the comparison limit and fail the operation as a unit.
type validationPlan struct {
    budget     int
    exhausted  bool
    queueDelta int // Net change in coalesced paints at this stage of validation.
    windows    []validatedWindow
}

// subtract removes covered pixels from a stable snapshot. Validation against
// an older query must not consume a newer invalidation in the same window.
func (v *validationPlan) subtract(p *Presentation, hwnd int, parts []image.Rectangle) {
    old := p.updates[hwnd]

    if v.exhausted || old.newer || !old.full && len(old.parts) == 0 {
        return
    }

    var remaining []image.Rectangle

    if parts != nil {
        var ok bool

        remaining, ok = subtractRegionWithin(p.updateParts(hwnd), parts, &v.budget)

        if !ok {
            v.exhausted = true

            return
        }
    }

    //a guest may have dequeued the old paint and filled the queue since then
    queued := slices.ContainsFunc(p.queue, func(msg queuedMessage) bool {
        return msg.event == (event{hwnd, paint})
    })

    if len(remaining) == 0 && queued {
        v.queueDelta--
    } else if len(remaining) != 0 && !queued {
        v.queueDelta++

        if len(p.queue) + v.queueDelta > maxQueuedMessages {
            v.exhausted = true

            return
        }
    }

    v.windows = append(v.windows, validatedWindow{hwnd, remaining})
}

// validateUpdate commits successful subtractions while preserving the last
// query marker even after a complete validation. A later invalidation must
// still survive a second validation based on the old query.
func (m *Machine) validateUpdate(p params, parts []image.Rectangle) int {
    plan := validationPlan{budget: maxRegionComparisons}

    if m.applyUpdate(p, parts, plan.subtract) != pmTrue {
        return pmFalse
    }

    if plan.exhausted {
        return m.pmFailure(pmerrResourceDepletion)
    }

    view := m.messageFrame(p[0])

    for _, change := range plan.windows {
        hwnd := change.hwnd
        observed := view.updates[hwnd].observed

        if len(change.remaining) == 0 {
            view.finishUpdate(hwnd)

            if observed {
                view.updates[hwnd] = windowUpdate{observed: true}
            }

            continue
        }

        view.updates[hwnd] = windowUpdate{parts: change.remaining, observed: observed}

        view.enqueue(event{hwnd, paint}, view.pointer)
    }

    return pmTrue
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

// updateRect checks the Boolean scope and reads the supplied RECTL before
// either operation changes the paint queue. NULL selects the entire window.
func (m *Machine) updateRect(p params) ([]image.Rectangle, int) {
    if p[2] != pmFalse && p[2] != pmTrue {
        return nil, pmerrInvalidFlag
    }

    if p[1] == nullPointer {
        return nil, rcOK
    }

    if !m.guestBuffer(p[1], rectBytes, readAccess) {
        return nil, pmerrInvRect
    }

    return []image.Rectangle{m.gpiRect(p[1])}, rcOK
}

// winInvalidateRect adds the requested pixels to the pending update region.
func (m *Machine) winInvalidateRect(p params) int {
    parts, code := m.updateRect(p)

    if code != rcOK {
        return m.pmFailure(code)
    }

    return m.applyUpdate(p, parts, (*Presentation).invalidateParts)
}

// updateRegionOwner finds an existing HRGN without switching the active
// window. An owner PS can create a region while its dialog is active.
func (p *Presentation) updateRegionOwner(id int) *Presentation {
    if id == nullHandle {
        return nil
    }

    if _, ok := p.regions[id]; ok {
        return p
    }

    for view := range p.messageFrames {
        if _, ok := view.regions[id]; ok {
            return view
        }
    }

    return nil
}

// updateRegionParts checks the documented Boolean scope and resolves a
// caller-owned HRGN. PM documents NULLHANDLE as the entire window only for
// WinInvalidateRegion. A real empty HRGN never selects the whole window.
func (m *Machine) updateRegionParts(p params, allowNull bool) ([]image.Rectangle, int) {
    if p[2] != pmFalse && p[2] != pmTrue {
        return nil, pmerrInvalidFlag
    }

    if allowNull && p[1] == nullHandle {
        return nil, rcOK
    }

    owner := m.updateRegionOwner(p[1])

    if owner == nil {
        return nil, pmerrInvRegion
    }

    parts := owner.regionParts(p[1])

    if parts == nil {
        parts = []image.Rectangle{}
    }

    return parts, rcOK
}

// winInvalidateRegion copies the supplied GPI region, or invalidates the
// complete window for NULLHANDLE. Empty regions leave the queue unchanged.
func (m *Machine) winInvalidateRegion(p params) int {
    parts, code := m.updateRegionParts(p, true)

    if code != rcOK {
        return m.pmFailure(code)
    }

    return m.applyUpdate(p, parts, (*Presentation).invalidateParts)
}

// winValidateRect removes only pixels covered by the guest's validation.
func (m *Machine) winValidateRect(p params) int {
    parts, code := m.updateRect(p)

    if code != rcOK {
        return m.pmFailure(code)
    }

    return m.validateUpdate(p, parts)
}

// winValidateRegion validates the input in window coordinates. Neither the
// HRGN nor the caller's rectangle bands become part of the pending damage.
func (m *Machine) winValidateRegion(p params) int {
    parts, code := m.updateRegionParts(p, false)

    if code != rcOK {
        return m.pmFailure(code)
    }

    return m.validateUpdate(p, parts)
}

// winQueryUpdateRect reports the current update bounds. A fully valid
// window returns FALSE and an empty rectangle, independent of its geometry.
func (m *Machine) winQueryUpdateRect(p params) int {
    view := m.messageFrame(p[0])

    if !view.liveWindow(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if p[1] != nullPointer && !m.guestBuffer(p[1], rectBytes, writeAccess) {
        return m.pmFailure(pmerrInvRect)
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

    owner := m.updateRegionOwner(p[1])

    if owner == nil {
        return m.pmFailure(pmerrInvRegion)
    }

    return owner.replaceRegion(p[1], slices.Clone(view.observeUpdate(p[0])))
}

// winExcludeUpdateRegion removes pending window damage from a device-space
// clip without observing, validating or taking ownership of the damage.
// Only the returned complexity includes temporary visibility and field limits.
func (m *Machine) winExcludeUpdateRegion(p params) int {
    h, hwnd := p[0], p[1]
    view := m.messageFrame(hwnd)

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    space := m.checkedSpace(h)

    if space == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if space.device == nullHandle {
        return m.pmFailure(pmerrPSNotAssociated)
    }

    if m.devices[space.device] == memoryDevice && m.bitmaps[m.values[pair{h, psBitmap}]] == nil {
        return m.pmFailure(pmerrNoBitmapSelected)
    }

    key := pair{h, psClipRegion}
    id := m.values[key]
    parts := m.regionParts(id)

    if id == nullHandle {
        if bounds := m.clipDeviceBounds(h); !bounds.Empty() {
            parts = []image.Rectangle{bounds}
        }
    } else if m.regionType(id) == regionError {
        return m.pmFailure(pmerrInvRegion)
    }

    remaining, ok := subtractRegion(parts, view.updateParts(hwnd))

    if !ok {
        return m.pmFailure(pmerrResourceDepletion)
    }

    //check the visible clip budget before changing the application region
    if _, ok := windowIntersection(remaining, m.paintDamage(h)); !ok {
        return m.pmFailure(pmerrResourceDepletion)
    }

    if !slices.Equal(parts, remaining) {
        if id == nullHandle {
            if len(m.regions) >= maxRegions {
                return m.pmFailure(pmerrResourceDepletion)
            }

            id = m.next()
            m.values[key] = id
        }

        m.replaceRegion(id, remaining)
    }

    _, complexity := m.effectiveClip(h)

    return complexity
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
