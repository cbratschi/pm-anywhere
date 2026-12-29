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

    if view.manualFrame || p[0] != view.frameHWND {
        return pmTrue
    }

    border, header := view.frameTrim()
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

// winGetMaxPosition writes the screen bounds as the maximized window position.
func (m *Machine) winGetMaxPosition(p params) int {
    width := systemValue(svCxScreen)
    height := systemValue(svCyScreen)

    m.writeInitialPosition(p[1], p[0], width, height)

    return pmTrue
}

// winQueryWindowRect writes the complete window geometry in local coordinates.
func (m *Machine) winQueryWindowRect(p params) int {
    view := m.messageFrame(p[0])

    m.putGPIRect(p[1], view.clientRect(p[0]))

    return pmTrue
}

// winQueryWindowPos writes a packed SWP in the coordinate system of the owning frame.
func (m *Machine) winQueryWindowPos(p params) int {
    const (
        noChanges = 0 // SWP.fl has no pending position flags on a query.
        reserved  = 0 // SWP.ulReserved1 and SWP.ulReserved2 must be clear.
    )

    view := m.messageFrame(p[0])
    s := view.sizes[p[0]]
    pos := view.origins[p[0]]

    if p[0] == hwndDesktop {
        s = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
    } else if p[0] == view.frameHWND {
        s, pos = view.frameBounds()
    }

    //SWP stores cy before cx and y before x, followed by hwndInsertBehind and hwnd
    m.words(
        p[1],
        noChanges,
        s[1],
        s[0],
        pos[1],
        pos[0],
        nullHandle,
        p[0],
        reserved,
        reserved,
    )

    return pmTrue
}

// winSetWindowPos applies the requested movement, size and visibility flags.
func (m *Machine) winSetWindowPos(p params) int {
    return m.applyWindowPosition(p, nil)
}

// applyWindowPosition updates a window in its own presentation. A profile
// restore also delivers parameter notifications to that window's queue.
func (m *Machine) applyWindowPosition(p params, attributes map[int][]byte) int {
    active := m.Presentation
    owner := active.messageFrame(p[0])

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
