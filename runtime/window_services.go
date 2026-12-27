package pm

import (
    "image"
    "slices"

    "golang.org/x/text/collate"
)

// windowState keeps the window manager's private settings and input state.
// All positions and rectangles use bottom-left PM coordinates.
type windowState struct {
    parameters    map[pair][]byte
    colors        map[int]int
    minimized     map[int]pair
    visibility    map[int]bool // Nil unless WinLockVisRegions holds a snapshot.
    lockDepth     int
    inputDisabled bool
    scan          int
    keyModifiers  int
    tracking      *rectangleTrack
    collation     *collate.Collator
    country       int
}

// releaseWindowState drops shell references and local parameters when a
// window is destroyed. Clipboard data can survive its original owner.
func (m *Machine) releaseWindowState(hwnd int) {
    if m.clipboard.owner == hwnd {
        m.clipboard.owner = 0
    }

    //a window can be destroyed from inside its paint procedure
    for m.endPaintClip(hwnd) {
    }

    delete(m.windows.minimized, hwnd)
    delete(m.windows.visibility, hwnd)

    for key := range m.windows.parameters {
        if key[0] == hwnd {
            delete(m.windows.parameters, key)
        }
    }
}

// windowParent supplies the standard relationships of synthetic frame and
// client handles when no WinCreateWindow call supplied them explicitly.
func (p *Presentation) windowParent(hwnd int) int {
    if parent := p.parents[hwnd]; parent != 0 {
        return parent
    }

    switch hwnd {
        case p.frameHWND:
            return 1

        case p.clientHWND:
            return p.frameHWND
    }

    return 0
}

// windowChildren returns a stable, creation-ordered snapshot for dispatch
// even when a callback creates, destroys or reparents another window.
func (p *Presentation) windowChildren(parent int) []int {
    var handles []int

    for h, owner := range p.parents {
        if owner == parent && h != parent && !p.destroying[h] {
            handles = append(handles, h)
        }
    }

    for _, h := range []int{p.frameHWND, p.clientHWND} {
        if h != 0 && h != parent && p.parents[h] == 0 &&
            p.windowParent(h) == parent && !p.destroying[h] {
            handles = append(handles, h)
        }
    }

    slices.Sort(handles)

    return handles
}

// windowRect returns the window's extent in its parent's coordinate space.
func (p *Presentation) windowRect(h int) image.Rectangle {
    if h == 1 {
        return image.Rect(0, 0, systemValue(svCxScreen), systemValue(svCyScreen))
    }

    origin, size := p.origins[h], p.sizes[h]

    if size[0] <= 0 || size[1] <= 0 {
        return image.Rectangle{}
    }

    return image.Rect(origin[0], origin[1], origin[0] + size[0], origin[1] + size[1])
}

// windowShown checks the visible style and clips against every ancestor.
// A later sibling that completely covers the exposed area hides the window.
func (p *Presentation) windowShown(h int) bool {
    if h == 1 {
        return true
    }

    area := p.windowRect(h)

    for depth := 0; depth < 64 && h > 2; depth++ {
        owner := p.windowParent(h)

        if p.destroying[h] || p.hiddenWindow(h) || area.Empty() || owner == 0 {
            return false
        }

        for sibling, parent := range p.parents {
            if parent == owner && sibling > h && !p.destroying[sibling] &&
                !p.hiddenWindow(sibling) && area.In(p.windowRect(sibling)) {
                return false
            }
        }

        bounds := p.windowRect(owner)
        area = area.Add(bounds.Min).Intersect(bounds)
        h = owner
    }

    return h == 1 && !area.Empty()
}

// hiddenWindow checks whether a guest explicitly cleared WS_VISIBLE.
func (p *Presentation) hiddenWindow(h int) bool {
    style, set := p.values[pair{h, qwlStyle}]

    return set && style & wsVisible == 0
}

// windowAt finds the topmost visible window containing a parent-relative
// point. Recursive searches translate the point at each child boundary.
func (p *Presentation) windowAt(parent int, point image.Point, descend bool) int {
    if !point.In(p.windowRect(parent).Sub(p.windowRect(parent).Min)) {
        return 0
    }

    for range 64 {
        children := p.windowChildren(parent)
        found := 0

        for i := len(children) - 1; i >= 0; i-- {
            candidate := children[i]
            rect := p.windowRect(candidate)

            if !p.hiddenWindow(candidate) && point.In(rect) {
                point = point.Sub(rect.Min)
                found = candidate

                break
            }
        }

        if found == 0 {
            return parent
        }

        if !descend {
            return found
        }

        parent = found
    }

    return 0
}

