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
    stacking      map[int]int  // Non-default sibling ranks assigned by SWP_ZORDER.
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
    for i := len(m.paintClips) - 1; i >= 0; i-- {
        if clip := m.paintClips[i]; clip.window == hwnd {
            m.endPaintClip(clip.space)
        }
    }

    for h, ps := range m.cachedSpaces {
        if ps.target == hwnd {
            m.freeCachedPS(h)
        }
    }

    m.closeWindowDC(hwnd)

    if m.clipboard.owner == hwnd {
        m.clipboard.owner = nullHandle
    }

    if m.clipboard.viewer == hwnd {
        m.clipboard.viewer = nullHandle
    }

    delete(m.windows.minimized, hwnd)
    delete(m.windows.stacking, hwnd)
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
            if p.desktopWindow != nullHandle {
                return nullHandle
            }

            return hwndDesktop

        case p.clientHWND:
            return p.frameHWND
    }

    return 0
}

// windowOrder returns a window's current back-to-front rank. Handles
// increase on creation. Only reordered siblings need explicit ranks.
func (p *Presentation) windowOrder(h int) int {
    if rank, found := p.windows.stacking[h]; found {
        return rank
    }

    return h
}

// rankWindows assigns each live sibling a distinct rank using the group's
// own HWNDs. Normalizing after a reparent prevents a moved handle from
// inheriting another sibling's position or colliding with its old rank.
func (p *Presentation) rankWindows(siblings []int) {
    ranks := slices.Clone(siblings)

    slices.Sort(ranks)

    for i, h := range siblings {
        if h == ranks[i] {
            delete(p.windows.stacking, h)

            continue
        }

        if p.windows.stacking == nil {
            p.windows.stacking = make(map[int]int)
        }

        p.windows.stacking[h] = ranks[i]
    }
}

// stackWindow places any child immediately behind the named sibling,
// or at a PM chain boundary. The last element is the frontmost HWND.
func (p *Presentation) stackWindow(h, behind int) {
    if h == behind || behind == nullHandle {
        return
    }

    siblings := p.windowChildren(p.windowParent(h))
    at := slices.Index(siblings, h)

    if at < 0 {
        return
    }

    siblings = slices.Delete(siblings, at, at + 1)

    switch behind {
        case hwndTop:
            at = len(siblings)

        case hwndBottom:
            at = 0

        default:
            at = slices.Index(siblings, behind)

            if at < 0 {
                return
            }
    }

    p.rankWindows(slices.Insert(siblings, at, h))
}

// windowChildren returns a stable, back-to-front snapshot for dispatch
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

    p.sortWindows(handles)

    return handles
}

// childChain starts at QW_TOP and follows QW_NEXT. PM enumeration,
// WS_GROUP boundaries and dialog queries all use this front-to-back order.
func (p *Presentation) childChain(parent int) []int {
    children := p.windowChildren(parent)

    slices.Reverse(children)

    return children
}

// sortWindows orders siblings from back to front for painting and hit testing.
func (p *Presentation) sortWindows(handles []int) {
    slices.SortFunc(handles, func(a, b int) int {
        return p.windowOrder(a) - p.windowOrder(b)
    })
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

// ancestorBounds includes the guest's frame strips and PM trim when
// clipping a child. A host can size the frame in client pels or already
// include some of the strips. Use their actual outer edge only once.
func (p *Presentation) ancestorBounds(h int, inner image.Rectangle) image.Rectangle {
    if h != p.frameHWND || inner.Empty() {
        return inner
    }

    client := p.clientHWND

    if p.attachedFrameClient() && !p.hiddenWindow(client) {
        bottom, height := p.origins[client][1], p.sizes[client][1]
        upper := p.ToolbarHeight()

        if bottom >= 0 && bottom <= maxSurfaceAxis && height > 0 && height <= maxSurfaceAxis &&
            (upper > 0 || p.statusHandle() != nullHandle) {
            inner.Max.Y = max(inner.Max.Y, inner.Min.Y + bottom + height + upper)
        }
    }

    border, header := p.frameTrim()
    inner.Min.X -= border[0]
    inner.Min.Y -= border[1]
    inner.Max.X += border[0]
    inner.Max.Y += border[1] + header

    return inner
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
            if parent == owner && p.windowOrder(sibling) > p.windowOrder(h) && !p.destroying[sibling] &&
                !p.hiddenWindow(sibling) && area.In(p.windowRect(sibling)) {
                return false
            }
        }

        bounds := p.windowRect(owner)
        area = area.Add(bounds.Min).Intersect(p.ancestorBounds(owner, bounds))
        h = owner
    }

    return h == 1 && !area.Empty()
}

// hiddenWindow checks whether a guest explicitly cleared WS_VISIBLE.
func (p *Presentation) hiddenWindow(h int) bool {
    style, set := p.values[pair{h, qwlStyle}]

    if parent := p.controls[p.parents[h]]; parent != nil && parent.frame != nil && parent.Style & wsMinimized != 0 {
        return true
    }

    return set && style & wsVisible == 0
}

