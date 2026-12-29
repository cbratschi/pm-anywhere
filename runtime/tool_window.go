package pm

import "image"

// ToolWindow describes a modeless PM frame that can remain visible during
// a document drag. Its controls still belong to the guest's message queue.
type ToolWindow struct {
    Handle    int
    Title     string
    Client    *ClientView
    Left, Top int // Logical client origin relative to the document's upper-left corner.
}

// Image paints the tool at the host DPI, including text and spin controls.
// It returns nil for surfaces outside the supported allocation budget.
func (tool *ToolWindow) Image(dpi int) *image.RGBA {
    dpi = min(384, max(96, dpi))
    width := (tool.Client.Width * dpi + 48) / 96
    height := (tool.Client.Height * dpi + 48) / 96

    if width <= 0 || height <= 0 || width * height > 4 << 20 {
        return nil
    }

    screen := image.NewRGBA(image.Rect(0, 0, width, height))

    tool.Client.PaintAtDPI(screen, dpi)

    return screen
}

// paletteFrame identifies a fixed, independently positioned tool window
// by its PM frame styles, even before its owner makes it visible.
func (p *Presentation) paletteFrame(hwnd int) bool {
    const (
        palette  = fsNoMoveWithOwner | fsDlgBorder
        excluded = fsSysModal | fsSizeBorder | fsTaskList
    )

    return p.values[pair{hwnd, qwlStyle}] & (palette | excluded) == palette
}

// paletteControl reports whether the nearest enclosing PM frame is a
// palette. Labels may live inside a client static and set their own font.
func (p *Presentation) paletteControl(hwnd int) bool {
    for range maxWindowDepth {
        hwnd = p.parents[hwnd]

        if hwnd == nullHandle || hwnd == hwndDesktop {
            return false
        }

        if p.systemClasses[hwnd] == wcFrame {
            return p.paletteFrame(hwnd)
        }
    }

    return false
}

// toolFrame recognizes a fixed palette owned by the current document or
// one of its children. Capture does not make an unrelated frame a tool.
func (m *Machine) toolFrame(hwnd int) bool {
    owner := m.owners[hwnd]

    if !m.paletteFrame(hwnd) || owner == nullHandle || m.destroying[owner] {
        return false
    }

    if owner != m.frameHWND && owner != m.clientHWND &&
        !m.isDescendant(owner, m.frameHWND) && !m.isDescendant(owner, m.clientHWND) {
        return false
    }

    //temporarily disabling an owner does not make its open palette modal
    return hwnd == m.floating || !m.windowDisabled(owner) && !m.windowDisabled(m.clientHWND)
}

// activeTool rejects stale input from a hidden, destroyed or covered tool.
func (m *Machine) activeTool(h int) bool {
    size := m.sizes[h]

    return h != 0 && h == m.floating && !m.Modal() &&
        !m.destroying[h] && m.parents[h] == hwndDesktop &&
        m.values[pair{h, qwlStyle}] & wsVisible != 0 &&
        size[0] > 0 && size[1] > 0 && size[0] <= maxSurfaceAxis && size[1] <= maxSurfaceAxis
}

// FloatingWindow returns the guest's modeless tool without replacing the
// document's client or transferring focus. Hidden tools return nil.
func (m *Machine) FloatingWindow() *ToolWindow {
    h := m.floating

    if !m.activeTool(h) {
        return nil
    }

    size := m.sizes[h]
    view := &ClientView{
        Width:  size[0],
        Height: size[1],
        Dialog: true,
    }
    items := m.frameItems(h)

    m.locateItems(h, items)

    m.drawClientItems(view, items, nil)

    origin := m.origin(h)
    base := m.origin(m.clientHWND)

    return &ToolWindow{
        Handle: h,
        Title:  m.titles[h],
        Client: view,
        Left:   origin[0] - base[0],
        Top:    base[1] + m.sizes[m.clientHWND][1] - origin[1] - size[1],
    }
}

// MoveTool commits a host caption drag in document-relative logical pels.
// The tool belongs to the desktop. Its origin is a lower-left corner, not
// the topmost pel used when mapping a physical pointer sample.
func (m *Machine) MoveTool(handle, left, top int) error {
    if !m.activeTool(handle) || m.windows.inputDisabled || m.capture != nullHandle ||
        m.trackingButton || m.Busy() {
        return nil
    }

    base := m.origin(m.clientHWND)
    x := base[0] + left
    y := base[1] + m.sizes[m.clientHWND][1] - top - m.sizes[handle][1]

    if m.origins[handle] == (pair{x, y}) {
        return nil
    }

    m.setWindowPosition(params{handle, nullHandle, x, y, unusedParam, unusedParam, swpMove})

    return m.Run()
}