// broadcast dispatches to the guest descendants selected by BMSG flags.
// Queue broadcasts use the sole HMQ assigned to this PM presentation.
func (m *Machine) broadcast(p params) int {
    parent, flags := p[0], p[4]

    if parent == 0 {
        parent = 1
    }

    if flags &^ 15 != 0 || flags & 3 == 3 || m.pmAPI("WinIsWindow", params{0, parent}) == 0 {
        return 0
    }

    if flags & 2 != 0 {
        return m.windowAPI("WinPostQueueMsg", params{17, p[1], p[2], p[3]})
    }

    targets := m.windowChildren(parent)
    visited := map[int]bool{parent: true}

    for i := 0; i < len(targets); i++ {
        hwnd := targets[i]

        if visited[hwnd] || m.destroying[hwnd] {
            continue
        }

        visited[hwnd] = true

        if flags & 4 != 0 {
            targets = append(targets, m.windowChildren(hwnd)...)
        }

        if flags & 8 != 0 && hwnd != m.frameHWND && m.systemClasses[hwnd] != wcFrame {
            continue
        }

        if flags & 1 != 0 {
            m.sendToOwner(params{hwnd, p[1], p[2], p[3]})
        } else {
            if len(m.queue) >= 256 {
                return 0
            }

            m.post(event{hwnd, p[1], p[2], p[3]})
        }
    }

    return 1
}

// minimizedPosition chooses a free icon cell nearest to the requested point.
// The SWP includes both SWP_MOVE and SWP_SIZE in the documented field order.
func (m *Machine) minimizedPosition(p params) int {
    if p[1] == 0 || m.pmAPI("WinIsWindow", params{0, p[0]}) == 0 {
        return 0
    }

    width := systemValue(svCxIconTextWidth)
    height := systemValue(svCyIcon) + 20
    target := image.Point{}

    if p[2] != 0 {
        target = image.Pt(int(int32(m.word(p[2]))), int(int32(m.word(p[2] + 4))))
    }

    used := make(map[pair]bool)

    for h, pos := range m.windows.minimized {
        if h != p[0] {
            used[pos] = true
        }
    }

    best := pair{}
    distance := int64(-1)

    for y := 0; y + height <= systemValue(svCyScreen); y += height {
        for x := 0; x + width <= systemValue(svCxScreen); x += width {
            if used[pair{x, y}] {
                continue
            }

            dx := int64(x - max(0, target.X))
            dy := int64(y - max(0, target.Y))
            current := dx * dx + dy * dy

            if distance < 0 || current < distance {
                distance = current
                best = pair{x, y}
            }
        }
    }

    if distance < 0 {
        return 0
    }

    if m.windows.minimized == nil {
        m.windows.minimized = make(map[int]pair)
    }

    m.windows.minimized[p[0]] = best

    m.words(p[1], 3, height, width, best[1], best[0], 3, p[0], 0, 0)

    return 1
}

// lockVisibility snapshots visible windows for nested screen queries.
// Host windows and other guest machines remain independent.
func (p *Presentation) lockVisibility(lock bool) int {
    if !lock {
        if p.windows.lockDepth == 0 {
            return 0
        }

        p.windows.lockDepth--

        if p.windows.lockDepth == 0 {
            p.windows.visibility = nil
        }

        return 1
    }

    if p.windows.lockDepth == 0 {
        p.windows.visibility = make(map[int]bool)

        for handle := range p.sizes {
            p.windows.visibility[handle] = p.windowShown(handle)
        }

        p.windows.visibility[1] = true
    }

    p.windows.lockDepth++

    return 1
}

// TakeAlarm returns the last WinAlarm request since the previous host
// update, or -1 when none is pending. Repeated requests in one CPU slice
// produce one signal. The host controls sound availability and volume.
func (m *Machine) TakeAlarm() int {
    alarm := m.alarm
    m.alarm = 0

    return alarm - 1
}

