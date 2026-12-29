package pm

import (
    "image"
    "slices"
)

// PopupView describes a guest-painted desktop child. Its origin is relative
// to the client surface and may overlap the bottom of the toolbar. Keyboard
// focus, ownership and stacking order are independent in PM.
type PopupView struct {
    ControlBox
    Handle  int
    Delay   int          // Guest interval in milliseconds.
    Serial  int          // Legacy callback token, invalidated by replacement or delivery.
    Parents []*PopupView // Visible owners of a focused window, back to front.
    Behind  []*PopupView // Lower nonactivating desktop siblings, back to front.
    Order   int          // Desktop sibling rank, increasing toward the front.
    Marks   []Mark
    Runs    []TextRun
    Icons   []IconRun
}

// Layers returns the desktop child and the other visible windows in its
// group, back to front. Raising an owner does not change keyboard focus.
// The caller may reorder the slice without altering the snapshot.
func (v *PopupView) Layers() []*PopupView {
    if v == nil {
        return nil
    }

    layers := make([]*PopupView, 0, len(v.Parents) + len(v.Behind) + 1)
    layers = append(layers, v.Behind...)
    layers = append(layers, v.Parents...)
    layers = append(layers, v)

    slices.SortFunc(layers, func(a, b *PopupView) int {
        return a.Order - b.Order
    })

    return layers
}

// popupWindow identifies a focused custom desktop child. The main frame,
// active dialog and ordinary desktop clients have separate host surfaces.
func (m *Machine) popupWindow() int {
    if m.modal != nil && m.modal.frame == m.focus {
        return nullHandle
    }

    return m.desktopChild(m.focus)
}

// desktopChild returns h only for a visible custom PM desktop child.
// The frame and its ordinary client already have their own surfaces.
func (m *Machine) desktopChild(h int) int {
    s := m.sizes[h]

    if h == m.frameHWND ||
        h == m.clientHWND ||
        m.parents[h] != hwndDesktop ||
        m.systemClasses[h] != registeredClass ||
        m.hiddenWindow(h) ||
        m.destroying[h] ||
        m.procs[h] == nullPointer ||
        s[0] <= 0 ||
        s[0] > maxSurfaceAxis ||
        s[1] <= 0 ||
        s[1] > maxSurfaceAxis {
        return nullHandle
    }

    return h
}

// popupOwners follows the normalized PM owner of each focused desktop
// layer. Ignore hidden layers without assigning the remaining levels to
// another menu. Bound cycles and avoid drawing a window more than once.
func (m *Machine) popupOwners(active int) []int {
    var owners []int

    for h, depth := active, 0; h != nullHandle && depth < maxWindowDepth; depth++ {
        h = m.frameOwner(h)

        if h == nullHandle || h == active || h == m.frameHWND ||
            m.parents[h] != hwndDesktop || slices.Contains(owners, h) {
            break
        }

        if m.desktopChild(h) != nullHandle && m.windowShown(h) {
            owners = append(owners, h)
        }
    }

    m.sortWindows(owners)

    return owners
}

// tipView returns the front nonactivating desktop layer along with all
// lower siblings. Only the focused window and its PM owner chain belong
// to a popup. An independent window can use the same guest procedure.
func (m *Machine) tipView(compound bool) *PopupView {
    active := m.popupWindow()

    var siblings []int

    for h, parent := range m.parents {
        if parent != hwndDesktop || h == active || m.desktopChild(h) == nullHandle ||
            m.isDescendant(m.focus, h) || !m.windowShown(h) {
            continue
        }

        siblings = append(siblings, h)
    }

    if len(siblings) == 0 {
        return nil
    }

    m.sortWindows(siblings)

    owners := m.popupOwners(active)

    var layers []*PopupView

    for _, h := range siblings {
        if !slices.Contains(owners, h) {
            layers = append(layers, m.desktopLayer(h, compound))
        }
    }

    if len(layers) == 0 {
        return nil
    }

    front := layers[len(layers) - 1]

    if len(layers) > 1 {
        front.Behind = layers[:len(layers) - 1]
    }

    return front
}

// overlayAt checks the actual sample against the desktop stack. A separate
// window elsewhere on the screen must not mask a lower layer at this point.
func (m *Machine) overlayAt(at image.Point) bool {
    for h, parent := range m.parents {
        if parent == hwndDesktop && m.desktopChild(h) != nullHandle &&
            m.windowOrder(h) > m.windowOrder(m.frameHWND) && at.In(m.windowRect(h)) {
            return true
        }
    }

    return false
}

