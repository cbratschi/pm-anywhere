package pm

import "image"

// ToolWindow describes a modeless PM frame that can remain visible during
// a document drag. Its controls still belong to the guest's message queue.
type ToolWindow struct {
    Handle int
    Title  string
    Client *ClientView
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

// toolFrame recognizes an auxiliary desktop frame created while its document
// has capture. A fixed, independently positioned palette may also open after
// release. Only use that fallback for an enabled owner outside a modal loop.
func (m *Machine) toolFrame(hwnd int) bool {
    if m.capture != 0 &&
        (m.capture == m.clientHWND || m.isDescendant(m.capture, m.clientHWND)) {
        return true
    }

    return m.owners[hwnd] == m.frameHWND &&
        !m.Disabled[m.frameHWND] && !m.Disabled[m.clientHWND] && m.paletteFrame(hwnd)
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

    for _, item := range items {
        m.drawItem(view, item)
    }

    return &ToolWindow{Handle: h, Title: m.titles[h], Client: view}
}

// PressTool captures the pressed half or push button of a modeless tool.
// TrackButton and ClickTool then use that frame's coordinates. A document
// drag keeps priority until its capture ends.
func (m *Machine) PressTool(handle, x, y int) bool {
    if !m.activeTool(handle) || m.capture != nullHandle {
        return false
    }

    before, step := m.pressed, m.spinStep
    m.buttonTool = handle
    m.trackingButton = true
    m.sliderDrag = nullHandle
    m.buttonOrigin, m.spinStep = m.buttonAt(x, y)
    m.pressed = m.buttonOrigin

    if m.buttonOrigin == nullHandle {
        items := m.frameItems(handle)

        m.locateItems(handle, items)

        m.sliderDrag = m.sliderAt(handle, items, x, y)
    }

    return before != m.pressed || step != m.spinStep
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

    if !released || !m.activeTool(handle) {
        return nil
    }

    items := m.frameItems(handle)

    m.locateItems(handle, items)

    return m.clickControls(handle, items, x, y)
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
