package pm

import (
    "runtime"
    "time"
)

// frameCalls bounds a manual frame's initial control notifications and each
// subsequent interaction, including nested guest callbacks.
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

// attachFrame adopts a WC_FRAME built with WinCreateWindow. The application
// subclasses the frame and supplies FID_CLIENT itself. FRAMECDATA is packed,
// with four bytes of creation flags immediately after the two-byte size.
func (m *Machine) attachFrame(handle, data int) {
    m.manualFrame = true
    m.sizes[handle] = m.sizes[m.frameHWND]
    m.frameHWND = handle

    //a manually assembled frame can issue thousands of control notifications
    limits := manualFrameLimits()
    now := time.Now()
    end := now.Add(limits.total)

    if m.jobEnd.IsZero() || end.Before(m.jobEnd) {
        m.jobEnd = end
    }

    m.budget = max(m.budget, frameCalls)
    m.deadline = now.Add(limits.action)
    m.readAllowance = limits.read
    m.outputWait = limits.progress

    if m.jobEnd.Before(m.deadline) {
        m.deadline = m.jobEnd
    }

    if data == 0 || m.word(data) & wordMask < 10 {
        return
    }

    flags := m.word(data + 2)
    m.ResourceID = int(le.Uint16(m.read(data + 8, 2)))

    m.createFrameControls(handle, flags)
}

// createFrameControls creates the system children requested by FRAMECDATA.
// A secondary frame has its own FID_SYSMENU and never reuses the owner's menu.
func (m *Machine) createFrameControls(handle, flags int) {
    for _, part := range []struct{ bits, id, class int }{
        {fcfTitleBar, fidTitleBar, wcTitleBar},
        {fcfSysMenu, fidSysMenu, wcMenu},
        {fcfMinMax, fidMinMax, wcButton},
        //FCF_VERTSCROLL installs the standard vertical frame control
        {fcfVertScroll, fidVertScroll, wcScrollbar},
        {fcfHorzScroll, fidHorzScroll, wcScrollbar},
    } {
        if flags & part.bits == 0 {
            continue
        }

        h := m.next()
        m.parents[h] = handle
        m.children[pair{handle, part.id}] = h
        m.systemClasses[h] = part.class
        m.owners[h] = handle

        if part.class == wcScrollbar {
            m.scrollbars[h] = scrollbar{}
        }

        if part.id == fidSysMenu {
            m.loadedMenus[h] = []Menu{{
                ID:    scSysMenu,
                style: misSubmenu,
                Children: []Menu{
                    {ID: scSize, Label: "~Size"},
                    {ID: scMove, Label: "~Move"},
                    {ID: scMinimize, Label: "Mi~nimize"},
                    {ID: scMaximize, Label: "Ma~ximize"},
                    {ID: scClose, Label: "~Close"},
                    {ID: scRestore, Label: "~Restore"},
                    {ID: scAppMenu, Label: "Tas~k List"},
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
func (m *Machine) positionWindows(p params) int {
    if p[2] > 256 {
        return 0
    }

    records := m.read(p[1], swpBytes * p[2])

    for len(records) > 0 {
        m.setWindowPosition(swpRequest(records))

        records = records[swpBytes:]
    }

    return 1
}

// showWindow updates WS_VISIBLE and reports whether the visibility changed.
// Hiding a tool releases its input without posting a late click.
func (m *Machine) showWindow(handle int, visible bool) int {
    key := pair{handle, qwlStyle}
    before := m.values[key]

    if len(m.visibility) != 0 && visible != (before & wsVisible != 0) {
        m.changeVisibility(handle, false)

        defer m.changeVisibility(handle, true)
    }

    if visible {
        m.values[key] |= wsVisible
    } else {
        m.values[key] &^= wsVisible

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

    if m.values[key] == before {
        return 0
    }

    m.setWindowStyle(handle, m.values[key], wsVisible)

    if visible && m.modal != nil && m.modal.frame != nullHandle &&
        m.isDescendant(handle, m.modal.frame) {
        if _, found := m.activeDialogItem(handle); !found {
            m.dialogItems = m.frameItems(m.modal.frame)
        }
    }

    return 1
}

// statusHandle locates a bottom frame control by its guest layout when
// the application constructs its own frame without the PMApp status ID.
func (p *Presentation) statusHandle() int {
    if !p.manualFrame {
        return p.children[pair{p.frameHWND, statusID}]
    }

    height := p.origins[p.clientHWND][1]

    if height < 1 || height > 128 {
        return 0
    }

    for handle, parent := range p.parents {
        if parent == p.frameHWND && p.origins[handle] == (pair{}) &&
            p.sizes[handle] == (pair{p.sizes[p.clientHWND][0], height}) &&
            !p.destroying[handle] {
            return handle
        }
    }

    return 0
}
