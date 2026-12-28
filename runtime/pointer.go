package pm

import "image"

// browserPoint resolves a host point to its PM window and bottom-left
// coordinates. Keep WinQueryPointerPos synchronized with the same event.
func (m *Machine) browserPoint(x, y int) (int, int) {
    _, body := m.browserWindows()
    h := body
    ox, oy := m.origins[m.clientHWND][0], m.sizes[m.clientHWND][1]

    if y >= oy {
        h = m.children[pair{m.frameHWND, statusID}]
    } else if y < 0 {
        bar := m.children[pair{m.frameHWND, toolbarID}]
        h = m.children[pair{bar, 100}]

        if x < m.origins[h][0] || x >= m.origins[h][0] + m.sizes[h][0] {
            h = bar
        }
    } else if x < ox {
        panel, _, tree := m.treeWindows()
        h = tree

        if x >= m.sizes[tree][0] {
            h = panel
        }
    } else if x < ox + m.origins[body][0] || y < oy - m.sizes[body][1] - m.origins[body][1] {
        h = m.clientHWND
    }

    if h == 0 {
        return 0, 0
    }

    clientPos := m.origin(m.clientHWND)
    pos := m.origin(h)
    m.pointer = pair{clientPos[0] - ox + x, clientPos[1] + oy - 1 - y}
    localX, localY := m.pointer[0] - pos[0], m.pointer[1] - pos[1]

    if localX < 0 || localY < 0 || localX >= m.sizes[h][0] || localY >= m.sizes[h][1] {
        return 0, 0
    }

    return h, localX | localY << wordBits
}

// treeTip finds a non-activating, timer-driven desktop child anchored
// in the tree. File Browser creates this window only for clipped labels.
func (m *Machine) treeTip() int {
    _, _, tree := m.treeWindows()

    if tree == 0 {
        return 0
    }

    origin, size := m.origin(tree), m.sizes[tree]
    tip := 0

    for h := range m.popupTimers {
        if h <= tip || h == m.focus || m.desktopChild(h) == 0 {
            continue
        }

        pos := m.origin(h)

        if pos[0] >= origin[0] && pos[0] < origin[0] + size[0] &&
            pos[1] >= origin[1] && pos[1] < origin[1] + size[1] {
            tip = h
        }
    }

    return tip
}

// TracksImagePointer reports whether an owner-drawn bitmap child accepts
// pointer motion. Dialogs and text editors retain their own input behavior.
func (m *Machine) TracksImagePointer() bool {
    return m.Drawing != nil &&
        m.bandTarget != 0 &&
        m.owners[m.bandTarget] != 0 &&
        m.modal == nil &&
        !m.hasCaret &&
        !m.windows.inputDisabled &&
        m.usesCanvas()
}

// moveImagePointer delivers WM_MOUSEMOVE relative to the visible bitmap.
// WinQueryPointerPos must report the same point in desktop coordinates.
// The hosts can apply a cursor change without uploading the image again.
func (m *Machine) moveImagePointer(x, y int) (bool, error) {
    m.pointerShape = 0
    m.hotWindow = 0

    client := m.clientHWND
    origin := m.origin(client)
    point := image.Pt(x, m.sizes[client][1] - 1 - y)
    m.pointer = pair{point.X + origin[0], point.Y + origin[1]}

    if m.windowAt(client, point, true) != m.bandTarget {
        return false, nil
    }

    target := m.bandTarget
    child := m.origin(target)
    dx, dy := m.pointer[0] - child[0], m.pointer[1] - child[1]
    before := m.paintSerial
    m.hotWindow = target

    m.post(event{target, wmMouseMove, dx & wordMask | (dy & wordMask) << wordBits})

    if err := m.Run(); err != nil {
        return false, err
    }

    return m.paintSerial != before || m.clientHWND != client || m.Busy() || m.Stopped(), nil
}

