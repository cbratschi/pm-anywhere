package pm

import (
    "runtime"
    "time"
)

// frameCalls bounds the first PM frame's registration and control
// notifications, including nested callbacks. Manual frames retain this
// budget on subsequent interactions.
const frameCalls = 80000

// manualFrameLimits allows for slower x86 translation in WebAssembly.
// Some encoders compress an entire block before writing the next byte.
func manualFrameLimits() runLimits {
    if runtime.GOOS == "js" {
        //translated image filters need more wall time on the browser thread
        return runLimits{
            action:   time.Minute,
            read:     time.Minute,
            progress: 150 * time.Second,
            total:    15 * time.Minute,
        }
    }

    //image encoders may spend several seconds between calls on a full frame
    return runLimits{
        action:   30 * time.Second,
        read:     30 * time.Second,
        progress: 30 * time.Second,
        total:    4 * time.Minute,
    }
}

// frameCreateFlags and the remaining byte offsets describe the packed
// OS/2 FRAMECDATA. Its cb, hmodResources and idResources are 16-bit words.
const (
    frameCreateFlags = wordBytes
    frameModuleAt    = frameCreateFlags + dwordBytes
    frameResourceAt  = frameModuleAt + wordBytes
    frameDataSize    = frameResourceAt + wordBytes
)

// frameResourceFlags selects the FCF_* controls that read hmodResources.
const frameResourceFlags = fcfIcon | fcfAccelTable | fcfMenu

