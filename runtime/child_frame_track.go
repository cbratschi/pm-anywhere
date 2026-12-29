package pm

import "image"

// hasChildFrames enables pointer tracking only where a visible nested
// WC_FRAME can participate in the current presentation.
func (p *Presentation) hasChildFrames() bool {
    for h, control := range p.controls {
        if control.frame != nil && p.visibleClientChild(h) {
            return true
        }
    }

    return false
}

// childFrameHit returns the top child frame and the TF_* edges that can
// move at a host client coordinate. Caption buttons and client controls
// keep their own input behavior. PM coordinates increase upwards.
func (p *Presentation) childFrameHit(x, y int) (int, int) {
    point := image.Pt(x, p.sizes[p.clientHWND][1] - 1 - y)
    h := p.windowAt(p.clientHWND, point, true)
    frame := p.containingFrame(h)
    state := p.childFrame(frame)

    if state == nil || p.Disabled[frame] || p.values[pair{frame, qwlStyle}] & (wsMaximized | wsMinimized) != 0 {
        return nullHandle, 0
    }

    if h == p.children[pair{frame, fidTitleBar}] {
        return frame, tfMove
    }

    if h != frame || state.flags & fcfSizeBorder == 0 {
        return nullHandle, 0
    }

    origin, child := p.origin(p.clientHWND), p.origin(frame)
    point = point.Add(image.Pt(origin[0] - child[0], origin[1] - child[1]))
    edge, _ := frameTrimFor(state.flags)
    size := p.sizes[frame]

    var flags int

    if point.X < edge[0] {
        flags |= tfLeft
    } else if point.X >= size[0] - edge[0] {
        flags |= tfRight
    }

    if point.Y < edge[1] {
        flags |= tfBottom
    } else if point.Y >= size[1] - edge[1] {
        flags |= tfTop
    }

    return frame, flags
}

// childSizePointer maps the same edge flags used by WM_TRACKFRAME to
// OS/2 system cursors. The ordinary title bar retains its arrow.
func childSizePointer(flags int) int {
    switch flags {
        case tfLeft, tfRight:
            return systemPointerBase + sptrSizeWE

        case tfTop, tfBottom:
            return systemPointerBase + sptrSizeNS

        case tfTop | tfLeft, tfBottom | tfRight:
            return systemPointerBase + sptrSizeNWSE

        case tfTop | tfRight, tfBottom | tfLeft:
            return systemPointerBase + sptrSizeNESW
    }

    return systemPointerBase + sptrArrow
}

// childTrackInfo supplies WM_QUERYTRACKINFO in the coordinate space of
// the owning client. The application can change any of these constraints.
func (m *Machine) childTrackInfo(frame, flags, address int) int {
    if address == nullPointer {
        return pmFalse
    }

    area := m.sizes[m.parents[frame]]
    bounds := m.windowRect(frame)
    dx, dy := systemValue(svCxBorder), systemValue(svCyBorder)
    edge, header := frameTrimFor(m.childFrame(frame).flags)
    menu := m.children[pair{frame, fidSysMenu}]
    buttons := m.children[pair{frame, fidMinMax}]
    minWidth := 2 * edge[0] + m.sizes[menu][0] + m.sizes[buttons][0] + systemValue(svCxMinMaxButton)
    minHeight := 2 * edge[1] + header

    m.words(address,
        dx, dy, dx, dy, dx, dy,
        bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Max.Y,
        0, 0, area[0], area[1],
        minWidth, minHeight, area[0], area[1],
        flags,
    )

    return pmTrue
}

// trackChildFrame uses the same WinTrackRect loop, outline, arrow keys and
// Escape handling as a top-level dialog. Only an accepted change moves the
// guest window. Its owner can veto the operation through WM_QUERYTRACKINFO.
func (m *Machine) trackChildFrame(frame, flags int) int {
    parent := m.parents[frame]
    mode := flags & tfMove

    if mode == 0 || m.windows.tracking != nil ||
        m.values[pair{frame, qwlStyle}] & (wsMaximized | wsMinimized) != 0 ||
        mode != tfMove && m.childFrame(frame).flags & fcfSizeBorder == 0 {
        return pmFalse
    }

    if m.send(frame, wmQueryTrackInfo, flags, frameSWP) == pmFalse ||
        m.trackRectangle(parent, frameSWP) == pmFalse || m.parents[frame] != parent {
        return pmFalse
    }

    bounds := m.gpiRect(frameSWP + trackRectOffset)

    if bounds.Empty() || bounds.Dx() > maxSurfaceAxis || bounds.Dy() > maxSurfaceAxis {
        return pmFalse
    }

    change := swpMove

    if mode != tfMove {
        change |= swpSize
    }

    m.setWindowPosition(params{frame, hwndTop, bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy(), change})

    return pmTrue
}