// controlPointer lets the control owner choose an HPOINTER in response
// to WM_CONTROLPOINTER. An explicit WinSetPointer takes precedence.
func (m *Machine) controlPointer(h int) {
    if h == 0 || h != m.hotWindow || h != m.bandTarget ||
        m.capture != 0 || m.pointerShape != 0 {
        return
    }

    owner := m.owners[h]

    if owner == 0 || owner == h || m.destroying[owner] {
        return
    }

    id := m.winQueryWindowUShort(params{h, qwsID})
    pointer := m.send(owner, wmControlPointer, id, systemPointerBase + sptrArrow)

    if m.pointerShape == 0 {
        m.pointerShape = pointer
    }
}

// TracksClientPointer includes program-built frames whose children supply
// their own splitter and resize pointers.
func (m *Machine) TracksClientPointer() bool {
    return m.TracksImagePointer() || m.documentPane() != nullHandle ||
        m.modal != nil && m.modal.frame != nullHandle
}

// MovePointer delivers pointer motion to the guest's own hit tester.
// A stationary hot item needs neither a new paint nor a new host snapshot.
func (m *Machine) MovePointer(x, y int) (bool, error) {
    if m.windows.inputDisabled {
        return false, nil
    }

    if m.windows.tracking != nil {
        return true, m.DragTo(x, y, false)
    }

    if m.Context != nil || m.dragTarget != 0 {
        return false, nil
    }

    if m.TracksImagePointer() {
        return m.moveImagePointer(x, y)
    }

    if m.documentPane() != nullHandle || m.modal != nil && m.modal.frame != nullHandle {
        return m.moveDialogPointer(x, y)
    }

    if !m.InBrowser() || m.popupWindow() != 0 || len(m.formItems()) != 0 {
        return false, nil
    }

    previous := m.ResizeCursor()
    m.pointerShape = 0
    tip := m.treeTip()
    h, pt := m.browserPoint(x, y)

    if tip != 0 {
        pos, size := m.origin(tip), m.sizes[tip]
        dx, dy := m.pointer[0] - pos[0], m.pointer[1] - pos[1]

        if dx >= 0 && dx < size[0] && dy >= 0 && dy < size[1] {
            return false, nil
        }

        //let the guest close its transparent tip before testing the new row
        m.post(event{tip, wmTimer, m.popupTimers[tip].id})
    }

    before := m.paintSerial

    old := m.hotWindow
    timer := m.popupTimers[old]

    if old != 0 && old != h && !m.destroying[old] {
        m.post(event{old, wmMouseMove, 0xffffffff})
    }

    m.hotWindow = h

    if h != 0 {
        m.post(event{h, wmMouseMove, pt})
    }

    if len(m.queue) == 0 {
        return previous != "", nil
    }

    if err := m.Run(); err != nil {
        return false, err
    }

    if before == m.paintSerial {
        return previous != m.ResizeCursor() || timer != m.popupTimers[h] || tip != m.treeTip(), nil
    }

    //direct WinGetPS draws can update the previous row and the status bar together
    for _, target := range []int{old, h, m.children[pair{m.frameHWND, statusID}]} {
        if target != 0 && !m.destroying[target] {
            m.post(event{target, paint})
        }
    }

    return true, m.Run()
}

// ResizeCursor maps PM move and resize pointers and PMApp's toolbar
// sizing resource to a host cursor. Other pointers keep normal hit testing.
func (p *Presentation) ResizeCursor() string {
    switch p.pointerShape {
        case systemPointerBase + sptrMove:
            return "move"

        case systemPointerBase + sptrSizeNWSE:
            return "nwse-resize"

        case systemPointerBase + sptrSizeNESW:
            return "nesw-resize"

        case systemPointerBase + sptrSizeWE:
            return "ew-resize"

        case systemPointerBase + sptrSizeNS:
            return "ns-resize"
    }

    if p.pointerShape &^ wordMask == resourcePointerBase && p.hotWindow != nullHandle {
        if p.hotWindow == p.children[pair{p.frameHWND, toolbarID}] ||
            p.modal != nil && p.hotWindow == p.children[pair{p.modal.frame, fidClient}] &&
                p.systemClasses[p.hotWindow] == wcStatic {
            return "ew-resize"
        }
    }

    return ""
}