// desktopHit checks the physical point over the active client. A transparent
// overlay leaves the underlying client or stock control in charge. The
// hit result is the low word of MPARAM2 for the physical event. HT_DISCARD
// and HT_ERROR consume the sample without falling through to another window.
func (m *Machine) desktopHit(x, y int) (target, point, hit int, handled bool, err error) {
    client := m.clientHWND
    origin := m.origin(client)

    if m.InBrowser() {
        x -= m.origins[client][0]
    }

    at := image.Pt(origin[0] + x, origin[1] + m.sizes[client][1] - 1 - y)

    if !m.overlayAt(at) {
        return nullHandle, unusedParam, htNormal, false, nil
    }

    m.pointer = pair{at.X, at.Y}
    target, hit, err = m.inputPointer(hwndDesktop, at)

    if err != nil || target == nullHandle {
        return nullHandle, unusedParam, htNormal, true, err
    }

    if m.desktopChild(target) == nullHandle {
        //a class beneath HT_TRANSPARENT has already answered this query
        if m.systemClasses[target] != registeredClass ||
            m.classes[m.fields[target].class].style & csHitTest == 0 {
            return nullHandle, unusedParam, htNormal, false, nil
        }
    }

    return target, m.localPointer(target), hit, true, nil
}

// pressOverlay keeps a resolved desktop press paired with its physical
// release, even when HT_TRANSPARENT selected the underlying client.
// A callback can replace the presentation or consume the entire gesture.
func (m *Machine) pressOverlay(target, point, hit, modifiers int) error {
    current := m.Presentation

    if err := m.pressTarget(target, point, hit, modifiers); err != nil {
        return err
    }

    if m.Presentation == current && m.gesture.target == target {
        m.gesture.desktop = true
    }

    return nil
}

// surfaceHit lets an overlapping desktop child answer WM_HITTEST first.
// HT_TRANSPARENT passes through to the current client or frame below it.
// A failed guest callback stops the search and returns its error.
func (m *Machine) surfaceHit(parent int, point image.Point) (int, int, error) {
    at := image.Pt(m.pointer[0], m.pointer[1])

    if m.overlayAt(at) {
        return m.inputPointer(hwndDesktop, at)
    }

    return m.inputPointer(parent, point)
}

// popupView gathers the focused desktop child and its visible owners.
// Guest paint content never determines membership of the owner chain.
func (m *Machine) popupView() *PopupView {
    h := m.popupWindow()

    if h == nullHandle {
        return nil
    }

    combined := m.InBrowser()
    v := m.desktopLayer(h, combined)

    for _, owner := range m.popupOwners(h) {
        v.Parents = append(v.Parents, m.desktopLayer(owner, combined))
    }

    return v
}

// desktopLayer measures a desktop child from the host surface. A compound
// frame includes left frame controls, while an ordinary client does not.
func (m *Machine) desktopLayer(h int, compound bool) *PopupView {
    view := m.popupLayer(h)

    if !compound {
        view.X += m.origin(m.frameHWND)[0] - m.origin(m.clientHWND)[0]
    }

    return view
}

// popupLayer gathers one window's paint calls in top-left coordinates.
func (m *Machine) popupLayer(h int) *PopupView {
    size, pos := m.sizes[h], m.origin(h)
    top := m.origin(m.clientHWND)[1] + m.sizes[m.clientHWND][1]
    v := &PopupView{
        ControlBox: ControlBox{
            X:    pos[0] - m.origin(m.frameHWND)[0],
            Y:    top - pos[1] - size[1],
            W:    size[0],
            H:    size[1],
            Text: m.titles[h],
        },
        Marks: m.marks[h],
    }

    v.Handle = h
    v.Order = m.windowOrder(h)
    v.Delay, v.Serial = m.timerDetails(h)

    for _, r := range m.Labels {
        if r.Window == h {
            metrics := r.Font.Metrics()

            if r.Font.Vertical {
                r.X -= metrics.Height()
                r.Y = v.H - r.Y - metrics.Width(r.Text)
            } else {
                r.Y = v.H - r.Y - metrics.Height()
            }

            v.Runs = append(v.Runs, r)
        }
    }

    for _, icon := range m.icons {
        if icon.Window == h {
            icon.Y = v.H - icon.Y - icon.H
            v.Icons = append(v.Icons, icon)
        }
    }

    return v
}

