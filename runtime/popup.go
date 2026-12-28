package pm

import "sort"

// maxPopupParents bounds retained menu layers in deeply nested guest cascades.
const maxPopupParents = 8

// popupTimer is the latest timer requested by a PM popup or hover target.
// The serial invalidates host callbacks when a row is left or the timer restarts.
type popupTimer struct {
    id     int // Guest timer ID.
    delay  int // Dwell time in milliseconds.
    serial int // Identifies the current request across restarts.
}

// PopupView describes a guest-owned, focused desktop child. Its origin is
// relative to the client surface and may overlap the bottom of the toolbar.
type PopupView struct {
    ControlBox
    Handle  int
    Delay   int          // Hover delay in milliseconds.
    Serial  int          // Echo this value when firing a popup timer.
    Parents []*PopupView // Other visible levels of this guest menu, back to front.
    Marks   []Mark
    Runs    []TextRun
    Icons   []IconRun
}

// popupWindow identifies a transient window reparented from HWND_OBJECT
// to HWND_DESKTOP. The main frame is always rendered by the host.
func (m *Machine) popupWindow() int {
    if m.modal != nil && m.modal.frame == m.focus {
        return nullHandle
    }

    return m.desktopChild(m.focus)
}

// desktopChild returns h only for a live, drawable PM desktop child.
func (m *Machine) desktopChild(h int) int {
    s := m.sizes[h]

    if h == m.frameHWND ||
        m.parents[h] != hwndDesktop ||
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

// popupView projects the original window's GPI output.
func (m *Machine) popupView() *PopupView {
    h := m.popupWindow()

    if h == nullHandle {
        return nil
    }

    v := m.popupLayer(h)

    var parents []int

    for other := range m.procs {
        if m.popupAncestor(other, h) {
            parents = append(parents, other)
        }
    }

    sort.Ints(parents)

    for _, p := range parents[max(0, len(parents) - maxPopupParents):] {
        v.Parents = append(v.Parents, m.popupLayer(p))
    }

    return v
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
    v.Delay, v.Serial = m.popupTimers[h].delay, m.popupTimers[h].serial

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

// Bookmarks clicks the guest-drawn address caption.
func (m *Machine) Bookmarks() error {
    if !m.InBrowser() {
        return nil
    }

    if m.popupWindow() != nullHandle {
        return m.DismissPopup()
    }

    bar := m.children[pair{m.frameHWND, toolbarID}]
    h := m.children[pair{bar, addressCaptionID}]

    if h == nullHandle {
        return nil
    }

    return m.press(h, m.sizes[h][0] / 2, m.sizes[h][1] / 2)
}

// ButtonMenu forwards WM_CONTEXTMENU to a live, enabled toolbar button.
func (m *Machine) ButtonMenu(handle int) error {
    for _, b := range m.Buttons {
        if b.Handle == handle && !m.Disabled[handle] {
            m.post(event{handle, wmContextMenu, b.W / 2 | (b.H / 2) << wordBits})

            return m.Run()
        }
    }

    return nil
}

// popupAncestor recognizes an older, visible level of the same guest menu.
// The host paints and routes input to the same set of desktop children.
func (m *Machine) popupAncestor(h, active int) bool {
    return h < active &&
        m.procs[h] == m.procs[active] &&
        m.desktopChild(h) != nullHandle &&
        len(m.marks[h]) > 0
}

// popupTarget accepts the focused popup and visible ancestors so the guest
// can switch cascades without forcing the user to dismiss a submenu first.
func (m *Machine) popupTarget(h int) bool {
    active := m.popupWindow()

    return active != nullHandle &&
        h != nullHandle &&
        (h == active || m.popupAncestor(h, active))
}

// popupPoint maps a top-left host position into bottom-up popup coordinates
// and updates the desktop pointer for WinQueryPointerPos. Reject stale input
// before changing pointer state.
func (m *Machine) popupPoint(h, x, y int) (int, bool) {
    size := m.sizes[h]

    if !m.popupTarget(h) || x < 0 || y < 0 || x >= size[0] || y >= size[1] {
        return 0, false
    }

    origin := m.origin(h)
    localY := size[1] - 1 - y
    m.pointer = pair{origin[0] + x, origin[1] + localY}

    return x | localY << wordBits, true
}

// PopupContextAt delivers a secondary click to the guest popup under the
// pointer. The window procedure decides whether to create a context menu.
// Coordinates include any scrolled rows. Guest execution errors propagate.
func (m *Machine) PopupContextAt(h, x, y int) error {
    point, ok := m.popupPoint(h, x, y)

    if !ok {
        return nil
    }

    m.post(event{h, wmButton2Down, point})
    m.post(event{h, wmButton2Up, point})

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

// PopupMove lets PMApp highlight a row and start or cancel its own timer.
func (m *Machine) PopupMove(h, x, y int) error {
    point, ok := m.popupPoint(h, x, y)

    if !ok {
        return nil
    }

    before := m.paintSerial

    m.post(event{h, wmMouseMove, point})

    if err := m.Run(); err != nil {
        return err
    }

    if m.paintSerial != before && m.popupWindow() == h {
        m.post(event{h, paint})

        return m.Run()
    }

    return nil
}

// PopupTimeout delivers a single WM_TIMER only while the same menu is active.
func (m *Machine) PopupTimeout(h, serial int) error {
    t, ok := m.popupTimers[h]

    if !ok || h != m.popupWindow() || serial != t.serial {
        return nil
    }

    delete(m.popupTimers, h)
    m.post(event{h, wmTimer, t.id})

    return m.Run()
}

// ToggleHistory sends a click to the visible arrow area of the PMApp
// combo. The EXE constructs, populates and activates its own popup window.
func (m *Machine) ToggleHistory() error {
    if !m.InBrowser() {
        return nil
    }

    if m.popupWindow() != nullHandle {
        return m.DismissPopup()
    }

    entry, _ := m.browserWindows()
    combo := m.parents[entry]
    s := m.sizes[combo]
    start := m.origins[entry][0] + m.sizes[entry][0]

    return m.press(combo, (s[0] + start) / 2, s[1] / 2)
}

// press delivers a full left-button sequence at local PM coordinates.
func (m *Machine) press(h, x, y int) error {
    point := x & wordMask | (y & wordMask) << wordBits

    m.post(event{h, wmButton1Down, point})
    m.post(event{h, wmButton1Up, point})

    return m.Run()
}

// PopupClick lets the guest hit-test its own rows in popup-local coordinates.
func (m *Machine) PopupClick(x, y int) error {
    return m.PopupClickAt(m.popupWindow(), x, y)
}

// PopupClickAt routes a click to the visible menu level under the pointer.
func (m *Machine) PopupClickAt(h, x, y int) error {
    if !m.popupTarget(h) {
        return nil
    }

    if x < 0 || x >= m.sizes[h][0] || y < 0 || y >= m.sizes[h][1] {
        return m.DismissPopup()
    }

    return m.press(h, x, m.sizes[h][1] - 1 - y)
}

// DismissPopup moves focus back to the entry field after an outside click
// or navigation. WM_FOCUSCHANGE releases the guest's combo button. Restoring
// focus also lets the same popup receive a fresh paint when it reopens.
func (m *Machine) DismissPopup() error {
    if m.popupWindow() == nullHandle {
        return nil
    }

    entry, _ := m.browserWindows()

    m.winFocusChange(params{hwndDesktop, entry})

    return m.Run()
}

// PopupKey forwards a virtual key to the focused menu. A nested window
// receives Escape itself so the guest can return focus to its parent.
func (m *Machine) PopupKey(vk int) error {
    h := m.popupWindow()

    if h == nullHandle {
        return nil
    }

    if vk == vkEsc {
        nested := false

        for other := range m.procs {
            if m.popupAncestor(other, h) {
                nested = true

                break
            }
        }

        if !nested {
            return m.DismissPopup()
        }
    }

    m.post(event{h, wmChar, kcVirtualKey, (vk & wordMask) << wordBits})

    if err := m.Run(); err != nil {
        return err
    }

    if m.popupWindow() == h {
        m.post(event{h, paint})

        return m.Run()
    }

    return nil
}
