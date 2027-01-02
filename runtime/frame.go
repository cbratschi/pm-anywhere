package pm

import "image"

// blankFrameLayout is read-only. Each WM_FORMATFRAME starts with the same
// cleared SWP records and trailing rectangle in the guest scratch page.
var blankFrameLayout [frameScratchSize]byte

// frameTrim returns the border on each side and the total header height in
// guest pixels. A vertical scrollbar already occupies space inside the client.
func (p *Presentation) frameTrim() (pair, int) {
    return frameTrimFor(p.frameFlags)
}

// frameTrimFor applies the same PM metrics to desktop and child frames.
func frameTrimFor(flags int) (pair, int) {
    var border pair
    var header int

    if flags & fcfSizeBorder != 0 {
        border = pair{systemValue(svCxSizeBorder), systemValue(svCySizeBorder)}
    } else if flags & fcfDlgBorder != 0 {
        border = pair{systemValue(svCxDlgFrame), systemValue(svCyDlgFrame)}
    } else if flags & fcfBorder != 0 {
        border = pair{systemValue(svCxBorder), systemValue(svCyBorder)}
    }

    if flags & fcfTitleBar != 0 {
        header += systemValue(svCyTitleBar)
    }

    if flags & fcfMenu != 0 {
        header += systemValue(svCyMenu) + systemValue(svCyBorder)
    }

    return border, header
}

// frameActionBar returns a live FID_MENU belonging to the frame. Ordinary
// popup menus and FID_SYSMENU keep their independent placement.
func (p *Presentation) frameActionBar(frame int) int {
    bar := p.children[pair{frame, fidMenu}]

    if bar == nullHandle || p.parents[bar] != frame || p.destroying[bar] ||
        p.systemClasses[bar] != wcMenu {
        return nullHandle
    }

    if frame == p.frameHWND && p.frameFlags & fcfMenu != 0 && p.menuHWND == bar {
        return bar
    }

    if child := p.childFrame(frame); child != nil && child.flags & fcfMenu != 0 {
        return bar
    }

    return nullHandle
}

// layoutActionBar places the standard menu above the client and its dividing
// rule. The bar can be created at the origin before WM_UPDATEFRAME. Position
// it before a previously queued WM_PAINT acquires its sibling clip.
func (p *Presentation) layoutActionBar(frame, left, top, width int) {
    bar := p.frameActionBar(frame)

    if bar == nullHandle {
        return
    }

    before := p.windowCover(bar)
    p.origins[bar] = pair{left, top + systemValue(svCyBorder)}
    p.sizes[bar] = pair{width, systemValue(svCyMenu)}

    p.uncoverWindow(bar, before)
}

// frameBorderFlags selects the frame's own border in FRAMECDATA units.
// A dialog or a manually assembled frame can carry only an FS_* style.
// FS_BORDER and FCF_DLGBORDER share a bit but describe different borders.
func (p *Presentation) frameBorderFlags(frame int) int {
    const borderMask = fcfSizeBorder | fcfDlgBorder | fcfBorder

    var flags int

    if frame == p.frameHWND {
        flags = p.frameFlags
    } else if child := p.childFrame(frame); child != nil {
        flags = child.flags
    }

    if flags & borderMask != 0 {
        return flags & borderMask
    }

    style := p.values[pair{frame, qwlStyle}]

    switch {
        case style & fsSizeBorder != 0:
            return fcfSizeBorder

        case style & fsDlgBorder != 0:
            return fcfDlgBorder

        case style & fsBorder != 0:
            return fcfBorder
    }

    return noFrameBorder
}

// noFrameBorder means no border selector is recorded for the frame.
const noFrameBorder = 0

