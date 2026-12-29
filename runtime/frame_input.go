package pm

// dialogSurface finds a guest-painted child at a host point in a dialog
// or a document pane. Standard controls keep their own input handling.
func (m *Machine) dialogSurface(x, y int) (int, int) {
    if pane := m.documentPane(); pane != nullHandle && !m.Disabled[pane] {
        if h, point := m.contextTarget(x, y); h == pane {
            return h, point
        }
    }

    if m.modal != nil && m.modal.frame != nullHandle {
        h, point := m.contextTarget(x, y)
        item, ok := m.activeDialogItem(h)

        if ok && item.Style & wsVisible != 0 && !m.Disabled[h] && m.paintsSurface(item) {
            return h, point
        }
    }

    return nullHandle, 0
}

// moveDialogPointer sends WM_MOUSEMOVE to the child that owns the image,
// splitter or sizing grip. It reports whether the host should repaint and
// returns guest execution errors. A pointer change alone needs no new snapshot.
func (m *Machine) moveDialogPointer(x, y int) (bool, error) {
    h, point := m.dialogSurface(x, y)
    m.hotWindow = h
    m.pointerShape = nullHandle

    if h == nullHandle {
        return false, nil
    }

    before, dialog := m.paintSerial, m.modal

    m.post(event{h, wmMouseMove, point})

    if err := m.Run(); err != nil {
        return false, err
    }

    return before != m.paintSerial || dialog != m.modal || m.Stopped() || m.Busy(), nil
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

    h, point := m.dialogSurface(x, y)

    if h == nullHandle && !m.FixedDialog() && m.modal == nil && m.usesCanvas() {
        if target, local := m.contextTarget(x, y); target == m.clientHWND {
            h, point = target, local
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
    m.dragModifiers = modifiers & keyModifiers

    defer func() {
        m.dragModifiers = noModifiers
    }()

    flags := m.dragModifiers << wordBits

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
