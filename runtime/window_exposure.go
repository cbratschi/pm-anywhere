package pm

import "image"

// windowCover identifies the old area protected by a visible child.
// The coordinates are relative to the parent even when the child moves
// across parents or disappears before the repaint can run.
type windowCover struct {
    parent int
    order  int
    bounds image.Rectangle
}

// windowCover snapshots a drawn child's old position for exposure damage.
func (p *Presentation) windowCover(h int) windowCover {
    parent := p.windowParent(h)

    if parent == nullHandle || parent == hwndObject ||
        p.destroying[h] || p.values[pair{h, qwlStyle}] & wsVisible == 0 {
        return windowCover{}
    }

    return windowCover{
        parent: parent,
        order:  p.windowOrder(h),
        bounds: p.windowRect(h),
    }
}

// uncoverWindow invalidates previously protected pels behind a moved,
// resized, raised, lowered or hidden child. A window with WS_CLIPSIBLINGS
// can lose its own occluder when it moves forward in the sibling chain.
func (p *Presentation) uncoverWindow(h int, before windowCover) {
    after := p.windowCover(h)

    if before == after {
        return
    }

    p.clipRevision++

    p.exposeBehind(h, before, after)
}

// exposeReparented refreshes clips even when WinSetParent suppresses
// redrawing. A visible child can regain a screen surface without a size
// change, including when its new parent is still awaiting WM_FORMATFRAME.
func (m *Machine) exposeReparented(h int, before windowCover, redraw bool) {
    m.clipRevision++

    if !redraw {
        return
    }

    m.exposeBehind(h, before, m.windowCover(h))

    if (m.procs[h] != nullPointer || m.userButton(h)) &&
        !m.clientRect(h).Empty() && m.liveWindow(h) && m.winIsWindowVisible(params{h}) == pmTrue {
        m.invalidateParts(h, nil)
    }
}

// exposeBehind invalidates previously clipped parent and sibling regions
// after the new geometry and stacking order have taken effect.
func (p *Presentation) exposeBehind(h int, before, after windowCover) {
    if before.bounds.Empty() || !p.liveWindow(before.parent) {
        return
    }

    uncovered := []image.Rectangle{before.bounds}

    if before.parent == after.parent {
        uncovered = splitRect(nil, before.bounds, after.bounds)
    }

    if p.values[pair{before.parent, qwlStyle}] & wsClipChildren != 0 {
        p.exposeParts(before.parent, image.Point{}, uncovered)
    }

    sameParent := before.parent == after.parent
    raised := sameParent && after.order > before.order &&
        p.values[pair{h, qwlStyle}] & wsClipSiblings != 0

    for other, parent := range p.parents {
        if parent != before.parent || other == h || p.hiddenWindow(other) || p.destroying[other] {
            continue
        }

        order := p.windowOrder(other)

        //each crossed sibling takes a rank between the old position
        //inclusive and the new one exclusive
        if raised && order >= before.order && order < after.order {
            covered := before.bounds.Intersect(p.windowRect(other))

            if !covered.Empty() {
                p.exposeParts(h, after.bounds.Min, []image.Rectangle{covered})
            }
        }

        if order > before.order || p.values[pair{other, qwlStyle}] & wsClipSiblings == 0 {
            continue
        }

        parts := uncovered

        if sameParent && order > after.order {
            parts = []image.Rectangle{before.bounds}
        }

        p.exposeParts(other, p.windowRect(other).Min, parts)
    }
}

// exposeParts transfers damage into the guest's local coordinate system.
// System controls with no window procedure are projected from live state.
func (p *Presentation) exposeParts(h int, origin image.Point, parts []image.Rectangle) {
    if p.procs[h] == nullPointer || p.destroying[h] || p.hiddenWindow(h) {
        return
    }

    var local []image.Rectangle

    for _, part := range parts {
        if r := part.Sub(origin).Intersect(p.clientRect(h)); !r.Empty() {
            local = append(local, r)
        }
    }

    if len(local) != 0 {
        p.invalidateParts(h, local)
    }
}