// MoveToolPointer routes uncaptured motion within a modeless frame. It
// reports whether the visible presentation changed. A cursor change alone
// is available through PointerHandle without repainting the tool or owner.
func (m *Machine) MoveToolPointer(handle, x, y int, leave bool) (bool, error) {
    if !m.activeTool(handle) || m.windows.inputDisabled || m.capture != nullHandle ||
        m.trackingButton || m.dragTarget != nullHandle || m.windows.tracking != nil ||
        m.Context != nil || m.popupWindow() != nullHandle || m.Busy() {
        return false, nil
    }

    previous := m.hotWindow
    leaving := previous == handle || m.isDescendant(previous, handle)

    if leave && !leaving {
        return false, nil
    }

    current := m.Presentation
    point := image.Pt(x, m.sizes[handle][1] - 1 - y)
    target, hit := nullHandle, htNormal

    m.surfacePoint(handle, x, y)

    if !leave && point.In(m.clientRect(handle)) {
        var err error

        target, hit, err = m.inputPointer(handle, point)

        if err != nil {
            return false, err
        }
    }

    if current != m.Presentation || !m.activeTool(handle) {
        return true, nil
    }

    changed, err := m.pointerMotion(target, hit)

    return changed || !m.activeTool(handle) || m.Context != nil, err
}

// PressTool captures the pressed control part of a modeless tool.
// TrackButton and ClickTool then use that frame's coordinates. A document
// drag keeps priority until its capture ends.
func (m *Machine) PressTool(handle, x, y int) bool {
    m.clientPress = clientPress{}

    if !m.activeTool(handle) || m.capture != nullHandle {
        return false
    }

    return m.pressControls(handle, x, y)
}

// pressControls captures the stock control under a point in the given
// surface. Both modeless windows and frame strips use local coordinates.
func (m *Machine) pressControls(handle, x, y int) bool {
    m.surfacePoint(handle, x, y)

    before, part := m.pressed, m.pressPart
    m.buttonTool = handle
    m.trackingButton = true
    m.sliderDrag = nullHandle
    m.buttonOrigin, m.pressPart = m.buttonAt(x, y)
    m.pressed = m.pressedPart()

    if m.buttonOrigin == nullHandle {
        m.sliderDrag = m.sliderAt(handle, m.surfaceControls(handle), x, y)
    }

    return before != m.pressed || part != m.pressPart
}

// PressToolControl begins a tool gesture, including any synchronous drawing
// requested by the owner of the pressed control. It reports whether the
// pressed state changed and returns any error from repainting the button.
func (m *Machine) PressToolControl(handle, x, y int) (bool, error) {
    previous := m.pressed
    changed := m.PressTool(handle, x, y)

    return changed, m.redrawButton(previous)
}

// ClickTool sends a pointer click in top-left client coordinates. The
// document retains capture until its drag finishes.
func (m *Machine) ClickTool(handle, x, y int) error {
    if !m.activeTool(handle) || m.capture != nullHandle ||
        m.trackingButton && m.buttonTool != handle {
        return nil
    }

    return m.releaseControls(handle, x, y)
}

// releaseControls commits a captured slider or matching stock control on
// the same surface. Its owner may close or reparent it during a callback.
func (m *Machine) releaseControls(handle, x, y int) error {
    m.surfacePoint(handle, x, y)

    if m.sliderDrag != nullHandle {
        item, ok := m.toolSlider(handle)

        m.clearPress()

        if ok {
            _, err := m.moveSlider(handle, item, x, y, false)

            return err
        }

        return nil
    }

    previous := m.pressed
    released := m.releaseButton(x, y)

    if err := m.redrawButton(previous); err != nil {
        return err
    }

    if !released || !m.controlSurface(handle) {
        return nil
    }

    return m.clickControls(handle, m.surfaceControls(handle), x, y)
}

// CloseTool requests SC_CLOSE on the guest frame. The program decides
// whether to hide or destroy its controls.
func (m *Machine) CloseTool(handle int) error {
    if !m.activeTool(handle) || m.capture != 0 {
        return nil
    }

    m.post(event{handle, wmSysCommand, scClose})

    return m.Run()
}
