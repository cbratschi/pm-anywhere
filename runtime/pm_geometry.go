package pm

import "image"

// winCalcFrameRect converts between frame and client bounds in PM coordinates.
// A true fClient removes the standard frame trim. Manually assembled frames
// and their secondary WC_FRAME windows keep client coordinates throughout
// WM_FORMATFRAME. Their host draws the decorations outside these bounds.
func (m *Machine) winCalcFrameRect(p params) int {
    view := m.messageFrame(p[0])

    if p[1] == nullPointer || p[0] == nullHandle ||
        p[0] != view.frameHWND && view.systemClasses[p[0]] != wcFrame {
        return pmFalse
    }

    flags := view.frameFlags

    if frame := view.childFrame(p[0]); frame != nil {
        flags = frame.flags
    } else if view.manualFrame || p[0] != view.frameHWND {
        return pmTrue
    }

    border, header := frameTrimFor(flags)
    lower := image.Pt(border[0], border[1])
    upper := image.Pt(border[0], border[1] + header)
    rect := m.gpiRect(p[1])

    if p[2] != pmFalse {
        rect.Min = rect.Min.Add(lower)
        rect.Max = rect.Max.Sub(upper)
    } else {
        rect.Min = rect.Min.Sub(lower)
        rect.Max = rect.Max.Add(upper)
    }

    m.putGPIRect(p[1], rect)

    return pmTrue
}

// winQueryTaskSizePos writes default client dimensions for a task without saved
// placement.
func (m *Machine) winQueryTaskSizePos(p params) int {
    m.writeInitialPosition(p[2], nullHandle, defaultClientWidth, defaultClientHeight)

    return pmFalse
}

// winPtInRect tests a signed POINTL against a rectangle with exclusive upper and
// right edges.
func (m *Machine) winPtInRect(p params) int {
    point := m.gpiPoint(p[2])
    rect := m.gpiRect(p[1])

    return guestBool(image.Pt(point[0], point[1]).In(rect))
}

// winGetMaxPosition maximizes a child inside its own parent and a desktop
// frame inside the virtual screen.
func (m *Machine) winGetMaxPosition(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    width := systemValue(svCxScreen)
    height := systemValue(svCyScreen)
    view := m.messageFrame(p[0])

    if view.childFrame(p[0]) != nil {
        bounds := view.sizes[view.parents[p[0]]]
        width, height = bounds[0], bounds[1]
    }

    m.writeInitialPosition(p[1], p[0], width, height)

    return pmTrue
}

// winQueryWindowRect writes the complete window geometry in local coordinates.
func (m *Machine) winQueryWindowRect(p params) int {
    _, view, local := m.observedWindow(p[0])

    if view == nil || !view.ownsWindow(local) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    rect := view.clientRect(local)

    if view.usesOuterSize(local) {
        extent, _ := view.frameBounds()
        rect.Max = image.Pt(extent[0], extent[1])
    }

    m.putGPIRect(p[1], rect)

    return pmTrue
}

// winQueryWindowPos writes a packed SWP in the coordinate system of the owning frame.
func (m *Machine) winQueryWindowPos(p params) int {
    owner, view, local := m.observedWindow(p[0])

    if view == nil || !view.ownsWindow(local) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    position := owner.windowPosition(local)

    if owner != m {
        position[0] = p[0]
        position[1] = m.relativeWindow(p[0], qwPrev)

        if position[1] == nullHandle {
            position[1] = hwndTop
        }
    }

    m.writeSWP(p[1], position)

    return pmTrue
}

// windowPosition returns the complete WinQueryWindowPos state in the same
// units and argument order as WinSetWindowPos, before filtering flags.
// A frame reports one of three mutually exclusive placement states. The
// restored state is a query result, not a request to move or resize it.
func (m *Machine) windowPosition(h int) params {
    view := m.messageFrame(h)
    s := view.sizes[h]
    pos := view.origins[h]

    if h == hwndDesktop {
        s = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
    } else if view.usesOuterSize(h) {
        //manual frames save and restore their own SWP without host trim
        s, pos = view.frameBounds()
    }

    flags := swpMove | swpSize
    style := view.values[pair{h, qwlStyle}]
    behind := m.relativeWindow(h, qwPrev)

    if behind == nullHandle {
        behind = hwndTop
    }

    if h == m.winQueryActiveWindow(params{}) {
        flags |= swpActivate
    } else {
        flags |= swpDeactivate
    }

    if style & wsMinimized != 0 {
        flags |= swpMinimize
    } else if style & wsMaximized != 0 {
        flags |= swpMaximize
    } else if h == view.frameHWND || view.systemClasses[h] == wcFrame {
        flags |= swpRestore
    }

    return params{h, behind, pos[0], pos[1], s[0], s[1], flags}
}

// writeSWP reverses the WinSetWindowPos argument order for the guest's
// SWP layout. The two reserved DWORDs must be clear.
func (m *Machine) writeSWP(address int, p params) {
    const reserved = 0

    m.words(address, p[6], p[5], p[4], p[3], p[2], p[1], p[0], reserved, reserved)
}

// winSetWindowPos applies the requested movement, size and visibility flags.
func (m *Machine) winSetWindowPos(p params) int {
    return m.applyWindowPosition(p, nil)
}

// applyWindowPosition updates a window in its own presentation. A profile
// restore also delivers parameter notifications to that window's queue.
func (m *Machine) applyWindowPosition(p params, attributes map[int][]byte) int {
    if p[6] & swpShow != 0 {
        m.resumeDialog(p[0])
    }

    active := m.Presentation
    owner := active.messageFrame(p[0])

    if !owner.ownsWindow(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if owner != active {
        previous := owner.sender
        owner.sender = active.messageSource()
        owner.serial, owner.timerSerial = active.serial, active.timerSerial
        m.Presentation = owner

        defer func() {
            active.serial, active.timerSerial = owner.serial, owner.timerSerial
            owner.sender = previous
            m.Presentation = active
        }()
    }

    if len(attributes) != 0 && !m.restoreWindowParameters(p[0], attributes) {
        return pmFalse
    }

    m.setWindowPosition(p)

    return pmTrue
}

// winSetMultWindowPos applies a guest array of window position changes.
func (m *Machine) winSetMultWindowPos(p params) int {
    return m.positionWindows(p)
}

// winMapWindowPoints translates points between two guest coordinate systems.
func (m *Machine) winMapWindowPoints(p params) int {
    return m.mapPoints(p)
}

// winTrackRect starts the supported guest rectangle tracking interaction.
func (m *Machine) winTrackRect(p params) int {
    return m.trackRectangle(p[0], p[2])
}

// winSetRectEmpty writes an empty RECTL.
func (m *Machine) winSetRectEmpty(p params) int {
    return m.winSetRect(params{p[0], p[1]})
}
