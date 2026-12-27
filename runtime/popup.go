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
    return m.desktopChild(m.focus)
}

// desktopChild returns h only for a live, drawable PM desktop child.
func (m *Machine) desktopChild(h int) int {
    s := m.sizes[h]

    if h == m.frameHWND ||
        m.parents[h] != 1 ||
        m.destroying[h] ||
        m.procs[h] == 0 ||
        s[0] < 1 ||
        s[0] > maxSurfaceAxis ||
        s[1] < 1 ||
        s[1] > maxSurfaceAxis {
        return 0
    }

    return h
}

// popupView projects the original window's GPI output.
func (m *Machine) popupView() *PopupView {
    h := m.popupWindow()

    if h == 0 {
        return nil
    }

    v := m.popupLayer(h)

    var parents []int

    for other, proc := range m.procs {
        if other < h &&
            proc == m.procs[h] &&
            m.desktopChild(other) != 0 &&
            len(m.marks[other]) > 0 {
            parents = append(parents, other)
        }
    }

    sort.Ints(parents)

    for _, p := range parents[max(0, len(parents) - 8):] {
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

    if m.popupWindow() != 0 {
        return m.PopupKey(vkEsc)
    }

    bar := m.children[pair{m.frameHWND, toolbarID}]
    h := m.children[pair{bar, 100}]

    if h == 0 {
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

// popupTarget accepts the focused popup and its visible ancestors so PMApp
// can switch cascades without forcing the user to dismiss a submenu first.
func (m *Machine) popupTarget(h int) bool {
    active := m.popupWindow()

    if active == 0 || h == 0 || h > active {
        return false
    }

    return h == active ||
        m.desktopChild(h) != 0 && m.procs[h] == m.procs[active] && len(m.marks[h]) > 0
}

// PopupMove lets PMApp highlight a row and start or cancel its own timer.
func (m *Machine) PopupMove(h, x, y int) error {
    if !m.popupTarget(h) ||
        x < 0 ||
        y < 0 ||
        x >= m.sizes[h][0] ||
        y >= m.sizes[h][1] {
        return nil
    }

    before := m.paintSerial

    origin := m.origin(h)
    localY := m.sizes[h][1] - 1 - y
    m.pointer = pair{origin[0] + x, origin[1] + localY}

    m.post(event{h, wmMouseMove, x | localY << wordBits})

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

    if m.popupWindow() != 0 {
        return m.PopupKey(vkEsc)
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
        return m.PopupKey(vkEsc)
    }

    return m.press(h, x, m.sizes[h][1] - 1 - y)
}

// PopupKey forwards an OS/2 virtual key. Repaint a still-open window to
// replace partial highlighting without accumulating old text or icon planes.
func (m *Machine) PopupKey(vk int) error {
    h := m.popupWindow()

    if h == 0 {
        return nil
    }

    // On dismissal return focus to the entry. PMApp frees its window
    // history on WM_FOCUSCHANGE. A bare VK_ESC only hides it and leaves
    // the combo button pressed.
    if vk == vkEsc {
        entry, _ := m.browserWindows()

        m.post(event{h, wmFocusChange, entry, 0})
    } else {
        m.post(event{h, wmChar, kcVirtualKey, (vk & wordMask) << wordBits})
    }

    if err := m.Run(); err != nil {
        return err
    }

    if m.popupWindow() == h {
        m.post(event{h, paint})

        return m.Run()
    }

    return nil
}