// popupTarget accepts the focused popup and visible ancestors so the guest
// can switch cascades without forcing the user to dismiss a submenu first.
func (m *Machine) popupTarget(h int) bool {
    active := m.popupWindow()

    return active != nullHandle &&
        h != nullHandle &&
        (h == active || slices.Contains(m.popupOwners(active), h))
}

// popupPoint maps a host position to the desktop, checks WM_HITTEST,
// and returns the real target, local point, PM hit code and any callback
// error. Reject stale input before changing the desktop pointer.
func (m *Machine) popupPoint(h, x, y int) (int, int, int, error) {
    size := m.sizes[h]

    if !m.popupTarget(h) || x < 0 || y < 0 || x >= size[0] || y >= size[1] {
        return nullHandle, unusedParam, htNormal, nil
    }

    origin := m.origin(h)
    localY := size[1] - 1 - y
    m.pointer = pair{origin[0] + x, origin[1] + localY}

    target, hit, err := m.inputPointer(hwndDesktop, image.Pt(m.pointer[0], m.pointer[1]))

    if err != nil || !m.popupTarget(target) {
        return nullHandle, unusedParam, htNormal, err
    }

    return target, m.localPointer(target), hit, nil
}

// PopupContextAt delivers a secondary click to the guest popup under the
// pointer. The window procedure decides whether to create a context menu.
// Coordinates include any scrolled rows. Guest execution errors propagate.
func (m *Machine) PopupContextAt(h, x, y int) error {
    h, point, hit, err := m.popupPoint(h, x, y)

    if err != nil || h == nullHandle {
        return err
    }

    m.post(event{h, wmButton2Down, point, hit})
    m.post(event{h, wmButton2Up, point, hit})

    //drain focus changes from a closing submenu before opening its replacement
    if err := m.Run(); err != nil {
        return err
    }

    if !m.popupTarget(h) {
        return nil
    }

    m.post(event{h, wmContextMenu, point, pmTrue})

    return m.Run()
}

// PopupMove delivers WM_MOUSEMOVE and leaves drawing and timer management
// to the focused guest window. A direct PS update does not require WM_PAINT.
func (m *Machine) PopupMove(h, x, y int) error {
    h, point, hit, err := m.popupPoint(h, x, y)

    if err != nil || h == nullHandle {
        return err
    }

    m.post(event{h, wmMouseMove, point, hit})

    return m.Run()
}

// PopupTimeout services a legacy popup callback only if the guest's
// original timer has expired. Modern hosts use the shared WakeDelay.
func (m *Machine) PopupTimeout(h, serial int) error {
    if h != m.popupWindow() {
        return nil
    }

    return m.timeout(h, serial)
}

// PopupClick lets the guest hit-test its own rows in popup-local coordinates.
func (m *Machine) PopupClick(x, y int) error {
    return m.PopupClickAt(m.popupWindow(), x, y)
}

// PopupClickAt routes a click to the visible menu level under the pointer.
func (m *Machine) PopupClickAt(h, x, y int) error {
    m.clientPress = clientPress{}

    if !m.popupTarget(h) {
        return nil
    }

    size := m.sizes[h]

    if x < 0 || y < 0 || x >= size[0] || y >= size[1] {
        return m.DismissPopup()
    }

    h, point, hit, err := m.popupPoint(h, x, y)

    if err != nil || h == nullHandle {
        return err
    }

    return m.clickWindow(h, point, hit, noModifiers)
}

// rememberPopupFocus keeps the original focus through transfers between
// nested popup windows. A normal focus change ends the chain.
func (m *Machine) rememberPopupFocus(previous, oldPopup int) {
    if m.popupWindow() == nullHandle {
        m.popupFocus = nullHandle
    } else if oldPopup == nullHandle {
        m.popupFocus = previous
    }
}

// DismissPopup returns focus to the control that preceded the root popup.
// A hidden, disabled or destroyed target falls back to the client. The guest
// handles WM_FOCUSCHANGE and releases its own transient window.
func (m *Machine) DismissPopup() error {
    if m.popupWindow() == nullHandle {
        return nil
    }

    target := m.popupFocus

    if !m.liveWindow(target) || m.windowDisabled(target) || m.winIsWindowVisible(params{target}) == pmFalse {
        target = m.clientHWND
    }

    m.inputFocus = target

    return m.Run()
}

// PopupKey delivers a virtual key to the current guest popup. The guest
// decides whether Escape closes a window or returns to a previous level.
func (m *Machine) PopupKey(vk int) error {
    if m.popupWindow() == nullHandle {
        return nil
    }

    return m.Key(noCharacter, vk, noModifiers)
}