// queryFrameBorder answers WM_QUERYBORDERSIZE in guest pels. The output
// WPOINT is a POINTL with two LONGs, excluding title and menu heights.
// An invalid target or unrecognized border leaves the buffer untouched.
func (m *Machine) queryFrameBorder(frame, out int) int {
    view := m.messageFrame(frame)

    if !view.liveWindow(frame) || frame != view.frameHWND && view.systemClasses[frame] != wcFrame {
        return pmFalse
    }

    flags := view.frameBorderFlags(frame)

    if flags == noFrameBorder || !m.guestBuffer(out, pointBytes, writeAccess) {
        return pmFalse
    }

    border, _ := frameTrimFor(flags)

    m.words(out, border[0], border[1])

    return pmTrue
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

// usesOuterSize identifies a standard top-level frame with PM trim around
// the host surface. Worker windows and manual frames own their own layout.
func (p *Presentation) usesOuterSize(hwnd int) bool {
    return hwnd == p.frameHWND && !p.manualFrame && !p.workerFrame &&
        !p.DesktopClient() && (!p.FixedDialog() || p.standardDialogFrame())
}

// positionSize returns the dimensions expected by WinSetWindowPos. Saving
// and comparing an inner surface as an outer size would apply its trim twice.
func (p *Presentation) positionSize(hwnd int) pair {
    if p.usesOuterSize(hwnd) {
        outer, _ := p.frameBounds()

        return outer
    }

    return p.sizes[hwnd]
}

// sizeStandardFrame converts an outer WinSetWindowPos request to the host
// surface. A regular frame can request a new host size without subscribing
// to visible-region notifications. Fixed dialogs size themselves separately.
func (m *Machine) sizeStandardFrame(width, height int) {
    p := m.Presentation

    if !p.standardDialogFrame() && (width > maxRasterWidth || height > maxRasterHeight) {
        return
    }

    border, header := p.frameTrim()
    width -= 2 * border[0]
    height -= 2 * border[1] + header

    if width <= 0 || width > maxSurfaceAxis || height <= 0 || height > maxSurfaceAxis {
        return
    }

    if p.sizes[p.frameHWND] == (pair{width, height}) {
        return
    }

    if p.standardDialogFrame() {
        p.resize(width, height)

        return
    }

    //the host surface includes the standard scrollbars inside the frame
    p.clientRequest = pair{width, height}

    p.discardInitialSize()

    change, ready := p.layoutSurface(width, height)

    if !ready {
        return
    }

    //PM2 topic 3174 requires the real WM_SIZE before any repaint
    client := p.clientHWND

    if change[2] != change[3] && !p.destroying[client] {
        m.send(client, size, change[2], change[3])
    }

    if p.liveWindow(client) {
        p.post(event{client, paint})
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

// setWindowPosition offers the proposal to the installed window procedure
// before applying it and reports the resulting changes to the guest.
func (m *Machine) setWindowPosition(p params) {
    change := m.trackPosition(p[0])

    p = m.positionRequest(p)

    if change.window != nullHandle && p[6] & swpNoAdjust == 0 && p[6] & (swpMove | swpSize) != 0 {
        p, change.result = m.adjustPosition(p)

        if !m.liveWindow(change.window) {
            return
        }
    }

    if p[6] & (swpMove | swpSize | swpZOrder) != 0 {
        defer m.uncoverWindow(p[0], m.windowCover(p[0]))
    }

    if p[6] & swpZOrder != 0 {
        m.stackWindow(p[0], p[1])
    }

    if frame := m.childFrame(p[0]); frame != nil {
        m.applyFrameState(p[0], p[6])
    }

    desktop := p[0] == m.clientHWND && m.DesktopClient()

    if p[0] == m.frameHWND || desktop {
        if p[6] & swpActivate != 0 {
            m.activateWindow(p[0])
        } else if p[6] & swpDeactivate != 0 && m.activeWindow == p[0] {
            m.activateWindow(nullHandle)
        }
    }

    if len(m.visibility) != 0 && p[6] & (swpMove | swpSize) != 0 {
        m.changeVisibility(p[0], false)

        defer m.changeVisibility(p[0], true)
    }

    if p[6] & (swpShow | swpHide) != 0 {
        visible := p[6] & swpHide == 0

        if m.changeShowing(p[0], visible) {
            defer m.notifyShowing(p[0], visible)
        }
    }

    if c := m.controls[p[0]]; c != nil {
        if c.Class == wcEntryField && change.window == nullHandle {
            p[2], p[3], p[4], p[5] = entryWindowBounds(c.Style, p[6], p[2], p[3], p[4], p[5])
        }

        if c.Class == wcListBox && change.window == nullHandle &&
            p[6] & (swpSize | swpNoAdjust) == swpSize {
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

        if p[0] == m.frameHWND && m.manualFrame && !m.formatted && m.parents[p[0]] == hwndDesktop {
            m.moveFrame = true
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
                m.restoreBars = m.upperInset + max(0, m.origins[m.clientHWND][1])
            }

            m.fullScreen = full

            m.resizeManualFrame(p[4], p[5])
        } else if !full && !m.formatted && ValidClientSize(image.Pt(p[4], p[5])) &&
            m.sizes[p[0]] != (pair{p[4], p[5]}) {
            m.clientRequest = pair{p[4], p[5]}

            m.resizeManualFrame(p[4], p[5])
        }
    }

    if p[6] & swpSize != 0 && m.usesOuterSize(p[0]) {
        m.sizeStandardFrame(p[4], p[5])
    }

    if m.workerFrame && p[0] == m.frameHWND && p[6] & swpSize != 0 &&
        p[4] > 0 && p[4] <= maxRasterWidth && p[5] > 0 && p[5] <= maxRasterHeight {
        m.resize(p[4], p[5])
    }

    if p[6] & swpSize != 0 &&
        (p[0] != m.clientHWND || desktop || m.manualFrame && !m.formatted) &&
        p[0] != m.frameHWND {
        handle := p[0]
        old := m.sizes[handle]
        next := pair{p[4], p[5]}
        m.sizes[handle] = next

        if desktop && old != next {
            m.requestDesktopSize()
        }

        if m.systemClasses[handle] == wcComboBox {
            m.layoutCombo(handle)
        }

        if frame := m.childFrame(handle); frame != nil {
            m.layoutChildFrame(handle, frame)
        }

        //a stock notebook has its own WM_SIZE processing without a guest subclass
        if old != next &&
            (m.procs[handle] != nullPointer || m.books[handle] != nil) &&
            p[4] <= maxSurfaceAxis &&
            p[5] <= maxSurfaceAxis &&
            !m.destroying[handle] {
            m.send(handle, size, old[0] & wordMask | old[1] << wordBits, p[4] | p[5] << wordBits)

            if m.procs[handle] != nullPointer && m.liveWindow(handle) {
                m.post(event{handle, paint})
            }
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

    if p[6] & (swpMove | swpSize | swpZOrder) != 0 {
        m.positionToolbarGroup(p[0])
    }

    if m.reportPosition(change) & swpMove != 0 && m.liveWindow(p[0]) {
        pos := m.origins[p[0]]

        // A control can be created offscreen and moved into its parent
        // without a size change. Repaint the newly exposed child.
        if pos[0] >= 0 &&
            pos[1] >= 0 &&
            m.parents[m.parents[p[0]]] == m.frameHWND &&
            m.parents[p[0]] != m.clientHWND {
            m.post(event{p[0], paint})
        }
    }
}

// resizeManualFrame reports changes made to FID_CLIENT by its frame.
// Split clients can use WM_WINDOWPOSCHANGED to lay out their own children.
// A subclass that formats the frame receives the notification in formatControls.
func (m *Machine) resizeManualFrame(width, height int) {
    change := m.trackPosition(m.clientHWND)

    m.resize(width, height)
    m.reportPosition(change)
}

// The frame places the client after the default SWPs. The guest's subclass
// can adjust those entries and append SWPs for its own frame controls.
// Keep the array separate from the process environment and guest stack.
const (
    frameSWP           = env + envBytes
    frameRect          = frameSWP + 4000
    formatFrame        = 0x41
    updateFrame        = 0x42
    queryFrameCtlCount = 0x59
)

// frameScrollInsets reserves the same strips before the first paint and
// during WM_FORMATFRAME. A narrow frame keeps at least one client pel.
func (p *Presentation) frameScrollInsets(width, height int) (side, bottom int) {
    const minimumClient = 1 // PM pels left for each active axis.

    if p.verticalControl() != nullHandle {
        side = min(systemValue(svCxVScroll), max(0, width - minimumClient))
    }

    if p.horizontalControl() != nullHandle {
        bottom = min(systemValue(svCyHScroll), max(0, height - minimumClient))
    }

    return side, bottom
}

// frameControlCount counts the SWPs emitted by the default formatter.
func (p *Presentation) frameControlCount(frame int) int {
    count := 0

    if p.frameActionBar(frame) != nullHandle {
        count++
    }

    if frame == p.frameHWND {
        if p.verticalControl() != nullHandle {
            count++
        }

        if p.horizontalControl() != nullHandle {
            count++
        }
    }

    if p.children[pair{frame, fidClient}] != nullHandle {
        count++
    }

    return count
}

// framePosition writes one packed SWP and returns the next record address.
// Position and size are in logical pels relative to the frame.
func (m *Machine) framePosition(at, handle, x, y, width, height int) int {
    const reserved = 0 // Both reserved DWORDs in each guest SWP must be clear.

    m.words(at, swpMove | swpSize, height, width, y, x, nullHandle, handle, reserved, reserved)

    return at + swpBytes
}

// defaultFrame forwards commands to FID_CLIENT, routes frame help requests
// and supplies the default SWPs when the client defers WM_FORMATFRAME.
// A secondary frame has its own client and an independent layout request.
func (m *Machine) defaultFrame(frame, msg, swp, rect int) int {
    if msg == updateFrame || msg == formatFrame {
        view := m.Presentation
        client := m.children[pair{frame, fidClient}]

        if client != nullHandle && client != frame && !m.destroying[client] &&
            m.procs[client] != nullPointer {
            result := m.send(client, msg, swp, rect)

            if result != unhandledMessage || m.Presentation != view || !m.liveWindow(frame) {
                return result
            }
        }
    }

    switch msg {
        case wmFocusChange:
            return m.defaultFocusChange(frame, swp, rect)

        case command:
            client := m.children[pair{frame, fidClient}]

            if client == nullHandle || client == frame || m.destroying[client] {
                return unhandledMessage
            }

            return m.send(client, msg, swp, rect)

        case wmSysCommand, hmQueryKeys:
            return m.frameHelp(frame, msg, swp, rect)

        case updateFrame:
            if child := m.childFrame(frame); child != nil {
                m.layoutChildFrame(frame, child)
            } else if frame == m.frameHWND {
                bounds := m.sizes[frame]

                m.layoutActionBar(frame, 0, bounds[1], bounds[0])

                m.pendingLayout = true
            } else if m.modal != nil && m.modal.frame == frame {
                m.modal.layout = true
            }

            return pmTrue

        case queryFrameCtlCount:
            return m.frameControlCount(frame)

        case formatFrame:
            records := m.frameControlCount(frame)

            if records == 0 || !m.guestBuffer(swp, records * swpBytes, writeAccess) ||
                rect != nullPointer && !m.guestBuffer(rect, rectBytes, writeAccess) {
                return unhandledMessage
            }

            w, h := m.sizes[frame][0], m.sizes[frame][1]
            client := m.children[pair{frame, fidClient}]

            var x, y int

            //embedded frames include their trim in the parent client
            if child := m.childFrame(frame); child != nil {
                bounds := child.clientBounds(m.sizes[frame])
                x, y, w, h = bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy()
            } else if frame == m.frameHWND && !m.fullScreen && m.restoreBars > 0 {
                // The host reports the drawing area without the upper and lower bars.
                //the restored controls have no measured height until WM_FORMATFRAME returns
                h += m.restoreBars
                m.restoreBars = 0
            } else if frame == m.frameHWND && !m.fullScreen && !m.standardDialogFrame() {
                h += m.ToolbarHeight()

                if s := m.sizes[m.statusHandle()][1]; s > 0 && s <= maxStatusHeight {
                    h += s
                }
            }

            //FID_CLIENT follows all the standard control positions
            if bar := m.frameActionBar(frame); bar != nullHandle {
                top := y + h + systemValue(svCyBorder)

                swp = m.framePosition(swp, bar, x, top, w, systemValue(svCyMenu))
            }

            if frame == m.frameHWND {
                side, bottom := m.frameScrollInsets(w, h)
                w -= side
                h -= bottom

                if bar := m.horizontalControl(); bar != nullHandle {
                    swp = m.framePosition(swp, bar, x, y, w, bottom)
                    y += bottom
                }

                if bar := m.verticalControl(); bar != nullHandle {
                    swp = m.framePosition(swp, bar, x + w, y, side, h)
                }
            }

            if client != nullHandle {
                m.framePosition(swp, client, x, y, w, h)
            }

            if rect != nullPointer {
                m.words(rect, x, y, x + w, y + h)
            }

            return records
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

    m.write(frameSWP, blankFrameLayout[:])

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

// initialFrameInset measures the strips reserved by a first WM_FORMATFRAME
// when the guest has not yet assigned usable sizes to their children.
// Return the full combined height only if it explains the client deficit.
func (m *Machine) initialFrameInset(count int) int {
    target := m.sizes[m.frameHWND]
    clientHeight, bottom := 0, 0

    for i := range count {
        request := swpRequest(m.read(frameSWP + i * swpBytes, swpBytes))

        if request[0] == m.clientHWND {
            bottom, clientHeight = request[3], request[5]

            break
        }
    }

    if clientHeight <= 0 || clientHeight >= target[1] || bottom > maxStatusHeight {
        return 0
    }

    lower, upper := 0, 0

    for i := range count {
        request := swpRequest(m.read(frameSWP + i * swpBytes, swpBytes))
        h, x, y := request[0], request[2], request[3]
        width, height := request[4], request[5]

        if h == m.clientHWND || m.parents[h] != m.frameHWND || m.destroying[h] ||
            x != 0 || width != target[0] || height <= 0 || m.systemClasses[h] == wcScrollbar {
            continue
        }

        if y == 0 && height == bottom {
            lower = height
        }

        if y == bottom + clientHeight && height <= maxStripHeight && m.stripContainer(h) {
            upper = height
        }
    }

    if lower == bottom && (clientHeight + lower == target[1] ||
        clientHeight + lower + upper == target[1]) {
        return lower + upper
    }

    return 0
}

// formatControls asks the original frame procedure to allocate its client
// and siblings. Deliver WM_SIZE before painting any of their children.
func (m *Machine) formatControls() {
    m.pendingLayout = false

    m.syncFrameClient()

    n := m.framePositions(m.frameHWND)

    //a guest-sized fixed frame already includes its frame controls
    if !m.formatted && !m.fullScreen && !m.standardDialogFrame() && n > 0 {
        if inset := m.initialFrameInset(n); inset > 0 {
            //let the guest lay out all siblings again at the requested client size
            m.restoreBars = inset
            n = m.framePositions(m.frameHWND)
            m.restoreBars = 0
        }
    }

    if n == 0 {
        return
    }

    //a position callback can request another layout with its own SWP array
    records := m.read(frameSWP, n * swpBytes)

    for len(records) != 0 {
        position := swpRequest(records)
        records = records[swpBytes:]
        h := position[0]

        if m.parents[h] != m.frameHWND || m.destroying[h] {
            continue
        }

        next := pair{position[4], position[5]}

        if next[0] > maxSurfaceAxis || next[1] > maxSurfaceAxis {
            continue
        }

        var change positionChange

        if m.manualFrame && m.formatted {
            change = m.trackPosition(h)
        }

        m.origins[h] = pair{int(int32(position[2])), int(int32(position[3]))}
        old := m.sizes[h]
        m.sizes[h] = next

        m.reportPosition(change)

        if m.parents[h] != m.frameHWND || m.destroying[h] {
            continue
        }

        if old != next {
            oldSize := old[0] & wordMask | old[1] << wordBits
            newSize := next[0] | next[1] << wordBits

            m.post(event{h, size, oldSize, newSize})
        }

        m.post(event{h, paint})
    }

    m.formatted = true
    m.upperInset = m.ToolbarHeight()

    m.layoutToolbar()
}
