package pm

// frameTrim returns the border on each side and the total header height in
// guest pixels. A vertical scrollbar already occupies space inside the client.
func (p *Presentation) frameTrim() (pair, int) {
    var border pair
    var header int

    if p.frameFlags & fcfSizeBorder != 0 {
        border = pair{systemValue(svCxSizeBorder), systemValue(svCySizeBorder)}
    } else if p.frameFlags & fcfDlgBorder != 0 {
        border = pair{systemValue(svCxDlgFrame), systemValue(svCyDlgFrame)}
    }

    if p.frameFlags & fcfTitleBar != 0 {
        header += systemValue(svCyTitleBar)
    }

    if p.frameFlags & fcfMenu != 0 {
        header += systemValue(svCyMenu) + systemValue(svCyBorder)
    }

    return border, header
}

// frameBounds expands the host client to the outer bounds reported to OS/2.
func (p *Presentation) frameBounds() (pair, pair) {
    size, pos := p.sizes[p.frameHWND], p.origins[p.frameHWND]
    border, header := p.frameTrim()

    size[0] += 2 * border[0]
    size[1] += 2 * border[1] + header
    pos[0] -= border[0]
    pos[1] -= border[1]

    return size, pos
}

// sizeDialogFrame converts an outer WinSetWindowPos request to the client
// dimensions queried while the guest lays out the dialog's child windows.
func (p *Presentation) sizeDialogFrame(width, height int) {
    border, header := p.frameTrim()
    width -= 2 * border[0]
    height -= 2 * border[1] + header

    if width <= 0 || width > maxSurfaceAxis || height <= 0 || height > maxSurfaceAxis {
        return
    }

    if p.sizes[p.frameHWND] != (pair{width, height}) {
        p.resize(width, height)
    }
}

// TakeClientSize consumes a standard window's explicit request for a new
// drawing area. The host adds its own borders once and keeps the window
// resizable. Returning zeroes leaves a user-adjusted size unchanged.
func (p *Presentation) TakeClientSize() (int, int) {
    request := p.clientRequest
    p.clientRequest = pair{}

    return request[0], request[1]
}

// FullScreen reports whether a guest has detached its title bar and
// requested the desktop bounds. The host supplies its actual client size.
func (p *Presentation) FullScreen() bool {
    return p.fullScreen
}

// PointerHidden reports whether the guest has hidden the client pointer.
func (p *Presentation) PointerHidden() bool {
    return p.pointerLevel > visibleLevel
}

// positionDialogControl keeps the rectangles used by PM paint and hit testing
// in sync with WinSetWindowPos, including moves that omit SWP_SIZE.
func (m *Machine) positionDialogControl(p params) {
    handle := p[0]
    resized := p[6] & swpSize != 0 &&
        p[4] > 0 && p[4] <= maxSurfaceAxis &&
        p[5] > 0 && p[5] <= maxSurfaceAxis

    if handle == m.clientHWND {
        if resized {
            m.setDialogSize(pair{p[4], p[5]})
        }

        return
    }

    items := m.dialogItems
    parent := m.clientHWND

    if page := m.parents[handle]; m.pages[page] != nil {
        items = m.pages[page]
        parent = page
    }

    for i := range items {
        item := &items[i]

        if item.Handle != handle {
            continue
        }

        if p[6] & swpMove != 0 {
            pos, origin := m.origin(handle), m.origin(parent)

            item.X, item.Y = pos[0] - origin[0], pos[1] - origin[1]
        }

        if resized {
            item.W, item.H = p[4], p[5]
        }

        return
    }
}

