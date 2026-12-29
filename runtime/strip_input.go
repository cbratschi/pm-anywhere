package pm

// overStrip accepts client-relative host positions in the upper frame
// control. Its lower edge is immediately above the first client row.
func (p *Presentation) overStrip(y int) bool {
    return y < 0 && y >= -p.ToolbarHeight()
}

// focusItems resolves the same real parent for focus and keyboard input.
// A field in a frame strip can coexist with client controls using its ID.
func (p *Presentation) focusItems(h int) []dialogItem {
    if _, strip := p.toolbarPosition(h); strip != nullHandle {
        return p.stripItems(strip)
    }

    return p.clientItems()
}

// controlSurface reports whether a nonclient parent still accepts input.
func (m *Machine) controlSurface(handle int) bool {
    return handle != nullHandle && (m.activeTool(handle) || handle == m.toolbarHandle())
}

// surfaceControls returns stock controls in a secondary parent's own
// coordinate system. The caller has verified the surface is still live.
func (m *Machine) surfaceControls(handle int) []dialogItem {
    if handle == m.toolbarHandle() {
        return m.stripItems(handle)
    }

    items := m.frameItems(handle)

    m.locateItems(handle, items)

    return items
}

// stripGesture dispatches a toolbar point through the live frame hierarchy.
// A registered window can take capture on mouse down. A stock control uses
// the same press, tracking and notification paths as one in a modeless tool.
// A complete gesture includes the physical release and any guest error.
func (m *Machine) stripGesture(x, y, modifiers int, complete bool) error {
    h, point, hit, err := m.framePointer(x, y)

    if err != nil || h == nullHandle || m.windowDisabled(h) {
        return err
    }

    strip := m.toolbarHandle()

    if strip == nullHandle || h != strip && !m.isDescendant(h, strip) {
        return nil
    }

    m.hotWindow = h

    //the top of the client is also the strip's local lower edge
    item, _ := m.pickControl(strip, m.stripItems(strip), x, -1 - y)

    if item.Handle == nullHandle || item.pushButton() ||
        h != item.Handle && !m.isDescendant(h, item.Handle) {
        if complete {
            return m.clickWindow(h, point, hit, modifiers)
        }

        return m.pressTarget(h, point, hit, modifiers)
    }

    if m.capture != nullHandle {
        return nil
    }

    previous := m.pressed
    m.dragModifiers = modifiers & keyModifiers

    m.pressControls(strip, x, y + m.sizes[strip][1])

    if err := m.redrawButton(previous); err != nil {
        return err
    }

    if complete && m.stripPress() {
        return m.trackStrip(x, y, true)
    }

    return nil
}

// stripPress distinguishes stock controls in an upper frame strip from a
// floating tool. A detached strip remains identifiable until cancellation.
func (p *Presentation) stripPress() bool {
    return p.trackingButton && p.buttonTool != nullHandle && p.buttonTool != p.floating
}

// trackStrip translates captured motion into the same parent's coordinates
// until release. Hiding or replacing the strip cancels the old gesture.
func (m *Machine) trackStrip(x, y int, finish bool) error {
    strip := m.buttonTool

    if strip == nullHandle || strip != m.toolbarHandle() || m.capture != nullHandle {
        m.clearPress()

        m.dragModifiers = noModifiers

        return nil
    }

    y += m.sizes[strip][1]

    if finish {
        err := m.releaseControls(strip, x, y)

        m.dragModifiers = noModifiers

        return err
    }

    _, err := m.TrackControl(x, y)

    return err
}
