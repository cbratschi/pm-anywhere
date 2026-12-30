package pm

// positionChange keeps the previous window state outside guest memory
// until all intermediate callbacks, including any nested moves, have run.
type positionChange struct {
    window  int
    old     params
    visible bool
    result  int // Complete MRESULT from WM_ADJUSTWINDOWPOS.
}

// trackPosition records a snapshot only for an installed procedure. Stock
// controls without a guest procedure process their changes directly.
func (m *Machine) trackPosition(h int) positionChange {
    if m.procs[h] == nullPointer || !m.liveWindow(h) {
        return positionChange{}
    }

    return positionChange{
        window:  h,
        old:     m.windowPosition(h),
        visible: m.values[pair{h, qwlStyle}] & wsVisible != 0,
    }
}

// positionAddress reserves two consecutive SWPs per callback depth after
// the control notifications. Both areas share the page after frame layout.
func (m *Machine) positionAddress() int {
    const (
        first  = frameSWP + frameScratchSize + (maxCallbackDepth + 1) * notificationStride
        stride = 2 * swpBytes // Complete new state followed by the old state.
        end    = frameSWP + frameScratchSize + page

        //a larger callback stack or SWP must still fit the existing scratch page
        _ = uint(end - first - (maxCallbackDepth + 1) * stride)
    )

    return first + m.depth * stride
}

// adjustPosition sends WM_ADJUSTWINDOWPOS with a writable SWP. PM permits
// the procedure to replace coordinates, dimensions and insertion order,
// without changing the target window or the requested operations.
func (m *Machine) adjustPosition(p params) (params, int) {
    address := m.positionAddress()

    m.writeSWP(address, p)

    result := m.send(p[0], wmAdjustWindowPos, address, unusedParam)
    proposed := swpRequest(m.read(address, swpBytes))

    p[1], p[2], p[3] = proposed[1], proposed[2], proposed[3]
    p[4], p[5] = proposed[4], proposed[5]

    return p, result
}

// positionFlags compares complete SWPs. The fl field in the first record
// of WM_WINDOWPOSCHANGED contains only the operations that changed state.
func positionFlags(change positionChange, current params, visible bool) int {
    const state = swpMaximize | swpMinimize

    old := change.old
    flags := current[6] &^ old[6] & (swpActivate | swpDeactivate | state)

    if old[6] & state != 0 && current[6] & state == 0 {
        flags |= swpRestore
    }

    if old[1] != current[1] {
        flags |= swpZOrder
    }

    if old[2] != current[2] || old[3] != current[3] {
        flags |= swpMove
    }

    if old[4] != current[4] || old[5] != current[5] {
        flags |= swpSize
    }

    if visible != change.visible {
        if visible {
            flags |= swpShow
        } else {
            flags |= swpHide
        }
    }

    return flags
}

// reportPosition delivers the new and old SWPs and the pre-change result.
// A nonzero result requires a notification even for an unchanged rectangle.
func (m *Machine) reportPosition(change positionChange) int {
    const unchanged = 0 // No positioning flags to report.

    h := change.window

    if h == nullHandle || m.procs[h] == nullPointer || !m.liveWindow(h) {
        return unchanged
    }

    current := m.windowPosition(h)
    visible := m.values[pair{h, qwlStyle}] & wsVisible != 0
    current[6] = positionFlags(change, current, visible)

    if current[6] == unchanged && change.result == unhandledMessage {
        return unchanged
    }

    address := m.positionAddress()

    m.writeSWP(address, current)
    m.writeSWP(address + swpBytes, change.old)
    m.send(h, wmWindowPosChanged, address, change.result)

    return current[6]
}

// positionRequest removes redundant operations before WM_ADJUSTWINDOWPOS.
// PM2 topic 3174 specifies this order for both single and multiple positions.
// Preserve explicit child-frame dimensions until the frame state has filled
// in any implicit move or size.
func (m *Machine) positionRequest(p params) params {
    h := p[0]
    style := m.values[pair{h, qwlStyle}]

    if style & wsVisible != 0 {
        p[6] &^= swpShow
    } else {
        p[6] &^= swpHide
    }

    switch style & (wsMaximized | wsMinimized) {
        case wsMaximized:
            p[6] &^= swpMaximize

        case wsMinimized:
            p[6] &^= swpMinimize

        default:
            p[6] &^= swpRestore
    }

    if frame := m.childFrame(h); frame != nil {
        p = m.positionChildFrame(frame, p)
    }

    if p[6] & swpMove != 0 && m.origins[h] == (pair{int(int32(p[2])), int(int32(p[3]))}) {
        p[6] &^= swpMove
    }

    if p[6] & swpSize != 0 && m.positionSize(h) == (pair{p[4], p[5]}) {
        p[6] &^= swpSize
    }

    return p
}
