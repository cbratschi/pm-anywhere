package pm

import "image"

// framePointer maps a position in the combined surface to the deepest
// visible PM child, including the toolbar above FID_CLIENT and status
// strip below. It keeps the guest's WM_HITTEST result with the local point.
// A failing hit test returns its callback error before delivering input.
func (m *Machine) framePointer(x, y int) (int, int, int, error) {
    client := m.clientHWND
    frame := m.frameHWND
    height := m.sizes[client][1]
    point := image.Pt(x, m.origins[client][1] + height - 1 - y)
    origin := m.origin(frame)

    m.pointer = pair{origin[0] + point.X, origin[1] + point.Y}
    target, hit, err := m.surfaceHit(frame, point)

    if err != nil || target == nullHandle || target == frame {
        return nullHandle, unusedParam, htNormal, err
    }

    return target, m.localPointer(target), hit, nil
}

// localPointer packs signed PM coordinates relative to a selected target.
// Captured motion may arrive beyond that window's bounds.
func (m *Machine) localPointer(target int) int {
    return m.localPoint(target, m.pointer)
}

// localPoint translates a saved desktop position to the current child
// origin without moving the pointer visible to WinQueryPointerPos.
func (m *Machine) localPoint(target int, at pair) int {
    origin := m.origin(target)
    x := at[0] - origin[0]
    y := at[1] - origin[1]

    return x & wordMask | (y & wordMask) << wordBits
}

// reactivatePointer posts PM's capture-release motion in desktop order.
// The old window may have been destroyed or detached by this callback.
// The receiver gets its own local coordinates and the original QMSG point.
func (m *Machine) reactivatePointer(previous int) {
    if m.stopped || m.windows.inputDisabled || !m.liveWindow(previous) || !m.windowShown(previous) {
        return
    }

    m.hotWindow = nullHandle
    m.pointerShape = nullHandle

    m.refreshPointer()
}

