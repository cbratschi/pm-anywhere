package pm

import "slices"

// pmerrInvalidHPTR is PMERR_INVALID_HPTR for an unavailable or invalid HPOINTER.
const pmerrInvalidHPTR = 0x101b

// pointerInfo holds the packed 32-bit POINTERINFO fields in PMWIN.H order.
type pointerInfo [pointerFields]int

// pointerFlag and the remaining indices address POINTERINFO in ULONGs.
const (
    pointerFlag = iota
    pointerHotX
    pointerHotY
    pointerMask
    pointerColor
    pointerMiniMask
    pointerMiniColor
    pointerFields
    pointerInfoBytes = pointerFields * dwordBytes
)

// guestPointer retains the descriptor and pixels independently of the
// caller's POINTERINFO storage and source bitmap lifetime.
type guestPointer struct {
    info    pointerInfo
    artwork pointerArtwork
    thread  int // Only the creator can call WinDestroyPointer.
}

// winCreatePointer constructs a monochrome pointer from a double-height
// GPI mask. The final two arguments are LONGs measured from the lower left.
func (m *Machine) winCreatePointer(p params) int {
    info := pointerInfo{
        pointerFlag: p[2],
        pointerHotX: p[3],
        pointerHotY: p[4],
        pointerMask: p[1],
    }

    return m.createPointer(info)
}

// winCreatePointerIndirect snapshots the caller's packed POINTERINFO
// and the bitmaps for the normal-size pointer.
func (m *Machine) winCreatePointerIndirect(p params) int {
    if !m.guestBuffer(p[1], pointerInfoBytes, readAccess) {
        return nullHandle
    }

    data := m.read(p[1], pointerInfoBytes)

    var info pointerInfo

    for i := range info {
        info[i] = int(le.Uint32(data[i * dwordBytes:]))
    }

    return m.createPointer(info)
}

// createPointer validates and retains a private pointer. An invalid bitmap
// or exhausted per-process storage returns NULLHANDLE without a partial entry.
func (m *Machine) createPointer(info pointerInfo) int {
    if len(m.pointers) >= maxWindowPointers || info[pointerMask] == nullHandle {
        return nullHandle
    }

    artwork := m.snapshotPointer(info)

    if artwork.pixels == nil {
        return nullHandle
    }

    bounds := artwork.pixels.Bounds()
    pixels := bounds.Dx() * bounds.Dy()

    for _, pointer := range m.pointers {
        size := pointer.artwork.pixels.Bounds().Size()
        pixels += size.X * size.Y
    }

    if pixels > maxPicturePixels {
        return nullHandle
    }

    handle := m.next()
    m.pointers[handle] = guestPointer{info: info, artwork: artwork, thread: m.workerID}

    return handle
}

// winQueryPointerInfo writes the hotspot and bitmap plane handles for a file
// icon, custom pointer or LX resource. Bitmap-array offsets never describe
// the hotspot. Use the same full-size entry selected for display.
func (m *Machine) winQueryPointerInfo(p params) int {
    handle, out := p[0], p[1]

    if !m.guestBuffer(out, pointerInfoBytes, writeAccess) {
        return pmFalse
    }

    if pointer, ok := m.pointers[handle]; ok {
        m.words(out, pointer.info[:]...)

        return pmTrue
    }

    info := pointerInfo{
        pointerFlag:  pmTrue,
        pointerMask:  handle + maskPlaneOffset,
        pointerColor: handle + colorPlaneOffset,
    }

    if m.services.fileIcons[handle] != nil {
        info[pointerFlag] = pmFalse
    } else {
        if pointerTag(handle) != resourcePointerTag {
            return m.pmFailure(pmerrInvalidHPTR)
        }

        plane := readPointerPlane(m.pointerFile(handle))

        if plane.side == 0 {
            return m.pmFailure(pmerrInvalidHPTR)
        }

        info[pointerHotX], info[pointerHotY] = plane.hotspot.X, plane.hotspot.Y

        if plane.icon {
            info[pointerFlag] = pmFalse
        }

        if plane.depth == maskDepth {
            info[pointerColor] = nullHandle
        }
    }

    m.words(out, info[:]...)

    return pmTrue
}