// windowAPI handles desktop queries and messages within the active PM frame.
func (m *Machine) windowAPI(api string, p params) int {
    switch api {
        case "WinPostQueueMsg":
            if p[0] != 17 || len(m.queue) >= 256 {
                return 0
            }

            m.post(event{0, p[1], p[2], p[3]})

        case "WinBroadcastMsg":
            return m.broadcast(p)

        case "WinWindowFromPoint":
            if p[1] == 0 {
                return 0
            }

            point := image.Pt(int(int32(m.word(p[1]))), int(int32(m.word(p[1] + 4))))

            return m.windowAt(p[0], point, p[2] != 0)

        case "WinIsWindowShowing":
            if visibility := m.windows.visibility; visibility != nil {
                if !visibility[p[0]] {
                    return 0
                }
            } else if !m.windowShown(p[0]) {
                return 0
            }

        case "WinGetMinPosition":
            return m.minimizedPosition(p)

        case "WinFlashWindow":
            if m.pmAPI("WinIsWindow", params{0, p[0]}) == 0 {
                return 0
            }

            m.sendToOwner(params{p[0], wmFlashWindow, p[1], 0})

        case "WinLockVisRegions":
            if p[0] != 1 {
                return 0
            }

            return m.lockVisibility(p[1] != 0)

        case "WinEnablePhysInput":
            if p[0] != 1 {
                return 0
            }

            m.windows.inputDisabled = p[1] == 0

        case "WinGetPhysKeyState":
            return m.physicalKey(p[1])

        case "WinQueryPointer":
            if m.pointerShape != 0 {
                return m.pointerShape
            }

            return systemPointerBase + sptrArrow // SPTR_ARROW
    }

    return 1
}

// winPostQueueMsg posts a thread message only to the current PM queue.
func (m *Machine) winPostQueueMsg(p params) int {
    if p[0] != pmQueue || len(m.queue) >= maxQueuedMessages {
        return pmFalse
    }

    m.post(event{nullHandle, p[1], p[2], p[3]})

    return pmTrue
}

// winBroadcastMsg delivers a message to eligible windows in this process.
func (m *Machine) winBroadcastMsg(p params) int {
    return m.broadcast(p)
}

// winWindowFromPoint finds the window at a signed desktop point with optional child
// traversal.
func (m *Machine) winWindowFromPoint(p params) int {
    if p[1] == nullPointer {
        return nullHandle
    }

    point := image.Pt(int(int32(m.word(p[1]))), int(int32(m.word(p[1] + dwordBytes))))

    return m.windowAt(p[0], point, p[2] != pmFalse)
}

// winIsWindowShowing checks a locked visibility snapshot or the live window
// hierarchy.
func (m *Machine) winIsWindowShowing(p params) int {
    if visibility := m.windows.visibility; visibility != nil {
        if !visibility[p[0]] {
            return pmFalse
        }
    } else if !m.windowShown(p[0]) {
        return pmFalse
    }

    return pmTrue
}

// winGetMinPosition writes the minimized window position.
func (m *Machine) winGetMinPosition(p params) int {
    return m.minimizedPosition(p)
}

// winFlashWindow notifies the owner of a valid window that its flash state changed.
func (m *Machine) winFlashWindow(p params) int {
    if m.winIsWindow(params{nullHandle, p[0]}) == pmFalse {
        return pmFalse
    }

    m.sendToOwner(params{p[0], wmFlashWindow, p[1], 0})

    return pmTrue
}

// winLockVisRegions freezes or releases the desktop visibility snapshot.
func (m *Machine) winLockVisRegions(p params) int {
    if p[0] != hwndDesktop {
        return pmFalse
    }

    return m.lockVisibility(p[1] != pmFalse)
}

// winEnablePhysInput changes physical input delivery to the guest desktop.
func (m *Machine) winEnablePhysInput(p params) int {
    if p[0] != hwndDesktop {
        return pmFalse
    }

    m.windows.inputDisabled = p[1] == pmFalse

    return pmTrue
}

// winGetPhysKeyState returns the virtual state of the requested physical key.
func (m *Machine) winGetPhysKeyState(p params) int {
    return m.physicalKey(p[1])
}

// winQueryPointer returns the selected shape or the system arrow.
func (m *Machine) winQueryPointer(_ params) int {
    if m.pointerShape != nullHandle {
        return m.pointerShape
    }

    return systemPointerBase + sptrArrow // SPTR_ARROW
}
