package pm

import "image"

// childFrame retains the creation flags and normal bounds of
// a WC_FRAME hosted inside another window's client. Its children stay in the
// parent presentation and use the same PM handles as all other controls.
type childFrame struct {
    flags                 int
    icon                  image.Image // Original RT_POINTER when the window has one.
    normalPos, normalSize pair
}

// childFrame returns the layout state only for an embedded frame.
func (p *Presentation) childFrame(handle int) *childFrame {
    if control := p.controls[handle]; control != nil {
        return control.frame
    }

    return nil
}

// registerChildFrame starts the frame above its siblings. A child frame has
// its own owner, title and system menu even when sibling IDs are repeated.
func (p *Presentation) registerChildFrame(handle, id, style, owner int) {
    item := dialogItem{
        Handle: handle,
        ID:     id,
        Class:  wcFrame,
        Style:  style,
    }

    control := p.registerControl(item, owner)
    control.frame = &childFrame{}
}

// standardClient creates FID_CLIENT using the same control and class dispatch
// as WinCreateWindow, including both forms of a predefined PM class.
func (m *Machine) standardClient(frame, class, style int, bounds pair) int {
    return m.childWindow(params{
        frame, class, nullPointer, style | wsVisible,
        0, 0, bounds[0], bounds[1], frame, hwndTop, fidClient,
    })
}

// createChildFrame implements WinCreateStdWindow for a non-desktop parent.
// The optional FID_CLIENT can be a registered class or a PM stock control.
func (m *Machine) createChildFrame(p params) int {
    parent, class, out := p[0], p[3], p[8]

    if !m.liveWindow(parent) || parent != m.clientHWND && !m.isDescendant(parent, m.clientHWND) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    bounds := m.sizes[parent]
    frame := m.childWindow(params{
        parent, systemClassPrefix | wcFrame, p[4], p[1],
        0, 0, bounds[0], bounds[1], parent, hwndTop, p[7],
    })
    state := m.childFrame(frame)

    if p[2] != nullPointer {
        state.flags = m.word(p[2])
    }

    m.createFrameControls(frame, state.flags)
    m.loadFrameResources(frame, state.flags, p[6], p[7])
    m.refreshChildIcon(frame)

    client := nullHandle

    if class != nullPointer {
        client = m.standardClient(frame, class, p[5], bounds)
    }

    if out != nullPointer {
        m.words(out, client)
    }

    m.layoutChildFrame(frame, state)

    return frame
}

// refreshChildIcon resolves the current WM_SETICON pointer at its source
// resolution. A child without a private icon inherits the document icon.
func (m *Machine) refreshChildIcon(handle int) {
    state := m.childFrame(handle)
    state.icon = nil
    pointer := m.iconPointer(handle)

    if pointer == clearedIcon {
        return
    }

    id := m.FrameIconID()

    if pointerTag(pointer) == resourcePointerTag {
        if key, ok := m.pointerKey(pointer); ok {
            id = key
        }
    }

    if m.Image != nil {
        state.icon = m.Image.Icon(id)
    }
}

// clientBounds removes the same standard frame trim for WM_FORMATFRAME
// and WinSetWindowPos. A very small frame has an empty client rectangle.
func (f *childFrame) clientBounds(size pair) image.Rectangle {
    edge, header := frameTrimFor(f.flags)
    left, bottom := edge[0], edge[1]

    return image.Rect(left, bottom, max(left, size[0] - left), max(bottom, size[1] - bottom - header))
}

// layoutChildFrame positions frame controls in bottom-left PM coordinates.
// Only the client receives size notifications. The guest may have subclassed
// it to reflow content during a move, cascade or tile operation.
func (m *Machine) layoutChildFrame(handle int, frame *childFrame) {
    bounds := m.sizes[handle]

    if bounds[0] > maxSurfaceAxis || bounds[1] > maxSurfaceAxis || m.destroying[handle] {
        return
    }

    rect := frame.clientBounds(bounds)
    left, bottom := rect.Min.X, rect.Min.Y
    width, height := rect.Dx(), rect.Dy()
    titleHeight := systemValue(svCyTitleBar)
    titleY := bounds[1] - bottom - titleHeight
    cell := systemValue(svCxMinMaxButton)
    titleX, titleWidth := left, width

    m.layoutActionBar(handle, left, rect.Max.Y, width)

    if menu := m.children[pair{handle, fidSysMenu}]; menu != nullHandle {
        m.origins[menu] = pair{left, titleY}
        m.sizes[menu] = pair{cell, titleHeight}
        titleX += cell
        titleWidth -= cell
    }

    if buttons := m.children[pair{handle, fidMinMax}]; buttons != nullHandle {
        span := cell

        if frame.flags & fcfMinMax == fcfMinMax {
            span += cell
        }

        m.origins[buttons] = pair{left + width - span, titleY}
        m.sizes[buttons] = pair{span, titleHeight}
        titleWidth -= span
    }

    if title := m.children[pair{handle, fidTitleBar}]; title != nullHandle {
        m.origins[title] = pair{titleX, titleY}
        m.sizes[title] = pair{max(0, titleWidth), titleHeight}
    }

    client := m.children[pair{handle, fidClient}]

    if client == nullHandle || client == handle || m.parents[client] != handle || m.destroying[client] ||
        m.origins[client] == (pair{left, bottom}) && m.sizes[client] == (pair{width, height}) {
        return
    }

    m.setWindowPosition(params{client, nullHandle, left, bottom, width, height, swpMove | swpSize})
}

// positionChildFrame expands SWP_MINIMIZE, SWP_MAXIMIZE and SWP_RESTORE
// within the parent. Explicit dimensions on the same SWP take precedence.
func (m *Machine) positionChildFrame(frame *childFrame, p params) params {
    const stateMask = wsMaximized | wsMinimized

    handle, flags := p[0], p[6]

    if flags & (swpMinimize | swpMaximize | swpRestore) == 0 {
        return p
    }

    if m.values[pair{handle, qwlStyle}] & stateMask == 0 {
        frame.normalPos, frame.normalSize = m.origins[handle], m.sizes[handle]
    }

    pos, bounds := frame.normalPos, frame.normalSize

    if flags & swpMaximize != 0 {
        pos, bounds = pair{}, m.sizes[m.parents[handle]]
    } else if flags & swpMinimize != 0 {
        pos, bounds = m.iconPlacement(handle, image.Point{})

        if bounds == (pair{}) {
            p[6] &^= swpMinimize

            return p
        }
    }

    if flags & swpMove == 0 {
        p[2], p[3] = pos[0], pos[1]
    }

    if flags & swpSize == 0 {
        p[4], p[5] = bounds[0], bounds[1]
    }

    p[6] |= swpMove | swpSize

    return p
}

// applyFrameState commits a pending child-frame state after adjustment.
// A reentrant class procedure must still see the previous state until then.
func (m *Machine) applyFrameState(h, flags int) {
    const stateMask = wsMaximized | wsMinimized

    if flags & (swpMinimize | swpMaximize | swpRestore) == 0 {
        return
    }

    const restored = 0 // Neither WS_MINIMIZED nor WS_MAXIMIZED.

    state := restored

    if flags & swpMaximize != 0 {
        state = wsMaximized
    } else if flags & swpMinimize != 0 {
        state = wsMinimized
    }

    if state != wsMinimized {
        delete(m.windows.minimized, h)
    }

    m.setWindowStyle(h, state, stateMask)
}