// winQuerySysPointer returns a tagged handle for the selected system shape.
func (m *Machine) winQuerySysPointer(p params) int {
    return systemPointerBase + p[1]
}

// winLoadPointer creates a private HPOINTER for every successful request.
// Pixel storage is immutable and shared across independently owned copies.
func (m *Machine) winLoadPointer(p params) int {
    if p[0] != hwndDesktop {
        return m.pmFailure(pmerrInvalidHWND)
    }

    ref := m.frameResourcePointer(p[1], p[2])

    if ref == nullHandle {
        return m.pmFailure(pmerrResourceNotFound)
    }

    if len(m.pointerCopies) >= maxWindowPointers {
        return nullHandle
    }

    for copyID := range maxWindowPointers {
        slot := copyID << pointerSlotShift | p[2]

        if _, used := m.pointerCopies[slot]; !used {
            m.pointerCopies[slot] = pointerCopy{key: ref &^ pointerTagMask, thread: m.workerID}

            return resourcePointerBase | slot
        }
    }

    return nullHandle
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

// winDestroyPointer releases a private pointer created by this thread.
// Neither system shapes nor the frame's own icon belong to the caller.
func (m *Machine) winDestroyPointer(p params) int {
    if pointerTag(p[0]) == resourcePointerTag {
        slot := p[0] &^ pointerTagMask
        loaded, ok := m.pointerCopies[slot]

        if !ok || loaded.thread != m.workerID || p[0] & frameResourceBit != 0 {
            return m.pmFailure(pmerrInvalidHPTR)
        }

        delete(m.pointerCopies, slot)

        if loaded.key | resourcePointerBase == m.resourceShape {
            m.resourceShape = nullHandle
            m.resourceArtwork = pointerArtwork{}
        }
    } else {
        if pointer, ok := m.pointers[p[0]]; !ok || pointer.thread != m.workerID {
            return m.pmFailure(pmerrInvalidHPTR)
        }

        delete(m.pointers, p[0])
    }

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

// winQueryMsgPos writes the last retrieved QMSG.ptl in desktop coordinates.
// An invalid POINTL destination leaves guest memory untouched.
func (m *Machine) winQueryMsgPos(p params) int {
    if !m.guestBuffer(p[1], pointBytes, writeAccess) {
        return pmFalse
    }

    at := m.callerInput().lastMessage.at

    m.words(p[1], at[0], at[1])

    return pmTrue
}

// winSetCapture routes pointing device messages to the guest's capture
// window. Releasing it posts a fresh WM_MOUSEMOVE to the uncovered HWND,
// even if the pointer stayed at the same desktop location.
func (m *Machine) winSetCapture(p params) int {
    previous := m.capture
    m.capture = p[1]

    if previous != nullHandle && m.capture == nullHandle {
        m.reactivatePointer(previous)
    }

    return pmTrue
}

// discardPointerTarget retires input state for a disappearing PM subtree.
// A pending capture-release move can outlive the callback that posted it.
// Keep unrelated motion and other messages in their original queue order.
func (p *Presentation) discardPointerTarget(hwnd int) {
    removed := func(h int) bool {
        for range maxWindowDepth {
            if h == hwnd {
                return true
            }

            if h == nullHandle || h == hwndDesktop || h == hwndObject {
                return false
            }

            h = p.windowParent(h)
        }

        return false
    }

    if removed(p.hotWindow) {
        p.hotWindow = nullHandle
        p.pointerShape = nullHandle
    }

    if removed(p.capture) {
        p.capture = nullHandle
    }

    if removed(p.gesture.target) {
        p.gesture = primaryGesture{}
    }

    if removed(p.dragTarget) {
        p.dragTarget = nullHandle
        p.dragModifiers = noModifiers
    }

    p.queue = slices.DeleteFunc(p.queue, func(msg queuedMessage) bool {
        id := msg.event[1]

        return (id == wmMouseMove || id == wmMouseEnter || id == wmMouseLeave) &&
            removed(msg.event[0])
    })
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
