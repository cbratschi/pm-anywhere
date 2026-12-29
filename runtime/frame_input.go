package pm

import "image"

// dialogSurface finds a guest-painted window under the host pointer in
// an ordinary client, document or dialog. It returns any hit test error.
// Stock controls own their events. Guest surfaces also receive the
// original WM_HITTEST result alongside their local coordinates.
func (m *Machine) dialogSurface(x, y int) (int, int, int, error) {
    pane := m.documentPane()
    hasPanes := pane != nullHandle || m.hasClientPanes()
    inDialog := m.modal != nil && m.modal.frame != nullHandle

    if !hasPanes && !inDialog {
        return nullHandle, unusedParam, htNormal, nil
    }

    h, point, hit, err := m.contextTarget(x, y)

    if err != nil || h == nullHandle || m.windowDisabled(h) {
        return nullHandle, unusedParam, htNormal, err
    }

    if hasPanes && (h == pane || m.clientPaneTarget(h)) || inDialog && m.dialogSurfaceTarget(h) {
        return h, point, hit, nil
    }

    return nullHandle, unusedParam, htNormal, nil
}

// moveDialogPointer sends WM_MOUSEMOVE to the guest-painted surface
// under the pointer. It reports whether the host should repaint and
// returns guest execution errors. A pointer change alone needs no new snapshot.
func (m *Machine) moveDialogPointer(x, y int) (bool, error) {
    client := m.clientHWND
    point := image.Pt(x, m.sizes[client][1] - 1 - y)

    m.surfacePoint(client, x, y)

    if !point.In(m.clientRect(client)) || m.modal != nil && m.modal.system != nil {
        return m.pointerMotion(nullHandle, htNormal)
    }

    h, hit, err := m.surfaceHit(client, point)

    if err != nil {
        return false, err
    }

    switch {
        case h == m.bandTarget && m.TracksImagePointer():
            //the retained bitmap owns only its own hit-tested area

        case m.desktopChild(h) != nullHandle:
            //a desktop child can accept the hit without taking focus

        case h == client && m.registeredClient():
            //the client itself owns the exposed area

        case h != m.documentPane() && !m.clientPaneTarget(h) && !m.dialogSurfaceTarget(h):
            h = nullHandle
    }

    return m.pointerMotion(h, hit)
}

// dialogSurfaceTarget identifies a guest-painted child in the active
// dialog. Ordinary dialog controls handle motion through their own paths.
func (m *Machine) dialogSurfaceTarget(h int) bool {
    if m.modal == nil || m.modal.frame == nullHandle {
        return false
    }

    item, ok := m.activeDialogItem(h)

    return ok && item.Style & wsVisible != 0 && m.paintsSurface(item)
}

// PressControl starts a dialog gesture and reports whether the host should
// repaint. A negative position cancels a pending press or frame tracking,
// waiting for a suspended guest to finish its callback if necessary.
// It returns any error raised while running the guest.
func (m *Machine) PressControl(x, y, modifiers int) (bool, error) {
    if m.Busy() {
        if x < 0 || y < 0 {
            m.deferRelease(releaseCancel, x, y, noModifiers)
        }

        return false, nil
    }

    if x < 0 || y < 0 {
        if m.gesture.desktop {
            return true, m.DragTo(x, y, true)
        }
    } else if m.popupWindow() == nullHandle {
        if target, point, hit, handled, err := m.desktopHit(x, y); handled {
            m.clientPress = clientPress{}

            m.clearPress()

            if err != nil || target == nullHandle {
                return false, err
            }

            return true, m.pressOverlay(target, point, hit, modifiers)
        }
    }

    previous := m.pressed
    changed := m.PressButton(x, y)

    if err := m.redrawButton(previous); err != nil {
        return false, err
    }

    if x < 0 || y < 0 {
        if m.windows.tracking != nil {
            return true, m.Key(noCharacter, vkEsc, noModifiers)
        }

        if m.modal != nil && m.dragTarget != nullHandle {
            return true, m.DragTo(x, y, true)
        }

        return changed, nil
    }

    if m.modal == nil || m.modal.frame == nullHandle ||
        m.buttonOrigin != nullHandle || m.sliderDrag != nullHandle {
        return changed, nil
    }

    before, dialog := m.paintSerial, m.modal

    if err := m.BeginDrag(x, y, modifiers); err != nil {
        return false, err
    }

    return changed || before != m.paintSerial || dialog != m.modal ||
        m.dragTarget != nullHandle || m.Busy(), nil
}