// winCreateFrameControls adds the requested standard children to an existing
// WC_FRAME. Reject incomplete FRAMECDATA before creating any windows.
func (m *Machine) winCreateFrameControls(p params) int {
    frame, data, title := p[0], p[1], p[2]

    if !m.liveWindow(frame) || frame != m.frameHWND && m.systemClasses[frame] != wcFrame {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if data == nullPointer || int(le.Uint16(m.read(data, wordBytes))) < frameDataSize {
        return m.pmFailure(pmerrParameterRange)
    }

    flags := m.word(data + frameCreateFlags)
    module := int(le.Uint16(m.read(data + frameModuleAt, wordBytes)))
    resource := int(le.Uint16(m.read(data + frameResourceAt, wordBytes)))

    if flags & frameResourceFlags != 0 && m.dialogModule(module) == nil {
        return m.pmFailure(pmerrResourceNotFound)
    }

    const unformatted = 0 // WinCreateFrameControls leaves WS_VISIBLE clear until formatting.

    m.createFrameParts(frame, flags, unformatted)
    m.loadFrameResources(frame, flags, module, resource)

    if title != nullPointer {
        m.winSetWindowText(params{frame, title})
    }

    if frame == m.frameHWND {
        m.frameFlags |= flags
    } else if child := m.childFrame(frame); child != nil {
        child.flags |= flags

        if flags & fcfIcon != 0 {
            m.refreshChildIcon(frame)
        }

        m.layoutChildFrame(frame, child)
    }

    return pmTrue
}

// loadFrameResources binds each resource to its own frame. Menu and
// accelerator lookup use the same LX image as WinLoadMenu and WinLoadAccelTable.
func (m *Machine) loadFrameResources(frame, flags, module, resource int) {
    if flags & frameResourceFlags == 0 {
        return
    }

    source := m.dialogModule(module)

    if source == nil {
        return
    }

    if flags & fcfIcon != 0 {
        if pointer := m.frameResourcePointer(module, resource); pointer != nullHandle {
            m.values[pair{frame, framePointer}] = pointer
        }
    }

    if flags & fcfAccelTable != 0 && m.accels[frame] == nullHandle {
        m.accels[frame] = m.moduleAccelerator(source, resource, true)
    }

    key := pair{frame, fidMenu}

    if flags & fcfMenu == 0 || m.children[key] != nullHandle {
        return
    }

    m.winLoadMenu(params{frame, module, resource})
}

// attachFrame adopts a WC_FRAME built with WinCreateWindow. The application
// subclasses the frame and supplies FID_CLIENT itself. FRAMECDATA is packed,
// with four bytes of creation flags immediately after the two-byte size.
func (m *Machine) attachFrame(handle, data int) {
    m.manualFrame = true
    m.frameReserve = 0
    m.sizes[handle] = m.sizes[m.frameHWND]
    m.frameHWND = handle

    //a manually assembled frame can issue thousands of control notifications
    limits := manualFrameLimits()
    now := time.Now()
    end := now.Add(limits.total)

    if m.jobEnd.IsZero() || end.Before(m.jobEnd) {
        m.jobEnd = end
    }

    if !m.process.exiting {
        m.budget = max(m.budget, frameCalls)
    }

    m.deadline = now.Add(limits.action)
    m.readAllowance = limits.read
    m.outputWait = limits.progress

    if m.jobEnd.Before(m.deadline) {
        m.deadline = m.jobEnd
    }

    if data == nullPointer || int(le.Uint16(m.read(data, wordBytes))) < frameDataSize {
        return
    }

    flags := m.word(data + frameCreateFlags)
    m.ResourceID = int(le.Uint16(m.read(data + frameResourceAt, wordBytes)))

    if flags & frameResourceFlags != 0 {
        m.resourceModule = int(le.Uint16(m.read(data + frameModuleAt, wordBytes)))
    }

    m.createFrameControls(handle, flags)
    m.loadFrameResources(handle, flags, m.resourceModule, m.ResourceID)
}

// createFrameControls creates the system children requested by FRAMECDATA.
// A secondary frame has its own FID_SYSMENU and never reuses the owner's menu.
func (m *Machine) createFrameControls(handle, flags int) {
    m.createFrameParts(handle, flags, wsVisible)
}

// createFrameParts attaches the requested children once. A newly formatted
// frame shows its scrollbars. WinCreateFrameControls adds hidden controls
// to an existing frame without replacing any active ones.
func (m *Machine) createFrameParts(handle, flags, barStyle int) {
    for _, part := range []struct{ bits, id, class int }{
        {fcfTitleBar, fidTitleBar, wcTitleBar},
        {fcfSysMenu, fidSysMenu, wcMenu},
        {fcfMinMax, fidMinMax, wcButton},
        //FCF_VERTSCROLL installs the standard vertical frame control
        {fcfVertScroll, fidVertScroll, wcScrollbar},
        {fcfHorzScroll, fidHorzScroll, wcScrollbar},
    } {
        if flags & part.bits == 0 || m.liveWindow(m.children[pair{handle, part.id}]) {
            continue
        }

        h := m.next()
        m.parents[h] = handle
        m.children[pair{handle, part.id}] = h
        m.systemClasses[h] = part.class
        m.owners[h] = handle

        if part.id == fidTitleBar {
            m.titles[h] = m.titles[handle]
        }

        if part.class == wcScrollbar {
            style := barStyle

            if part.id == fidVertScroll {
                style |= sbsVert
            }

            m.values[pair{h, qwlStyle}] = style
            m.scrollbars[h] = scrollbar{}
        }

        if part.id == fidSysMenu {
            m.sizes[h] = pair{systemValue(svCxMinMaxButton), systemValue(svCyTitleBar)}

            //MM_QUERYITEMTEXT exposes the accelerator after a tab for guest editing
            m.loadedMenus[h] = []Menu{{
                ID:    scSysMenu,
                style: misSubmenu,
                Children: []Menu{
                    {ID: scSize, Label: "~Size\tAlt+F8", style: misSysCommand},
                    {ID: scMove, Label: "~Move\tAlt+F7", style: misSysCommand},
                    {ID: scMinimize, Label: "Mi~nimize\tAlt+F9", style: misSysCommand},
                    {ID: scMaximize, Label: "Ma~ximize\tAlt+F10", style: misSysCommand},
                    {ID: scClose, Label: "~Close\tAlt+F4", style: misSysCommand},
                    {ID: scRestore, Label: "~Restore\tAlt+F5", style: misSysCommand},
                    {ID: scAppMenu, Label: "Tas~k List", style: misSysCommand},
                },
            }}
        }
    }
}

// isDescendant checks parent links with a depth bound for cyclic guest trees.
func (p *Presentation) isDescendant(hwnd, ancestor int) bool {
    for range 64 {
        hwnd = p.parents[hwnd]

        if hwnd == 0 {
            return false
        }

        if hwnd == ancestor {
            return true
        }
    }

    return false
}

// swpBytes is the packed OS/2 SWP size, including its two reserved DWORDs.
const swpBytes = 9 * dwordBytes

// swpRequest converts the packed fl, cy, cx, y, x, hwndInsertBehind and
// hwnd fields to WinSetWindowPos arguments in the reverse order.
func swpRequest(record []byte) params {
    var request params

    const lastField = 6 // HWND is the seventh DWORD in SWP.

    for i := range lastField + 1 {
        request[lastField - i] = int(le.Uint32(record[i * dwordBytes:]))
    }

    return request
}

// positionWindows applies the guest SWP array in order. Read the records
// before invoking callbacks because they can reenter WinSetMultWindowPos.
// Validate each target at dispatch, since an earlier callback can destroy it.
func (m *Machine) positionWindows(p params) int {
    if p[2] > 256 {
        return 0
    }

    records := m.read(p[1], swpBytes * p[2])

    for len(records) > 0 {
        if m.winSetWindowPos(swpRequest(records)) == pmFalse {
            return pmFalse
        }

        records = records[swpBytes:]
    }

    return 1
}

// showWindow reports an actual change in WS_VISIBLE after notifying the
// window. A combined WinSetWindowPos defers notification until sizing ends.
func (m *Machine) showWindow(handle int, visible bool) int {
    if view := m.messageFrame(handle); view != m.Presentation {
        defer m.enterFrame(view)()
    }

    if !m.liveWindow(handle) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if !m.changeShowing(handle, visible) {
        return pmFalse
    }

    m.notifyShowing(handle, visible)

    return pmTrue
}

// changeShowing updates the style and releases a hidden tool's input
// without posting a late click. Child clip regions follow the new style.
func (m *Machine) changeShowing(handle int, visible bool) bool {
    defer m.uncoverWindow(handle, m.windowCover(handle))

    key := pair{handle, qwlStyle}
    before := m.values[key]
    after := before

    if len(m.visibility) != 0 && visible != (before & wsVisible != 0) {
        m.changeVisibility(handle, false)

        defer m.changeVisibility(handle, true)
    }

    if visible {
        after |= wsVisible
    } else {
        after &^= wsVisible

        if handle != nullHandle && handle == m.floating {
            if m.buttonTool == handle {
                m.clearPress()
            }

            if m.isDescendant(m.focus, handle) {
                m.focus = m.clientHWND
            }
        }

        if m.modal != nil && m.modal.frame == handle {
            m.modal.done = true
        }
    }

    if after == before {
        return false
    }

    m.setWindowStyle(handle, after, wsVisible)

    if visible && m.modal != nil && m.modal.frame != nullHandle &&
        m.isDescendant(handle, m.modal.frame) {
        if _, found := m.activeDialogItem(handle); !found {
            m.dialogItems = m.frameItems(m.modal.frame)
        }
    }

    return true
}

// notifyShowing sends WM_SHOW with the new visibility and repaints a
// newly exposed guest surface. A callback may hide or destroy the window.
// WS_SYNCPAINT requires a pending paint to finish before the API returns.
func (m *Machine) notifyShowing(handle int, visible bool) {
    if !m.liveWindow(handle) || m.procs[handle] == nullPointer || m.hiddenWindow(handle) == visible {
        return
    }

    active := m.Presentation
    exposed := visible && !m.clientRect(handle).Empty() && m.winIsWindowVisible(params{handle}) == pmTrue

    if exposed {
        m.invalidateParts(handle, nil)
    }

    m.send(handle, wmShow, guestBool(visible), unusedParam)

    if exposed && m.Presentation == active && m.liveWindow(handle) &&
        m.values[pair{handle, qwlStyle}] & (wsVisible | wsSyncPaint) == wsVisible | wsSyncPaint {
        m.winUpdateWindow(params{handle})
    }
}

// bottomStrip recognizes a visible, full-width frame control occupying
// the space below FID_CLIENT. A left sibling can consume part of the width.
// A scrollbar remains a scrollbar regardless of its dimensions or ID.
func (p *Presentation) bottomStrip(h int) bool {
    if h == nullHandle || h == p.clientHWND || p.parents[h] != p.frameHWND ||
        p.systemClasses[h] == wcScrollbar || p.origins[h] != (pair{}) ||
        p.destroying[h] || p.hiddenWindow(h) {
        return false
    }

    client := p.origins[p.clientHWND]
    width := client[0] + p.sizes[p.clientHWND][0]
    height := client[1]

    return width > 0 && height > 0 && height <= maxStatusHeight &&
        p.sizes[h] == (pair{width, height})
}

// statusHandle resolves the bottom strip from the most recent guest
// WM_FORMATFRAME layout. A later sibling wins an exact overlap.
func (p *Presentation) statusHandle() int {
    if p.origins[p.clientHWND][1] <= 0 {
        return nullHandle
    }

    selected := nullHandle

    for h, parent := range p.parents {
        if parent == p.frameHWND && h > selected && p.bottomStrip(h) {
            selected = h
        }
    }

    return selected
}