// BeginDrag starts a primary-button gesture in a PM child. Frame scrollbars
// receive the initial press immediately. Other clients wait for motion.
func (m *Machine) BeginDrag(x, y, modifiers int) error {
    if m.windows.inputDisabled {
        return nil
    }

    if m.popupWindow() != 0 || m.Context != nil || m.dragTarget != 0 {
        return nil
    }

    if hit, err := m.pressScroll(x, y, true); hit {
        return err
    }

    if m.documentPane() != nullHandle || m.modal != nil && m.modal.frame != nullHandle {
        h, point := m.dialogSurface(x, y)

        if h != nullHandle {
            m.hotWindow = h

            return m.pressTarget(h, point, modifiers)
        }

        return nil
    }

    if !m.InBrowser() {
        if !m.usesCanvas() || len(m.dialogItems) > 0 || m.hasCaret {
            return nil
        }

        size := m.sizes[m.clientHWND]

        if x < 0 || y < 0 || x >= size[0] || y >= size[1] {
            return nil
        }

        point := m.clientPoint(x, y)

        return m.pressTarget(m.clientHWND, point, modifiers)
    }

    h, point := m.browserPoint(x, y)
    panel, _, _ := m.treeWindows()
    bar := m.children[pair{m.frameHWND, toolbarID}]
    _, body := m.browserWindows()

    if h == 0 || h != panel && h != bar && h != body {
        return nil
    }

    if h == body && !m.allowFilePress(m.Browser(), body, x, y, modifiers) {
        return nil
    }

    m.hotWindow = h

    return m.pressTarget(h, point, modifiers)
}

// clientPoint packs signed client coordinates and keeps the desktop pointer
// relative to the same origin as the initial dialog press.
func (m *Machine) clientPoint(x, y int) int {
    y = m.sizes[m.clientHWND][1] - 1 - y
    m.pointer = pair{x, y}

    if m.documentPane() != nullHandle || m.modal != nil && m.modal.frame != nullHandle {
        origin := m.origin(m.clientHWND)

        m.pointer = pair{origin[0] + x, origin[1] + y}
    }

    return x & wordMask | (y & wordMask) << wordBits
}

// pressTarget starts a drag when the guest explicitly captures the mouse.
// A document client may delegate the gesture to its bitmap child.
func (m *Machine) pressTarget(h, point, modifiers int) error {
    m.dragModifiers = modifiers & keyModifiers

    m.post(event{h, wmButton1Down, point, (modifiers & keyModifiers) << wordBits})

    if err := m.Run(); err != nil {
        return err
    }

    if m.windows.tracking != nil {
        return nil
    }

    if m.capture == h || m.capture != 0 && m.isDescendant(m.capture, h) {
        m.dragTarget = m.capture
    } else {
        m.dragModifiers = noModifiers
    }

    return nil
}

// releaseKind distinguishes the host events that end a primary button gesture.
type releaseKind uint8

// releaseDrag ends a captured drag. The other release kinds require an
// accepted dialog press and preserve the original host action on resume.
const (
    releaseDrag releaseKind = iota
    releaseClick
    releaseDoubleClick
    releaseCancel
)

// pointerRelease identifies the original client and retains its logical
// coordinates and key flags while the guest finishes a synchronous callback.
type pointerRelease struct {
    frame, client int
    dialog        *modalDialog
    kind          releaseKind
    x, y          int
    modifiers     int
}

// deferRelease retains only the first release of an accepted gesture.
// Further presses are ignored until the guest reaches its next input wait.
func (m *Machine) deferRelease(kind releaseKind, x, y, modifiers int) {
    if m.pendingRelease != nil ||
        kind != releaseDrag && (!m.trackingButton || m.buttonTool != nullHandle) {
        return
    }

    m.pendingRelease = &pointerRelease{
        frame:     m.frameHWND,
        client:    m.clientHWND,
        dialog:    m.modal,
        kind:      kind,
        x:         x,
        y:         y,
        modifiers: modifiers,
    }
}

