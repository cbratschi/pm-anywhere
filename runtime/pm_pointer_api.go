package pm

// winCreatePointerIndirect retains a private copy of a packed POINTERINFO and returns
// the new handle.
func (m *Machine) winCreatePointerIndirect(p params) int {
    const infoBytes = 7 * dwordBytes // Flag, two hotspot coordinates and four bitmap handles.

    if len(m.pointers) >= maxWindowPointers || p[1] == nullPointer {
        return nullHandle
    }

    handle := m.next()
    m.pointers[handle] = m.read(p[1], infoBytes)

    return handle
}

// winQueryPointerInfo writes the hotspot and bitmap plane handles for a file icon,
// custom pointer or LX pointer.
func (m *Machine) winQueryPointerInfo(p params) int {
    const (
        fileHeader = 26     // Smallest accepted OS/2 bitmap file header.
        xHotspot   = 6      // BITMAPFILEHEADER.xHotspot
        yHotspot   = 8      // BITMAPFILEHEADER.yHotspot
        isPointer  = pmTrue // POINTERINFO.fPointer
        iconOrigin = 0      // File icons place both hotspot coordinates at the origin.
    )

    if m.services.fileIcons[p[0]] != nil {
        m.words(
            p[1],
            isPointer,
            iconOrigin,
            iconOrigin,
            p[0] + maskPlaneOffset,
            p[0] + colorPlaneOffset,
            nullHandle,
            nullHandle,
        )

        return pmTrue
    }

    if data := m.pointers[p[0]]; data != nil {
        m.write(p[1], data)

        return pmTrue
    }

    raw := m.Image.Resource(rtPointer, p[0] - resourcePointerBase)

    if len(raw) < fileHeader {
        return pmFalse
    }

    // Pointer plane handles refer to the mask and color bitmap headers.
    m.words(
        p[1],
        isPointer,
        int(le.Uint16(raw[xHotspot:])),
        int(le.Uint16(raw[yHotspot:])),
        p[0] + maskPlaneOffset,
        p[0] + colorPlaneOffset,
        nullHandle,
        nullHandle,
    )

    return pmTrue
}

// winQuerySysPointer returns a tagged handle for the selected system shape.
func (m *Machine) winQuerySysPointer(p params) int {
    return systemPointerBase + p[1]
}

// winLoadPointer resolves a pointer resource in the loaded image.
func (m *Machine) winLoadPointer(p params) int {
    if m.Image.Resource(rtPointer, p[2]) == nil {
        return nullHandle
    }

    return resourcePointerBase + p[2]
}

// winDrawPointer draws a pointer from guest resource or file icon planes.
func (m *Machine) winDrawPointer(p params) int {
    return m.drawPointer(p)
}

// winShowPointer pairs nested hide requests. An extra show request
// cannot lower SV_POINTERLEVEL past its visible state.
func (m *Machine) winShowPointer(p params) int {
    if p[1] == pmFalse {
        m.pointerLevel++
    } else if m.pointerLevel > visibleLevel {
        m.pointerLevel--
    }

    return pmTrue
}

// winSetPointer selects the current pointer shape.
func (m *Machine) winSetPointer(p params) int {
    m.pointerShape = p[1]

    return pmTrue
}

// winDestroyPointer removes a pointer and clears the active shape if it was selected.
func (m *Machine) winDestroyPointer(p params) int {
    delete(m.pointers, p[0])

    if p[0] == m.pointerShape {
        m.pointerShape = nullHandle
    }

    return pmTrue
}

// winQueryPointerPos writes the current guest pointer coordinates.
func (m *Machine) winQueryPointerPos(p params) int {
    m.words(p[1], m.pointer[0], m.pointer[1])

    return pmTrue
}

// winSetPointerPos records a signed position without moving the host pointer.
func (m *Machine) winSetPointerPos(p params) int {
    m.pointer = pair{int(int32(p[1])), int(int32(p[2]))}

    return pmTrue
}

// winQueryMsgPos writes the pointer position relative to the desktop.
func (m *Machine) winQueryMsgPos(p params) int {
    origin := m.origins[m.frameHWND]

    m.words(p[1], m.pointer[0] + origin[0], m.pointer[1] + origin[1])

    return pmTrue
}

// winSetCapture assigns or releases virtual mouse capture.
func (m *Machine) winSetCapture(p params) int {
    m.capture = p[1]

    return pmTrue
}

// winQueryCapture returns the window holding capture.
func (m *Machine) winQueryCapture(_ params) int {
    return m.capture
}

// winGetKeyState reports the pressed flag for active modifier keys.
func (m *Machine) winGetKeyState(p params) int {
    const released = 0 // No key-down or toggle flags are set.

    modifiers := m.dragModifiers | m.windows.keyModifiers

    if p[1] >= vkShift && p[1] <= vkAlt &&
        modifiers & (kcShift << (p[1] - vkShift)) != 0 {
        return keyPressed
    }

    return released
}

// winCreateCursor creates a text caret with the requested dimensions.
func (m *Machine) winCreateCursor(p params) int {
    return m.createCaret(p)
}

// winSetPointerOwner acknowledges ownership within this isolated session.
func (m *Machine) winSetPointerOwner(_ params) int {
    return pmTrue
}

// winDestroyCursor removes the caret only if the caller owns it.
func (m *Machine) winDestroyCursor(p params) int {
    if m.caret.window != p[0] {
        return pmFalse
    }

    m.caret = cursor{}

    return pmTrue
}

// winShowCursor pairs hide and show requests from the cursor owner.
// PM rejects a redundant show without decrementing below zero.
func (m *Machine) winShowCursor(p params) int {
    if m.caret.window == nullHandle || m.caret.window != p[0] {
        return pmFalse
    }

    if p[1] == pmFalse {
        m.caret.hideLevel++
    } else if m.caret.hideLevel > visibleLevel {
        m.caret.hideLevel--
    } else {
        return pmFalse
    }

    return pmTrue
}