// DoubleClick completes the second press over a guest-painted client, child or
// subclassed dialog button, deferring its release while the guest is busy.
// The guest decides whether to open a file, enter a directory or do nothing.
// It returns any guest execution error.
func (m *Machine) DoubleClick(x, y, modifiers int) error {
    if m.Busy() {
        m.deferRelease(releaseDoubleClick, x, y, modifiers)

        return nil
    }

    //a direct DoubleClick supplies the complete gesture. A tracked one
    //must agree with the latest physical presses across all PM clients
    if m.trackingButton && !m.clientPress.paired {
        return m.ClickWithModifiers(x, y, modifiers)
    }

    m.clientPress = clientPress{}
    h, point, hit, err := m.dialogSurface(x, y)

    if err != nil {
        return err
    }

    if h == nullHandle && !m.FixedDialog() && m.modal == nil && m.usesCanvas() {
        target, local, code, err := m.contextTarget(x, y)

        if err != nil {
            return err
        }

        if target == m.clientHWND {
            h, point, hit = target, local, code
        }
    }

    if h == nullHandle && m.FixedDialog() {
        button, _ := m.buttonAt(x, y)

        if item, ok := m.activeDialogItem(button); ok && item.pushButton() && m.procs[button] != nullPointer {
            localX := x - item.X
            localY := m.sizes[m.clientHWND][1] - 1 - y - item.Y
            h, point = button, localX & wordMask | localY << wordBits
        }
    }

    if h == nullHandle || m.windows.tracking != nil || m.windows.inputDisabled {
        return m.ClickWithModifiers(x, y, modifiers)
    }

    m.clearPress()

    m.dragTarget = nullHandle
    m.gesture = primaryGesture{}
    m.dragModifiers = modifiers & keyModifiers

    defer func() {
        m.dragModifiers = noModifiers
    }()

    flags := mouseParams(hit, m.dragModifiers)

    m.post(event{h, wmButton1DblClk, point, flags})
    m.post(event{h, queuedButtonUp, point, flags})

    return m.Run()
}

// dialogTrackInfo supplies a default TRACKINFO in frame-relative PM pixels.
// The subclass can override its minimum and maximum before tracking starts.
func (m *Machine) dialogTrackInfo(flags, addr int) int {
    if addr == nullPointer {
        return pmFalse
    }

    frame := m.modal.frame
    bounds := m.sizes[frame]
    dx, dy := systemValue(svCxBorder), systemValue(svCyBorder)
    minWidth := systemValue(svCxMinMaxButton) + systemValue(svCxSizeBorder) * 2
    minHeight := systemValue(svCyTitleBar) + systemValue(svCySizeBorder) * 2

    //the frame and virtual desktop use the same unscaled pixel grid
    m.words(addr,
        dx, dy, dx, dy, dx, dy,
        0, 0, bounds[0], bounds[1],
        0, 0, systemValue(svCxScreen), systemValue(svCyScreen),
        minWidth, minHeight, systemValue(svCxScreen), systemValue(svCyScreen),
        flags,
    )

    return pmTrue
}

// trackDialogFrame handles WM_TRACKFRAME from a resizable secondary window.
// Only an accepted change moves the origin and reformats its children.
func (m *Machine) trackDialogFrame(flags int) int {
    frame := m.modal.frame

    if m.values[pair{frame, qwlStyle}] & fsSizeBorder == 0 ||
        flags & tfMove == 0 || flags & tfMove == tfMove || m.windows.tracking != nil {
        return pmFalse
    }

    if m.send(frame, wmQueryTrackInfo, flags, frameSWP) == pmFalse ||
        m.trackRectangle(frame, frameSWP) == pmFalse {
        return pmFalse
    }

    rect := m.gpiRect(frameSWP + trackRectOffset)
    old := m.sizes[frame]
    next := pair{rect.Dx(), rect.Dy()}

    if rect.Empty() || next[0] > maxSurfaceAxis || next[1] > maxSurfaceAxis || old == next {
        return pmFalse
    }

    origin := m.origins[frame]
    m.origins[frame] = pair{origin[0] + rect.Min.X, origin[1] + rect.Min.Y}

    m.setDialogSize(next)

    m.modal.layout = true

    m.send(frame, size, old[0] | old[1] << wordBits, next[0] | next[1] << wordBits)

    return pmTrue
}