// setWindowPosition applies SWP flags before reporting size and position changes to PMApp.
func (m *Machine) setWindowPosition(p params) {
    beforeSize, beforePos := m.sizes[p[0]], m.origins[p[0]]

    if p[0] == m.frameHWND {
        if p[6] & swpActivate != 0 {
            m.activateWindow(p[0])
        } else if p[6] & swpDeactivate != 0 && m.activeWindow == p[0] {
            m.activateWindow(nullHandle)
        }
    }

    _, clientSubscribed := m.visibility[m.clientHWND]
    _, frameSubscribed := m.visibility[m.frameHWND]
    tracksFrame := clientSubscribed || frameSubscribed

    if len(m.visibility) != 0 && p[6] & (swpMove | swpSize) != 0 {
        m.changeVisibility(p[0], false)

        defer m.changeVisibility(p[0], true)
    }

    if (m.manualFrame || len(m.visibility) != 0) && p[6] & (swpShow | swpHide) != 0 {
        m.showWindow(p[0], p[6] & swpHide == 0)
    }

    if c := m.controls[p[0]]; c != nil {
        if c.Class == wcListBox && p[6] & swpSize != 0 {
            p[5] = m.listBoxHeight(p[0], c.Style, p[5])
        }

        if p[6] & swpShow != 0 {
            c.Style |= wsVisible
        }

        if p[6] & swpHide != 0 {
            c.Style &^= wsVisible
        }
    }

    if p[6] & swpMove != 0 {
        x, y := int(int32(p[2])), int(int32(p[3]))
        m.origins[p[0]] = pair{x, y}

        if x >= 0 && x <= maxSurfaceAxis && y >= 0 && y <= 128 {
            for i, b := range m.Buttons {
                if b.Handle == p[0] {
                    m.Buttons[i].X, m.Buttons[i].Y = x, y

                    break
                }
            }
        }
    }

    //a fixed dialog can resize itself and its child controls during WM_INITDLG
    if m.FixedDialog() && p[6] & (swpMove | swpSize) != 0 {
        m.positionDialogControl(p)
    }

    if m.manualFrame && p[0] == m.frameHWND && p[6] & swpSize != 0 {
        //a maximized frame retains FID_TITLEBAR, a full-screen frame detaches it
        full := p[4] == systemValue(svCxScreen) && p[5] == systemValue(svCyScreen) &&
            m.origins[p[0]] == (pair{}) && m.children[pair{p[0], fidTitleBar}] == 0

        if full != m.fullScreen &&
            p[4] > 0 && p[4] <= maxSurfaceAxis &&
            p[5] > 0 && p[5] <= maxSurfaceAxis {
            if full {
                m.restoreBars = m.ToolbarHeight() + max(0, m.origins[m.clientHWND][1])
            }

            m.fullScreen = full

            m.resize(p[4], p[5])
        }
    }

    if p[0] == m.frameHWND && p[6] & swpSize != 0 && m.standardDialogFrame() {
        m.sizeDialogFrame(p[4], p[5])
    }

    if (m.workerFrame || !m.manualFrame && tracksFrame) &&
        p[0] == m.frameHWND && p[6] & swpSize != 0 &&
        p[4] > 0 && p[4] <= maxRasterWidth && p[5] > 0 && p[5] <= maxRasterHeight {
        m.resize(p[4], p[5])

        if tracksFrame && !m.workerFrame {
            m.clientRequest = m.sizes[m.clientHWND]
        }
    }

    if p[6] & swpSize != 0 && p[0] != m.clientHWND && p[0] != m.frameHWND {
        handle := p[0]
        old := m.sizes[handle]
        next := pair{p[4], p[5]}
        m.sizes[handle] = next

        if next[0] > 0 && next[0] <= 512 && next[1] > 0 && next[1] <= 256 {
            for i, b := range m.Buttons {
                if b.Handle == handle {
                    m.Buttons[i].W, m.Buttons[i].H = next[0], next[1]

                    break
                }
            }
        }

        if old != next &&
            m.procs[handle] != 0 &&
            p[4] <= maxSurfaceAxis &&
            p[5] <= maxSurfaceAxis &&
            !m.destroying[handle] {
            m.send(handle, size, old[0] & wordMask | old[1] << wordBits, p[4] | p[5] << wordBits)
            m.post(event{handle, paint})
        }

        if old != next && m.manualFrame && m.systemClasses[handle] == wcFrame &&
            m.parents[handle] == 1 &&
            next[0] > 0 && next[0] <= maxSurfaceAxis &&
            next[1] > 0 && next[1] <= maxSurfaceAxis {
            if child := m.children[pair{handle, fidClient}]; child != 0 {
                m.setWindowPosition(params{child, 0, 0, 0, next[0], next[1], 3})
            }
        }
    }

    if p[6] & (swpMove | swpSize) != 0 &&
        (!m.manualFrame || m.sizes[p[0]] != beforeSize || m.origins[p[0]] != beforePos) &&
        m.procs[p[0]] != 0 &&
        p[0] != m.frameHWND &&
        !m.destroying[p[0]] {
        // WM_WINDOWPOSCHANGED carries the complete SWP. PMApp reads
        // the position here to lay out children and draw separators.
        size, pos := m.sizes[p[0]], m.origins[p[0]]
        ptr := frameSWP + frameScratchSize + notificationStride * m.depth

        m.words(ptr, p[6], size[1], size[0], pos[1], pos[0], p[1], p[0], 0, 0)
        m.send(p[0], wmWindowPosChanged, ptr, 0)

        // A control can be created offscreen and moved into its parent
        // without a size change. Repaint the newly exposed child.
        if p[6] & swpMove != 0 &&
            pos[0] >= 0 &&
            pos[1] >= 0 &&
            m.parents[m.parents[p[0]]] == m.frameHWND &&
            m.parents[p[0]] != m.clientHWND {
            m.post(event{p[0], paint})
        }
    }
}

// The default frame procedure supplies one SWP for the client. The guest's
// subclass changes that entry and appends SWPs for its frame controls.
// Keep the array separate from the process environment and guest stack.
const (
    frameSWP           = env + page
    frameRect          = frameSWP + 4000
    formatFrame        = 0x41
    updateFrame        = 0x42
    queryFrameCtlCount = 0x59
)