// refreshPointer posts PM's stationary WM_MOUSEMOVE after WinSetFocus or
// the end of mouse capture. An active capture keeps its signed local point.
func (m *Machine) refreshPointer() {
    if m.stopped || m.windows.inputDisabled {
        return
    }

    point := image.Pt(m.pointer[0], m.pointer[1])

    if !point.In(m.windowRect(hwndDesktop)) {
        return
    }

    target, hit := m.capture, htNormal

    if target == nullHandle {
        target, hit = m.pointerDescendant(hwndDesktop, point)
    }

    if target == nullHandle || !m.liveWindow(target) {
        return
    }

    flags := (m.dragModifiers | m.windows.keyModifiers) & keyModifiers
    m.hotWindow = target

    m.post(event{target, wmMouseMove, m.localPointer(target), hit | flags << wordBits})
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

// pointerMotion delivers transitions between live PM windows. A leave
// uses the old window's local coordinates at the physical desktop sample.
// Only the new target receives WM_MOUSEMOVE. A timer remains the guest's
// responsibility even if its owner no longer contains the pointer.
func (m *Machine) pointerMotion(target, hit int) (bool, error) {
    current := m.Presentation
    before, serial := m.paintSerial, m.timerSerial
    last, dialog := m.hotWindow, m.modal
    m.hotWindow = target
    m.pointerShape = nullHandle
    flags := (m.windows.keyModifiers & keyModifiers) << wordBits

    if last != target && m.liveWindow(last) {
        m.post(event{last, wmMouseLeave, m.localPointer(last), flags})
    }

    if target != nullHandle {
        pt := m.localPointer(target)

        if last != target {
            m.post(event{target, wmMouseEnter, pt, flags})
        }

        move := event{target, wmMouseMove, pt, hit | flags}

        if target == m.clientHWND && m.display.pending && m.VideoInput() {
            m.queueVideoMotion(move)

            //the scheduled render turn will drain the queue without running the guest from a hover
            return false, nil
        }

        m.post(move)
    }

    if len(m.queue) != 0 {
        if err := m.Run(); err != nil {
            return false, err
        }
    }

    changed := current != m.Presentation || before != m.paintSerial ||
        serial != m.timerSerial || dialog != m.modal ||
        m.Stopped() || m.Busy()

    return changed, nil
}

// controlPointer selects PM's default arrow or text cursor. Controls that
// notify their owner send WM_CONTROLPOINTER with their own QWS_ID and the
// proposed HPOINTER. An explicit WinSetPointer takes precedence.
func (m *Machine) controlPointer(h int) {
    if h == nullHandle || h != m.hotWindow ||
        m.capture != nullHandle || m.pointerShape != nullHandle {
        return
    }

    pointer := systemPointerBase + sptrArrow
    notify := h == m.bandTarget

    switch m.systemClasses[h] {
        case wcEntryField, wcMLE:
            pointer = systemPointerBase + sptrText

        case wcContainer, wcNotebook, wcSlider, wcValueSet:
            notify = true
    }

    owner := m.owners[h]

    if notify && owner != h && m.liveWindow(owner) {
        id := m.winQueryWindowUShort(params{h, qwsID})
        pointer = m.send(owner, wmControlPointer, id, pointer)
    }

    if m.pointerShape == nullHandle && m.hotWindow == h {
        m.pointerShape = pointer
    }
}

// TracksClientPointer includes full-client video, registered clients and
// program-built frames whose children supply their own splitter pointers.
func (m *Machine) TracksClientPointer() bool {
    return m.VideoInput() || m.TracksImagePointer() || m.registeredClient() || m.documentPane() != nullHandle ||
        m.modal != nil && m.modal.frame != nullHandle || m.hasChildFrames() ||
        m.hasClientPanes() && !m.InBrowser()
}

// MovePointer delivers motion to the guest and reports visible changes or
// updated timer deadlines. A cursor-only change is available via PointerHandle
// and does not require a paint or a new host snapshot.
func (m *Machine) MovePointer(x, y int) (bool, error) {
    if m.windows.inputDisabled {
        return false, nil
    }

    if m.windows.tracking != nil {
        return true, m.DragTo(x, y, false)
    }

    if m.Context != nil || m.dragTarget != 0 || m.trackingButton {
        return false, nil
    }

    if m.popupWindow() != nullHandle {
        return false, nil
    }

    if m.VideoInput() {
        m.clientPoint(x, y)

        return m.pointerMotion(m.clientHWND, htNormal)
    }

    if m.InBrowser() || m.overStrip(y) {
        target, _, hit, err := m.framePointer(x, y)

        if err != nil {
            return false, err
        }

        if m.overControl(x, y) {
            target = nullHandle
        }

        return m.pointerMotion(target, hit)
    }

    if m.TracksImagePointer() || m.documentPane() != nullHandle ||
        m.modal != nil && m.modal.frame != nullHandle || m.hasClientPanes() {
        return m.moveDialogPointer(x, y)
    }

    if m.hasChildFrames() {
        _, flags := m.childFrameHit(x, y)
        m.pointerShape = childSizePointer(flags)

        return false, nil
    }

    if m.registeredClient() {
        return m.moveDialogPointer(x, y)
    }

    return false, nil
}

// registeredClient accepts pointer motion in a guest-defined client
// without requiring child controls or a particular frame layout.
func (m *Machine) registeredClient() bool {
    return m.modal == nil && m.systemClasses[m.clientHWND] == registeredClass &&
        m.procs[m.clientHWND] != nullPointer && !m.VideoInput()
}

// LeavePointer records a physical departure, including a transition to a
// host-managed editor that still lies within the same client rectangle.
func (m *Machine) LeavePointer(x, y int) (bool, error) {
    if m.windows.inputDisabled || m.capture != nullHandle || m.trackingButton ||
        m.dragTarget != nullHandle || m.windows.tracking != nil || m.Context != nil ||
        m.popupWindow() != nullHandle || m.Busy() {
        return false, nil
    }

    m.clientPoint(x, y)

    return m.pointerMotion(nullHandle, htNormal)
}

// PointerHandle reports the current explicit PM shape. Zero leaves the
// choice to normal host hit testing, distinct from an explicit SPTR_ARROW.
func (p *Presentation) PointerHandle() int {
    return p.pointerShape
}

// SystemCursor returns a CSS cursor name for predefined PM mouse shapes.
// Empty means an inherited cursor, a guest bitmap or an unsupported shape.
func (p *Presentation) SystemCursor() string {
    switch p.pointerShape {
        case systemPointerBase + sptrArrow:
            return "default"

        case systemPointerBase + sptrText:
            return "text"

        case systemPointerBase + sptrWait:
            return "wait"

        case systemPointerBase + sptrIllegal:
            return "not-allowed"
    }

    return p.ResizeCursor()
}

// ResizeCursor maps predefined PM move and resize pointers to host names.
// A custom pointer always uses its own artwork regardless of its window.
func (p *Presentation) ResizeCursor() string {
    switch p.pointerShape {
        case systemPointerBase + sptrSize, systemPointerBase + sptrMove:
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

    return ""
}

// BeginDrag delivers a primary press at the hit-tested client or frame child.
// Subsequent samples go to the PM capture owner while it holds capture.
func (m *Machine) BeginDrag(x, y, modifiers int) error {
    if m.windows.inputDisabled {
        return nil
    }

    if m.popupWindow() != 0 || m.Context != nil || m.dragTarget != 0 {
        return nil
    }

    if target, point, hit, handled, err := m.desktopHit(x, y); handled {
        if err != nil || target == nullHandle {
            return err
        }

        return m.pressOverlay(target, point, hit, modifiers)
    }

    if hit, err := m.pressScroll(x, y, true); hit {
        return err
    }

    if m.overStrip(y) {
        return m.stripGesture(x, y, modifiers, false)
    }

    if m.documentPane() != nullHandle || m.modal != nil && m.modal.frame != nullHandle ||
        m.hasClientPanes() && !m.InBrowser() {
        h, point, hit, err := m.dialogSurface(x, y)

        if err != nil {
            return err
        }

        if h != nullHandle {
            m.hotWindow = h

            return m.pressTarget(h, point, hit, modifiers)
        }

        return nil
    }

    if !m.InBrowser() {
        if !m.usesCanvas() || m.FixedDialog() || m.hasCaret {
            return nil
        }

        size := m.sizes[m.clientHWND]

        if x < 0 || y < 0 || x >= size[0] || y >= size[1] {
            return nil
        }

        point := m.clientPoint(x, y)

        if m.hasChildFrames() {
            if frame, flags := m.childFrameHit(x, y); flags != 0 {
                m.activateChildFrame(frame)
                m.post(event{frame, wmTrackFrame, flags})

                return m.Run()
            }
        }

        hit, accepted, err := m.directButtonHit(m.clientHWND, point)

        if err != nil || !accepted {
            return err
        }

        return m.pressTarget(m.clientHWND, point, hit, modifiers)
    }

    h, point, hit, err := m.framePointer(x, y)

    if err != nil {
        return err
    }

    if h == nullHandle {
        return nil
    }

    m.hotWindow = h

    return m.pressTarget(h, point, hit, modifiers)
}

// clientPoint packs signed client coordinates and keeps the desktop pointer
// relative to the same origin as the initial dialog press.
func (m *Machine) clientPoint(x, y int) int {
    return m.surfacePoint(m.clientHWND, x, y)
}

// surfacePoint records a physical event in desktop coordinates before an
// owner or a subclass receives the control notification. Tool surfaces have
// their own origin, independent of the active document's frame controls.
func (m *Machine) surfacePoint(surface, x, y int) int {
    origin := m.origin(surface)
    y = m.sizes[surface][1] - 1 - y

    if surface == m.clientHWND && m.InBrowser() {
        x -= m.origins[surface][0]
    }

    m.pointer = pair{origin[0] + x, origin[1] + y}

    return x & wordMask | (y & wordMask) << wordBits
}

// directButtonHit handles a client or control selected directly by the
// host, without a prior PM hit query. Only CS_HITTEST classes request
// this callback. A discarded, transparent or superseded hit must not
// produce a press on that window. The host supplies a packed local point.
func (m *Machine) directButtonHit(h, point int) (int, bool, error) {
    if m.classes[m.fields[h].class].style & csHitTest == 0 {
        return htNormal, true, nil
    }

    at := image.Pt(int(int16(point)), int(int16(point >> wordBits)))
    target, hit, err := m.inputPointer(h, at)

    return hit, target == h, err
}

// primaryGesture retains the initial desktop position and the original
// window for one primary-button sequence. A capture change can deliver the
// release to another window without turning it into a click on that window.
type primaryGesture struct {
    target  int
    at      pair
    hit     int // Original WM_HITTEST result for WM_BUTTON1MOTIONSTART.
    moving  bool
    desktop bool // A desktop hit selected the receiver, possibly through another window.
}

// pressTarget posts the physical press to the hit-tested PM child. Keep
// capture separate from the press so the guest may release or transfer it
// before the next mouse message. A dialog can delegate to a bitmap child.
// Preserve the result of the original query for the motion threshold.
func (m *Machine) pressTarget(h, point, hit, modifiers int) error {
    m.dragModifiers = modifiers & keyModifiers
    gesture := primaryGesture{
        target: h,
        at:     m.pointer,
        hit:    hit,
    }
    presentation := m.Presentation

    m.post(event{h, wmButton1Down, point, mouseParams(hit, m.dragModifiers)})

    if err := m.Run(); err != nil {
        return err
    }

    if m.Presentation != presentation || m.windows.tracking != nil {
        return nil
    }

    if m.capture != nullHandle && !m.destroying[m.capture] {
        m.dragTarget = m.capture
    } else if m.trackingButton || !m.liveWindow(h) {
        //stock controls finish through the button, spin or slider handler
        m.dragModifiers = noModifiers

        return nil
    }

    m.gesture = gesture

    return nil
}

// postGesture sends the motion threshold messages once per gesture. PM
// reports their points relative to the receiving child. Only WM_MOUSEMOVE,
// the physical button messages and WM_BUTTON1CLICK carry the modifiers.
// A motion boundary carries the hit code of its own coordinate. A capture
// transfer never lends another class the previous target's private code.
func (m *Machine) postGesture(h, point, hit int, moved, finish bool) {
    flags := mouseParams(hit, m.dragModifiers)
    gesture := &m.gesture

    if moved {
        dx := m.pointer[0] - gesture.at[0]
        dy := m.pointer[1] - gesture.at[1]
        horizontal := m.winQuerySysValue(params{hwndDesktop, svCxMotion})
        vertical := m.winQuerySysValue(params{hwndDesktop, svCyMotion})

        if gesture.target != nullHandle && !gesture.moving &&
            (max(dx, -dx) >= horizontal || max(dy, -dy) >= vertical) {
            gesture.moving = true

            //motion starts at the press, even if the first displaced sample is far away
            start := htNormal

            if gesture.target == h {
                start = gesture.hit
            }

            m.post(event{h, wmButton1MotionStart, m.localPoint(h, gesture.at), start})
        }

        m.post(event{h, wmMouseMove, point, flags})
    }

    if !finish {
        return
    }

    m.post(event{h, wmButton1Up, point, flags})

    if gesture.moving {
        m.post(event{h, wmButton1MotionEnd, point, hit})
    } else if gesture.target == h && gesture.at == m.pointer {
        m.post(event{h, wmButton1Click, point, flags})
    }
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

// DragTo sends physical motion and optionally releases the primary button.
// Captured coordinates remain relative to the child outside its bounds.
// WinSetCapture posts a new motion after the guest gives up capture.
// A busy guest can miss motion, but its release must survive the next resume.
func (m *Machine) DragTo(x, y int, finish bool) error {
    if m.Busy() {
        if finish && (m.dragTarget != nullHandle || m.gesture.target != nullHandle ||
            m.thumbDrag != nil || m.windows.tracking != nil || m.stripPress()) {
            m.deferRelease(releaseDrag, x, y, noModifiers)
        }

        return nil
    }

    if m.thumbDrag != nil {
        return m.dragScroll(x, y, finish)
    }

    if m.stripPress() {
        return m.trackStrip(x, y, finish)
    }

    if track := m.windows.tracking; track != nil {
        m.clientPoint(x, y)

        track.update(image.Pt(m.pointer[0], m.pointer[1]))

        track.done = finish

        return m.Run()
    }

    if m.gesture.target == nullHandle && m.dragTarget == nullHandle {
        return nil
    }

    previous := m.pointer
    h, hit := m.capture, htNormal

    m.clientPoint(x, y)

    if h == nullHandle {
        var err error

        h, _, hit, err = m.contextTarget(x, y)

        if err != nil {
            return err
        }
    }

    if h != nullHandle && !m.destroying[h] && m.liveWindow(h) && !m.windowDisabled(h) {
        m.postGesture(h, m.localPointer(h), hit, previous != m.pointer, finish)
    }

    if finish {
        m.dragTarget = nullHandle
        m.gesture = primaryGesture{}

        defer func() {
            m.dragModifiers = noModifiers
            m.dragBorder = nil
        }()
    }

    return m.Run()
}

// PointerTimer reports the earliest timer on the hovered window. It
// remains available for older adapters. WakeDelay schedules all timers.
func (m *Machine) PointerTimer() (handle, delay, serial int) {
    if m.popupWindow() != nullHandle || m.Context != nil {
        return
    }

    if delay, serial = m.timerDetails(m.hotWindow); serial != noTimerSerial {
        handle = m.hotWindow
    }

    return
}

// PointerTimeout checks the guest's deadline before accepting a legacy
// hover callback. The current adapters use the ordinary worker wakeup.
func (m *Machine) PointerTimeout(h, serial int) error {
    if h != m.hotWindow || m.popupWindow() != nullHandle || m.Context != nil {
        return nil
    }

    return m.timeout(h, serial)
}
