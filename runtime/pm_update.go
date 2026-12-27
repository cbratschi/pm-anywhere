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

// removePaint removes the coalesced notification and keeps the order of
// unrelated events, including mouse releases queued after a paint.
func (p *Presentation) removePaint(hwnd int) {
    for i, msg := range p.queue {
        if msg == (event{hwnd, paint}) {
            p.queue = slices.Delete(p.queue, i, i + 1)

            return
        }
    }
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