// defaultFrame routes frame help requests and supplies the initial FID_CLIENT
// position for WM_FORMATFRAME.
// A secondary frame has its own client and an independent layout request.
func (m *Machine) defaultFrame(frame, msg, swp, rect int) int {
    const (
        clientCount = 1 // PM supplies one SWP before the subclass adds controls.
        swpReserved = 0 // Both reserved DWORDs in the guest SWP must be clear.
    )

    switch msg {
        case wmSysCommand, hmQueryKeys:
            return m.frameHelp(frame, msg, swp, rect)

        case updateFrame:
            if frame == m.frameHWND {
                m.pendingLayout = true
            } else {
                m.modal.layout = true
            }

            return pmTrue

        case queryFrameCtlCount:
            return clientCount

        case formatFrame:
            w, h := m.sizes[frame][0], m.sizes[frame][1]
            client := m.children[pair{frame, fidClient}]

            // The host reports the drawing area without the upper and lower bars.
            if frame == m.frameHWND && !m.fullScreen && m.restoreBars > 0 {
                //the restored controls have no measured height until WM_FORMATFRAME returns
                h += m.restoreBars
                m.restoreBars = 0
            } else if frame == m.frameHWND && !m.fullScreen {
                h += m.ToolbarHeight()

                if s := m.sizes[m.statusHandle()][1]; s > 0 && s < 128 {
                    h += s
                }
            }

            m.words(swp, swpMove | swpSize, h, w, 0, 0, nullHandle, client, swpReserved, swpReserved)

            if rect != 0 {
                m.words(rect, 0, 0, w, h)
            }

            return clientCount
    }

    return unhandledMessage
}

// framePositions asks the frame subclass to lay out its controls. It returns
// the number of valid SWP records at frameSWP, or zero for an invalid reply.
func (m *Machine) framePositions(frame int) int {
    const (
        invalidLayout = 0   // No SWP records can be applied.
        clientOnly    = 1   // A frame can drop its last optional control.
        maxRecords    = 100 // Reserve space for the trailing RECTL in the scratch page.
    )

    if m.procs[frame] == nullPointer {
        return invalidLayout
    }

    count := m.send(frame, queryFrameCtlCount, unusedParam, unusedParam) & wordMask

    //a full-screen frame can leave only FID_CLIENT in the layout
    if count < clientOnly || count > maxRecords ||
        count == clientOnly && frame == m.frameHWND && !m.fullScreen {
        return invalidLayout
    }

    m.write(frameSWP, make([]byte, frameScratchSize))

    n := m.send(frame, formatFrame, frameSWP, frameRect) & wordMask

    if n > count {
        return invalidLayout
    }

    return n
}

// syncFrameClient follows FID_CLIENT after a document changes mode. The
// application can exchange clients by reparenting windows and changing IDs
// during a nested dialog. A detached bitmap must not cover its replacement.
func (p *Presentation) syncFrameClient() {
    if !p.manualFrame || p.modal != nil {
        return
    }

    client := p.children[pair{p.frameHWND, fidClient}]

    if client == nullHandle || p.destroying[client] || p.parents[client] != p.frameHWND ||
        client == p.clientHWND {
        return
    }

    p.clientHWND = client

    if p.focus != client && !p.isDescendant(p.focus, client) && !p.paletteControl(p.focus) {
        p.focus = client
    }

    if p.Drawing != nil && p.bandTarget != client && !p.isDescendant(p.bandTarget, client) {
        p.setClientDrawing(nil)
    }

    p.paintSerial++
}

// formatControls asks the original frame procedure to allocate its client
// and siblings. Deliver WM_SIZE before painting any of their children.
func (m *Machine) formatControls() {
    m.pendingLayout = false

    m.syncFrameClient()

    n := m.framePositions(m.frameHWND)

    if n == 0 {
        return
    }

    for i := range n {
        addr := frameSWP + swpBytes * i
        h := m.word(addr + 24)

        if m.parents[h] != m.frameHWND || m.destroying[h] {
            continue
        }

        next := pair{m.word(addr + 8), m.word(addr + 4)}

        if next[0] > maxSurfaceAxis || next[1] > maxSurfaceAxis {
            continue
        }

        m.origins[h] = pair{int(int32(m.word(addr + 16))), int(int32(m.word(addr + 12)))}
        old := m.sizes[h]
        m.sizes[h] = next

        if old != next && m.manualFrame && m.formatted {
            m.send(h, wmWindowPosChanged, addr, 0)
        }

        if old != next {
            oldSize := old[0] & wordMask | old[1] << wordBits
            newSize := next[0] | next[1] << wordBits

            m.post(event{h, size, oldSize, newSize})
        }

        m.post(event{h, paint})
    }

    if m.manualFrame {
        m.layoutUserButtons()
    }

    m.formatted = true
}

// treeWindows follows PMApp's frame and nested title windows. Both tree
// geometry and item text come from the guest, including the current title.
func (m *Machine) treeWindows() (panel, title, tree int) {
    panel = m.children[pair{m.frameHWND, 1001}]
    title = m.children[pair{panel, 100}]
    tree = m.children[pair{title, 100}]

    if tree == 0 ||
        m.destroying[panel] ||
        m.destroying[tree] ||
        m.sizes[panel][0] < 1 ||
        m.sizes[tree][1] > maxSurfaceAxis {
        return 0, 0, 0
    }

    return
}
