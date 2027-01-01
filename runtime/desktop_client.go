package pm

import "image"

// DesktopClient reports whether the current host surface belongs to a
// registered desktop window without a WC_FRAME or FID_CLIENT.
func (p *Presentation) DesktopClient() bool {
    h := p.desktopWindow

    return h != nullHandle && h == p.clientHWND && p.parents[h] == hwndDesktop && !p.destroying[h]
}

// DesktopBounds returns the original window and desktop rectangles in PM
// pels from the lower left, plus the live QWL_STYLE bits. A framed client
// has no desktop placement of its own and returns zero values.
func (p *Presentation) DesktopBounds() (window, screen image.Rectangle, style uint32) {
    if !p.DesktopClient() {
        return image.Rectangle{}, image.Rectangle{}, 0
    }

    style = uint32(p.values[pair{p.clientHWND, qwlStyle}])

    return p.windowRect(p.clientHWND), p.windowRect(hwndDesktop), style
}

// DesktopPlacement projects an unframed top-level window onto a host work
// area. Width and Height are PM pels. Left and Top are fractions of unused
// space on each axis, measured from the top left. This keeps a window at
// either edge attached to that edge when the host size changes.
type DesktopPlacement struct {
    Width, Height int
    Left, Top     float64
    Visible       bool
}

// desktopAnchor converts one offset to a fraction of the remaining space.
// Center an axis that occupies the entire PM screen. When a window can
// extend beyond that screen, keep its visible origin within the host.
func desktopAnchor(offset, available int) float64 {
    const (
        nearEdge = 0
        center   = 0.5
    )

    if available <= 0 {
        return center
    }

    return float64(min(max(offset, nearEdge), available)) / float64(available)
}

// Placement reports the guest-controlled size and position for a registered
// desktop window. Ordinary frame clients have no independent placement.
func (p *Presentation) Placement() (DesktopPlacement, bool) {
    if !p.DesktopClient() {
        return DesktopPlacement{}, false
    }

    window, screen, style := p.DesktopBounds()
    size := p.desktopSize()
    placement := DesktopPlacement{
        Width:   size[0],
        Height:  size[1],
        Left:    desktopAnchor(window.Min.X - screen.Min.X, screen.Dx() - window.Dx()),
        Top:     desktopAnchor(screen.Max.Y - window.Max.Y, screen.Dy() - window.Dy()),
        Visible: style & wsVisible != 0 && size != (pair{}),
    }

    return placement, true
}

// TakeFramePosition consumes a manual frame's SWP_MOVE once. Use the final
// guest size even when SWP_SIZE and SWP_MOVE came in separate calls. Return
// fractions of free space so each host can include its own frame borders.
// Later paints and size-only changes preserve a user's drag.
func (p *Presentation) TakeFramePosition() (left, top float64, pending bool) {
    if !p.moveFrame {
        return 0, 0, false
    }

    p.moveFrame = false
    window := p.windowRect(p.frameHWND)

    if p.FixedDialog() || p.fullScreen || p.workerFrame || p.destroying[p.frameHWND] || window.Empty() {
        return 0, 0, false
    }

    screen := p.windowRect(hwndDesktop)
    left = desktopAnchor(window.Min.X - screen.Min.X, screen.Dx() - window.Dx())
    top = desktopAnchor(screen.Max.Y - window.Max.Y, screen.Dy() - window.Dy())

    return left, top, true
}

// detectDesktopClient projects a sole, unowned top-level guest class at
// a main queue idle turn. Waiting for the queue to drain lets an
// application create its frame after its helpers. Never pick a sibling by
// map order, replace an existing client or treat an owned popup as a task.
func (m *Machine) detectDesktopClient() {
    if m.clientHWND != client || m.frameHWND != frame || m.previous != nil || m.modal != nil ||
        m.parents[frame] != nullHandle || m.parents[client] != nullHandle ||
        m.procs[client] != nullPointer || m.procs[frame] != nullPointer ||
        m.systemClasses[frame] == wcFrame || m.manualFrame || m.viewer != nil {
        return
    }

    selected := nullHandle
    screen := m.windowRect(hwndDesktop)

    for h, parent := range m.parents {
        owner := m.owners[h]

        if parent != hwndDesktop || owner != nullHandle && owner != hwndDesktop ||
            m.systemClasses[h] != registeredClass || m.fields[h].class == "" ||
            m.values[pair{h, qwlStyle}] & wsVisible == 0 ||
            m.desktopChild(h) == nullHandle || !m.windowRect(h).Overlaps(screen) {
            continue
        }

        if selected != nullHandle {
            return
        }

        selected = h
    }

    if selected == nullHandle {
        return
    }

    m.clientHWND = selected
    m.desktopWindow = selected

    m.requestDesktopSize()

    if m.focus == client {
        m.focus = selected
    }
}

// desktopSize keeps the guest's SWP independent of the rendering limit.
// An empty or oversized window cannot allocate a host drawing surface.
func (p *Presentation) desktopSize() pair {
    size := p.sizes[p.clientHWND]

    if size[0] <= 0 || size[0] > maxSurfaceAxis || size[1] <= 0 || size[1] > maxSurfaceAxis {
        return pair{}
    }

    return size
}

// requestDesktopSize forwards guest sizing to a host that has no real
// frame. Keep the internal frame extent in sync for suspended dialogs.
func (p *Presentation) requestDesktopSize() {
    p.clientRequest = p.desktopSize()
    p.sizes[p.frameHWND] = p.clientRequest
}

// detachDesktopClient releases a host projection after destroying or
// reparenting its original HWND. A later window can claim the same host.
func (p *Presentation) detachDesktopClient(h int) {
    if h == nullHandle || p.desktopWindow != h {
        return
    }

    p.desktopWindow = nullHandle
    p.clientRequest = pair{}
    p.sizes[p.frameHWND] = p.sizes[client]

    if p.clientHWND == h {
        p.clientHWND = client
    }

    if p.focus == h {
        p.focus = client
    }
}