// finishRelease completes the original gesture after the CPU resumes and
// returns any guest input error. Stale releases return nil so a discarded
// press cannot turn into a direct click on a new control.
func (m *Machine) finishRelease(release *pointerRelease) error {
    if m.Stopped() || release.frame != m.frameHWND ||
        release.client != m.clientHWND || release.dialog != m.modal {
        return nil
    }

    if release.kind == releaseDrag {
        return m.DragTo(release.x, release.y, true)
    }

    if !m.trackingButton || m.buttonTool != nullHandle {
        return nil
    }

    switch release.kind {
        case releaseDoubleClick:
            return m.DoubleClick(release.x, release.y, release.modifiers)

        case releaseCancel:
            _, err := m.PressControl(release.x, release.y, noModifiers)

            return err

        default:
            return m.ClickWithModifiers(release.x, release.y, release.modifiers)
    }
}

// DragTo sends captured motion and optionally releases the primary button.
// Captured coordinates remain relative to the child outside its bounds.
// After release the image can choose a pointer for the new position.
// A busy guest can miss motion, but its release must survive the next resume.
func (m *Machine) DragTo(x, y int, finish bool) error {
    if m.Busy() {
        if finish && (m.dragTarget != 0 || m.thumbDrag != nil || m.windows.tracking != nil) {
            m.deferRelease(releaseDrag, x, y, noModifiers)
        }

        return nil
    }

    if m.thumbDrag != nil {
        return m.dragScroll(x, y, finish)
    }

    if track := m.windows.tracking; track != nil {
        if m.InBrowser() {
            m.browserPoint(x, y)
        } else {
            m.clientPoint(x, y)
        }

        track.update(image.Pt(m.pointer[0], m.pointer[1]))

        track.done = finish

        return m.Run()
    }

    h := m.dragTarget

    if h == 0 || m.capture != h || m.destroying[h] {
        m.dragTarget = 0
        m.dragModifiers = noModifiers
        m.dragBorder = nil

        return nil
    }

    if !m.InBrowser() {
        point := m.clientPoint(x, y)

        if h != m.clientHWND {
            origin, child := m.origin(m.clientHWND), m.origin(h)
            dx := x + origin[0] - child[0]
            dy := m.sizes[m.clientHWND][1] - 1 - y + origin[1] - child[1]
            point = dx & wordMask | (dy & wordMask) << wordBits
        }

        flags := m.dragModifiers << wordBits

        m.post(event{h, wmMouseMove, point, flags})

        if finish {
            m.dragTarget = 0

            m.post(event{h, wmButton1Up, point, flags})

            defer func() {
                m.dragModifiers = noModifiers
            }()
        }

        if err := m.Run(); err != nil {
            return err
        }

        if finish && !m.Stopped() && !m.Busy() && m.TracksImagePointer() {
            _, err := m.MovePointer(x, y)

            return err
        }

        return nil
    }

    m.browserPoint(x, y)

    pos := m.origin(h)
    dx, dy := m.pointer[0] - pos[0], m.pointer[1] - pos[1]
    point := dx & wordMask | (dy & wordMask) << wordBits

    m.post(event{h, wmMouseMove, point})

    if finish {
        //some controls update the selection from the previous move on release
        m.post(event{h, wmMouseMove, point})

        m.post(event{h, wmButton1Up, point})
    }

    if err := m.Run(); err != nil {
        return err
    }

    if !m.InBrowser() || m.stopped {
        return nil
    }

    _, body := m.browserWindows()

    if h == body {
        m.repaintClient()
        m.post(event{body, paint})
    }

    if finish {
        m.dragTarget = 0
        m.pointerShape = 0
        m.dragModifiers = noModifiers
        m.dragBorder = nil
    }

    if len(m.queue) == 0 {
        return nil
    }

    return m.Run()
}

// PointerTimeout delivers one tick to the current hover target. Renew the
// serial only if the guest neither stopped nor replaced its timer.
func (m *Machine) PointerTimeout(h, serial int) error {
    timer, ok := m.popupTimers[h]

    if !ok || h != m.hotWindow || serial != timer.serial ||
        m.destroying[h] || m.popupWindow() != 0 || m.Context != nil {
        return nil
    }

    m.post(event{h, wmTimer, timer.id})

    if err := m.Run(); err != nil {
        return err
    }

    if m.popupTimers[h] == timer {
        m.timerSerial++

        timer.serial = m.timerSerial
        m.popupTimers[h] = timer
    }

    if !m.destroying[h] {
        m.post(event{h, paint})
    }

    return m.Run()
}