// windowAt finds the topmost visible window containing a parent-relative
// point. Recursive searches translate the point at each child boundary.
func (p *Presentation) windowAt(parent int, point image.Point, descend bool) int {
    bounds := p.ancestorBounds(parent, p.clientRect(parent))

    //the supplied point is relative to the parent's lower left corner
    if point.X < 0 || point.Y < 0 || !point.In(bounds) {
        return nullHandle
    }

    return p.descendantAt(parent, point, descend)
}

// descendantAt hit-tests the visible child stack at a parent-local point.
// A host frame draws its toolbar and status outside the reported client
// size. Those frame siblings still participate in the same z-order search.
func (p *Presentation) descendantAt(parent int, point image.Point, descend bool) int {
    return p.visibleChild(parent, point, descend, nil)
}

// visibleChild walks back through the sibling stack at each level. An
// input hit test may remove transparent windows from this search without
// changing the purely geometric result of WinWindowFromPoint.
func (p *Presentation) visibleChild(parent int, point image.Point, descend bool, skip map[int]bool) int {
    for range maxWindowDepth {
        children := p.windowChildren(parent)
        found := 0

        for i := len(children) - 1; i >= 0; i-- {
            candidate := children[i]
            rect := p.windowRect(candidate)

            //the stored drop-down height includes the list even when it is closed
            if c := p.controls[candidate]; c != nil && c.Class == wcComboBox && !c.simpleCombo() &&
                point.Y < rect.Max.Y - p.comboHeight(candidate, rect.Dy()) {
                continue
            }

            if !skip[candidate] && !p.hiddenWindow(candidate) &&
                point.In(p.ancestorBounds(candidate, rect)) {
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

// inputPointer resolves one host sample and returns the guest's hit code or
// callback error. Only a subclass or a registered procedure needs the CPU.
func (m *Machine) inputPointer(parent int, point image.Point) (int, int, error) {
    if m.Busy() || m.stopped {
        return nullHandle, htNormal, nil
    }

    if window, hit, ready := m.walkPointer(parent, point, false); ready {
        return window, hit, nil
    }

    var window, hit int

    err := m.runWindowQuery(func() {
        window, hit = m.pointerDescendant(parent, point)
    })

    return window, hit, err
}

// runWindowQuery gives a synchronous window callback the same bounded
// CPU context as a regular PM message without dequeuing unrelated input.
func (m *Machine) runWindowQuery(query func()) error {
    m.pendingWindow = query

    err := m.runStep()
    m.pendingWindow = nil

    return err
}

// answerWindowQuery services one host request inside the active guest
// turn. Detach it first so a nested modal loop can process its own queries.
func (m *Machine) answerWindowQuery() bool {
    query := m.pendingWindow

    if query == nil {
        return false
    }

    m.pendingWindow = nil

    query()

    return true
}

// pointerDescendant resolves a physical pointer sample in parent coordinates.
// The caller has set the desktop pointer for the same sample. A transparent
// child lets the next sibling try the hit. Discard and error block the input.
// The hit code belongs in the low USHORT of the mouse message's second MPARAM.
func (m *Machine) pointerDescendant(parent int, point image.Point) (int, int) {
    window, hit, _ := m.walkPointer(parent, point, true)

    return window, hit
}

// walkPointer follows transparent siblings in stacking order. With guest
// calls disabled it stops before the first application procedure. The host
// can then enter the bounded message loop without sending a callback twice.
func (m *Machine) walkPointer(parent int, point image.Point, guest bool) (int, int, bool) {
    var skip map[int]bool

    //bound a callback that creates a new transparent sibling on every hit
    const implicitWindows = 2 // The frame and client can have implicit parents.

    limit := len(m.parents) + implicitWindows

    for range limit {
        h := m.visibleChild(parent, point, true, skip)

        if h == nullHandle || h == hwndDesktop || m.destroying[h] {
            break
        }

        class := m.classes[m.fields[h].class]
        static := m.systemClasses[h] == wcStatic
        hit := m.defaultHit(h)

        //compare the complete 32-bit result before packing the low USHORT
        if class.style & csHitTest != 0 || static {
            if !guest && m.procs[h] != nullPointer {
                return nullHandle, htNormal, false
            }

            current := m.Presentation
            hit = int(int32(m.send(h, wmHitTest, m.localPointer(h), unusedParam)))

            if m.Presentation != current || !m.liveWindow(h) || m.hiddenWindow(h) {
                break
            }
        }

        switch hit {
            case htError, htDiscard:
                return nullHandle, htNormal, true

            case htTransparent:
                if h == parent {
                    return nullHandle, htNormal, true
                }

                if skip == nil {
                    skip = make(map[int]bool)
                }

                skip[h] = true

            default:
                return h, hit & wordMask, true
        }
    }

    return nullHandle, htNormal, true
}

// broadcast dispatches to the guest descendants selected by BMSG flags.
// Queue broadcasts use the sole HMQ assigned to this PM presentation.
func (m *Machine) broadcast(p params) int {
    const (
        send        = 0x01         // BMSG_SEND.
        queue       = 0x02         // BMSG_POSTQUEUE.
        descendants = 0x04         // BMSG_DESCENDANTS.
        frames      = 0x08         // BMSG_FRAMEONLY.
        delivery    = send | queue // Mutually exclusive delivery modes.
        supported   = delivery | descendants | frames
    )

    parent, flags := p[0], p[4]

    if parent == nullHandle {
        parent = hwndDesktop
    }

    if flags &^ supported != 0 || flags & delivery == delivery ||
        m.winIsWindow(params{nullHandle, parent}) == pmFalse {
        return pmFalse
    }

    if flags & queue != 0 {
        return m.winPostQueueMsg(params{hmqCurrent, p[1], p[2], p[3]})
    }

    targets := m.windowChildren(parent)
    visited := map[int]bool{parent: true}

    for i := 0; i < len(targets); i++ {
        hwnd := targets[i]

        if visited[hwnd] || m.destroying[hwnd] {
            continue
        }

        visited[hwnd] = true

        if flags & descendants != 0 {
            targets = append(targets, m.windowChildren(hwnd)...)
        }

        if flags & frames != 0 && hwnd != m.frameHWND && m.systemClasses[hwnd] != wcFrame {
            continue
        }

        if flags & send != 0 {
            m.sendToOwner(params{hwnd, p[1], p[2], p[3]})
        } else {
            if len(m.queue) >= maxQueuedMessages {
                return pmFalse
            }

            m.post(event{hwnd, p[1], p[2], p[3]})
        }
    }

    return pmTrue
}

// minimizedPosition writes the WinGetMinPosition SWP in PM field order.
func (m *Machine) minimizedPosition(p params) int {
    if p[1] == nullPointer || m.winIsWindow(params{nullHandle, p[0]}) == pmFalse {
        return pmFalse
    }

    target := image.Point{}

    if p[2] != nullPointer {
        target = image.Pt(int(int32(m.word(p[2]))), int(int32(m.word(p[2] + dwordBytes))))
    }

    pos, size := m.iconPlacement(p[0], target)

    if size == (pair{}) {
        return pmFalse
    }

    m.words(p[1], swpMove | swpSize, size[1], size[0], pos[1], pos[0], hwndTop, p[0], 0, 0)

    return pmTrue
}

// iconPlacement reserves the nearest free icon cell in the owning desktop
// or child workspace. Both SWP_MINIMIZE and WinGetMinPosition use this grid.
func (m *Machine) iconPlacement(handle int, target image.Point) (pair, pair) {
    const noCell = -1 // No available slot has been examined yet.

    width := systemValue(svCxIconTextWidth)
    height := systemValue(svCyIcon) + systemValue(svCyTitleBar) + 2 * systemValue(svCyBorder)
    limit := pair{systemValue(svCxScreen), systemValue(svCyScreen)}
    parent := hwndDesktop
    view := m.messageFrame(handle)

    if view.childFrame(handle) != nil {
        parent = view.parents[handle]
        area := view.sizes[parent]
        limit = pair{max(width, min(maxSurfaceAxis, area[0])), max(height, min(maxSurfaceAxis, area[1]))}
    }

    used := make(map[pair]bool)

    for h, pos := range m.windows.minimized {
        workspace := hwndDesktop
        owner := m.messageFrame(h)

        if owner.childFrame(h) != nil {
            workspace = owner.parents[h]
        }

        if h != handle && workspace == parent {
            used[pos] = true
        }
    }

    best := pair{}
    distance := int64(noCell)

    for y := 0; y + height <= limit[1]; y += height {
        for x := 0; x + width <= limit[0]; x += width {
            if used[pair{x, y}] {
                continue
            }

            dx := int64(x - max(0, target.X))
            dy := int64(y - max(0, target.Y))
            current := dx * dx + dy * dy

            if distance == noCell || current < distance {
                distance = current
                best = pair{x, y}
            }
        }
    }

    if distance == noCell {
        return pair{}, pair{}
    }

    if m.windows.minimized == nil {
        m.windows.minimized = make(map[int]pair)
    }

    m.windows.minimized[handle] = best

    return best, pair{width, height}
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

// winPostQueueMsg targets one live HMQ without requiring a window.
func (m *Machine) winPostQueueMsg(p params) int {
    handle, _ := m.resolveQueue(p[0])

    if handle == nullHandle || len(m.queue) >= maxQueuedMessages {
        return pmFalse
    }

    m.enqueueFor(event{nullHandle, p[1], p[2], p[3]}, m.pointer, handle)

    return pmTrue
}

// winBroadcastMsg delivers a message to eligible windows in this process.
func (m *Machine) winBroadcastMsg(p params) int {
    return m.broadcast(p)
}

// winWindowFromPoint tests a signed point relative to hwndParent. When
// hwndParent is HWND_DESKTOP the point is already in screen coordinates.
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
