package pm

import "bytes"

// moduleAccelerator loads the table from the frame or dialog module.
// An attached table belongs to its frame. WinLoadAccelTable alone leaves
// ownership with the caller.
func (m *Machine) moduleAccelerator(module *Image, id int, attached bool) int {
    handle := m.newAccel(module.Resource(rtAccelTable, id))

    if handle != 0 {
        m.frameTables[handle] = attached
    }

    return handle
}

// createAccelerators reads a bounded ACCELTABLE from guest memory.
func (m *Machine) createAccelerators(p params) int {
    if p[1] == 0 {
        return 0
    }

    n := m.word(p[1]) & wordMask

    if n > 4096 {
        return 0
    }

    return m.newAccel(m.read(p[1], 4 + 6 * n))
}

// destroyAccelerators releases a table and its frame bindings.
func (m *Machine) destroyAccelerators(p params) int {
    if m.tables[p[0]] == nil {
        return 0
    }

    delete(m.tables, p[0])

    for view := range m.messageFrames {
        delete(view.frameTables, p[0])

        for window, table := range view.accels {
            if table == p[0] {
                delete(view.accels, window)
            }
        }
    }

    return 1
}

// copyAccelerators reports the required size or copies a packed accelerator table.
func (m *Machine) copyAccelerators(p params) int {
    b := m.tables[p[0]]

    if p[1] == 0 {
        return len(b)
    }

    n := min(len(b), p[2])

    if n > 0 {
        m.write(p[1], b[:n])
    }

    return n
}

// windowEnumeration retains the original order until WinEndEnumWindows.
// A NULLHANDLE between passes separates complete walks of the same list.
type windowEnumeration struct {
    children []int
    next     int
}

// beginEnumeration snapshots immediate children from the topmost down.
// Changes to visibility, lifetime or stacking do not mutate the snapshot.
func (m *Machine) beginEnumeration(p params) int {
    if m.enumerations == nil {
        m.enumerations = make(map[int]*windowEnumeration)
    }

    id := m.next()

    var children []int

    if m.desktop != nil && p[0] == hwndDesktop {
        children = m.desktopChildren()
    } else {
        children = m.messageFrame(p[0]).childChain(p[0])
    }

    m.enumerations[id] = &windowEnumeration{children: children}

    return id
}

// mapPoints converts an array of points between two PM windows.
func (m *Machine) mapPoints(p params) int {
    a, b := m.origin(p[0]), m.origin(p[1])
    dx, dy := a[0] - b[0], a[1] - b[1]

    check(p[3] <= maxMappedPoints, "oversized point array")

    for i := range p[3] {
        at := p[2] + i * 8

        m.words(at, m.word(at) + dx, m.word(at + 4) + dy)
    }

    return 1
}

// createCaret updates a text insertion cursor owned by the given window.
func (m *Machine) createCaret(p params) int {
    const cursorSetPos = 0x8000 // CURSOR_SETPOS preserves size, style and display level.

    if p[0] == m.clientHWND {
        m.hasCaret = true
    }

    if p[5] & cursorSetPos == 0 {
        m.caret = cursor{
            window:    p[0],
            width:     p[3],
            height:    p[4],
            style:     p[5],
            hideLevel: initialCursorLevel,
        }
    }

    if m.caret.window != p[0] {
        return pmFalse
    }

    m.caret.x, m.caret.y = int(int32(p[1])), int(int32(p[2]))

    return pmTrue
}

// pushDesktopFrame installs an independent top-level window. Do not
// reactivate a destroyed splash or document after its replacement closes.
// Nested modal calls instead keep their caller until its stack unwinds.
func (m *Machine) pushDesktopFrame() {
    previous := m.Presentation

    m.pushFrame()

    if previous.destroying[previous.frameHWND] && previous.modal == nil {
        m.previous = previous.previous
    }
}

// pushFrame isolates window procedures and drawing state while keeping the
// guest's registered classes, resources and handle sequence process-wide.
func (m *Machine) pushFrame() {
    if m.VideoInput() {
        m.releaseVideoInput()
    }

    old := m.Presentation
    m.Presentation = newPresentation()

    if old.dismissed == nil {
        old.dismissed = &dismissedWindows{}
    }

    m.dismissed = old.dismissed
    m.previous = old
    m.warp3 = old.warp3
    m.ecs = old.ecs
    m.classes = old.classes
    m.serial = old.serial
    m.palettes = old.palettes
    m.bitmaps = old.bitmaps
    m.bitmapDepths = old.bitmapDepths
    m.bitmapSizes = old.bitmapSizes
    m.pointers = old.pointers
    m.pointerCopies = old.pointerCopies
    m.tables = old.tables
    m.timerSerial = old.timerSerial
    m.frameHWND, m.clientHWND, m.menuHWND = m.next(), m.next(), m.next()
    m.focus = m.clientHWND
    m.sizes = map[int]pair{
        m.frameHWND:  old.sizes[old.frameHWND],
        m.clientHWND: old.sizes[old.clientHWND],
    }
}

// writeInitialPosition fills the guest SWP for a task or maximized frame at
// the screen origin. PM stores height before width in this structure.
func (m *Machine) writeInitialPosition(address, handle, width, height int) {
    m.words(address, swpMove | swpSize, height, width, 0, 0, hwndTop, handle, 0, 0)
}

// resumeSurvivingFrame skips all frames destroyed by one callback, including
// embedded dialogs whose container was destroyed first. Keep the last frame
// as the process queue until termination or creation of its replacement.
// The result reports whether a previous live frame needs repainting.
func (m *Machine) resumeSurvivingFrame() bool {
    old := m.Presentation

    for m.previous != nil && m.destroying[m.frameHWND] {
        m.Presentation = m.previous
    }

    if m.Presentation == old {
        return false
    }

    m.serial = old.serial
    m.timerSerial = old.timerSerial

    return !m.destroying[m.frameHWND]
}

// standardWindow loads a frame and optionally creates its registered client.
// A null class leaves FID_CLIENT free for a later child such as a dialog.
// A registered client receives WM_CREATE before the size and paint events.
// The frame inherits the nearest document frame's dimensions across temporary dialogs.
func (m *Machine) standardWindow(p params, class classReference) int {
    className, caption, resourceID, clientOut := p[3], p[4], p[7], p[8]

    if m.frameReserve > 0 && !m.process.exiting {
        //class registration and child creation share the same bounded first-frame budget
        m.budget += m.frameReserve
        m.frameReserve = 0
    }

    m.resumeSurvivingFrame()

    //a worker's startup dialog may still cover the application's first frame
    base := m.Presentation

    for base.FixedDialog() && base.previous != nil {
        base = base.previous
    }

    bounds := base.sizes[base.frameHWND]

    if m.procs[m.clientHWND] != nullPointer || m.controls[m.clientHWND] != nil ||
        m.fields[m.clientHWND].class != "" {
        m.pushFrame()

        m.workerFrame = m.workerID != 0
        m.sizes[m.frameHWND] = bounds
        m.sizes[m.clientHWND] = base.sizes[base.clientHWND]
    }

    //object windows such as Help Manager instances can predate a visible frame
    m.parents[m.frameHWND] = hwndDesktop

    m.bindWindowQueue(m.frameHWND)
    m.bindWindowQueue(m.clientHWND)

    m.ResourceID = resourceID
    m.values[pair{m.frameHWND, qwlStyle}] = p[1]
    m.systemClasses[m.frameHWND] = wcFrame

    if p[2] != 0 {
        m.frameFlags = m.word(p[2])
    }

    m.resourceModule = nullHandle

    if m.frameFlags & frameResourceFlags != 0 {
        m.resourceModule = p[6]
    }

    m.createFrameControls(m.frameHWND, m.frameFlags)
    m.loadFrameResources(m.frameHWND, m.frameFlags, m.resourceModule, resourceID)
    m.winSetWindowText(params{m.frameHWND, caption})

    if m.desktop != nil && (m.frameFlags & fcfTaskList != 0 || p[1] & fsTaskList != 0) {
        m.addFrameSwitch(m.frameHWND, m.word(pib + sessionTypeOffset))
    }

    m.observeFrame(m.frameHWND, create)

    if className == nullPointer {
        if clientOut != nullPointer {
            m.words(clientOut, nullHandle)
        }

        return m.frameHWND
    }

    if class.system != registeredClass {
        client := m.standardClient(m.frameHWND, className, p[5], bounds)

        if clientOut != nullPointer {
            m.words(clientOut, client)
        }

        m.startupSize = m.resize(bounds[0], bounds[1])

        return m.frameHWND
    }

    m.parents[m.clientHWND] = m.frameHWND

    //the frame controls initial visibility of its standard client
    m.values[pair{m.clientHWND, qwlStyle}] = p[5] | wsVisible

    m.bindClass(m.clientHWND, class.name)

    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND

    //WM_CREATE can open a modeless dialog with a different frame and queue
    owner := m.Presentation

    if clientOut != nullPointer {
        m.words(clientOut, owner.clientHWND)
    }

    //a reserved client handle has not yet received its first focus
    owner.focus = nullHandle

    m.sendCreate(owner.clientHWND, params{
        owner.frameHWND, className, nullPointer, p[5] | wsVisible,
        0, 0, bounds[0], bounds[1], owner.frameHWND, hwndTop, fidClient,
    })

    //WM_CREATE may already have sized the frame and notified its client
    if owner.clientRequest == (pair{}) {
        owner.startupSize = owner.resize(bounds[0], bounds[1])
    }

    return owner.frameHWND
}

// childWindow creates a PM control or a registered child window. A WC_MENU
// can supply a frame action bar without an RT_MENU resource. A WC_BUTTON
// keeps its ID and owner even when it belongs to a frame toolbar. Visible
// registered windows receive their initial paint after WM_CREATE returns.
func (m *Machine) childWindow(p params) int {
    class, problem := m.creationClass(p[1], false)

    if problem != rcOK {
        return m.pmFailure(pmerrInvalidParm)
    }

    parent, classID, caption := p[0], class.system, p[2]

    //a destroyed splash frame cannot own the next desktop frame or its dialogs
    if classID == wcFrame && parent == hwndDesktop && m.modal == nil &&
        (m.destroying[m.frameHWND] || p[8] == nullHandle && m.templateWindow) {
        m.pushDesktopFrame()
    }

    left, bottom, width, height, id := p[4], p[5], p[6], p[7], p[10]
    handle := m.next()

    if classID == wcMenu && len(m.loadedMenus) >= maxLoadedMenus {
        return nullHandle
    }

    if m.parents == nil {
        m.parents = make(map[int]int)
    }

    m.parents[handle] = parent

    m.bindWindowQueue(handle)

    m.clipRevision++

    //a new sibling can cover another button without moving that button
    if m.formatted && parent != m.clientHWND && !m.isDescendant(parent, m.clientHWND) {
        defer m.positionToolbarGroup(handle)
    }

    title := m.text(caption)

    if classID == wcListBox {
        height = m.listBoxHeight(handle, p[3], height)
    } else if classID == wcEntryField && p[3] & entryAutoSize != 0 {
        width, height = entryTextSize(title, int(int32(width)), int(int32(height)), entryDeviceUnit)
    }

    if classID == wcEntryField {
        left, bottom, width, height = entryWindowBounds(p[3], swpMove | swpSize, left, bottom, width, height)
    }

    m.children[pair{parent, id}] = handle
    m.values[pair{handle, qwsID}] = id
    m.sizes[handle] = pair{width, height}
    m.origins[handle] = pair{int(int32(left)), int(int32(bottom))}
    m.titles[handle] = title
    m.values[pair{handle, qwlStyle}] = p[3]

    if p[9] != hwndTop && p[9] != nullHandle {
        m.stackWindow(handle, p[9])
    }

    if classID == wcMenu {
        m.systemClasses[handle] = wcMenu
        m.owners[handle] = p[8]
        m.loadedMenus[handle] = nil

        if id == fidMenu && p[3] & msActionBar != 0 {
            m.bindActionBar(parent, handle)
        }

        return handle
    }

    //a desktop tool must not replace an existing frame with a stock client
    if classID == wcFrame && parent == hwndDesktop && !m.manualFrame &&
        m.systemClasses[m.frameHWND] != wcFrame && m.procs[m.clientHWND] == nullPointer {
        m.attachFrame(handle, p[11])
    } else if classID == wcFrame && m.isDescendant(handle, m.clientHWND) {
        m.registerChildFrame(handle, id, p[3], p[8])

        if p[11] != nullPointer {
            m.winCreateFrameControls(params{handle, p[11], caption})
        }
    } else if m.manualFrame && classID == wcFrame &&
        p[11] != 0 && m.word(p[11]) & wordMask >= frameDataSize {
        m.createFrameControls(handle, m.word(p[11] + frameCreateFlags))
    }

    control := standardControlClass(classID)
    frameClient := parent == m.frameHWND && id == fidClient && m.modal == nil
    inClient := control && (frameClient ||
        m.clientHWND != nullHandle && m.isDescendant(handle, m.clientHWND))

    if !control && m.controls[handle] == nil {
        m.owners[handle] = p[8]

        if classID != registeredClass {
            m.systemClasses[handle] = classID
        }
    }

    if m.desktop != nil && parent == hwndDesktop && classID == wcFrame {
        if p[3] & fsTaskList != 0 {
            m.addFrameSwitch(handle, m.word(pib + sessionTypeOffset))
        }

        m.observeFrame(handle, create)
    }

    if frameClient && (m.manualFrame || control) {
        m.clientHWND = handle
        m.focus = handle
        m.sizes[handle] = m.sizes[parent]
    }

    if control {
        m.initializeControl(handle, classID, p[8], p[11])

        if inClient || isFieldClass(classID) && m.manualFrame {
            return handle
        }
    }

    if classID == registeredClass {
        m.bindClass(handle, class.name)

        m.sendCreate(handle, p)
        m.adjustCreatedPosition(handle, p)

        if m.procs[handle] != nullPointer && !m.destroying[handle] && !m.hiddenWindow(handle) &&
            m.parents[handle] != hwndObject && !m.clientRect(handle).Empty() {
            m.post(event{handle, paint})
        }
    }

    return handle
}

// messageSource returns the head of the live frame list, including while
// a synchronous message is being dispatched to an inactive frame.
func (p *Presentation) messageSource() *Presentation {
    if p.sender != nil {
        return p.sender
    }

    return p
}

// messageFrame finds a guest window in a suspended presentation. A nested
// WinSendMsg can also query the original sender while its callback runs.
func (p *Presentation) messageFrame(hwnd int) *Presentation {
    if p.previous == nil && p.sender == nil && (p.dismissed == nil || len(p.dismissed.windows) == 0) {
        return p
    }

    for view := range p.messageFrames {
        if hwnd == view.frameHWND || hwnd == view.clientHWND || view.parents[hwnd] != 0 {
            return view
        }
    }

    return p
}

// enterFrame enters a suspended receiving frame for synchronous dispatch.
// Invoke the returned function on exit to restore the sender. Both frames
// allocate window handles and timers from the same sequences.
func (m *Machine) enterFrame(target *Presentation) func() {
    active := m.Presentation
    sender := target.sender
    target.sender = active.messageSource()
    target.serial, target.timerSerial = active.serial, active.timerSerial
    m.Presentation = target

    return func() {
        active.serial, active.timerSerial = target.serial, target.timerSerial
        target.sender = sender
        m.Presentation = active
    }
}

// sendWindowMessage delivers WinSendMsg in the receiving frame's context.
// A modeless dialog can notify an inactive document before it is destroyed.
func (m *Machine) sendWindowMessage(p params) int {
    if target := m.messageFrame(p[0]); target != m.Presentation && !target.destroying[p[0]] {
        defer m.enterFrame(target)()
    }

    return m.sendToOwner(p)
}

// nextMessage decodes WinGetMsg or WinPeekMsg and fills a guest QMSG only
// for a match. An empty poll after a complete screen copy yields to the host
// after returning FALSE to the caller. It never retries the import as a wait.
func (m *Machine) nextMessage(p params, blocking bool) int {
    qmsg, flags := p[1], p[5]

    if !blocking && flags &^ pmRemove != 0 {
        return m.pmFailure(pmerrInvalidFlag)
    }

    if m.observer.wake && m.currentQueue() == pmQueue {
        m.observer.wake = false
    }

    if len(m.observer.pending) != 0 {
        m.dispatchFrameNotices()
    }

    filter := messageFilter{
        window: p[2],
        first:  uint32(p[3]),
        last:   uint32(p[4]),
    }
    index, result := m.selectMessage(filter, blocking)

    if result != pmTrue {
        //hand a completed raster to the host only on an unfiltered empty poll
        if !blocking && result == pmFalse && filter == (messageFilter{}) &&
            m.rasterFrame != nil && m.rasterFrame == m.Presentation && m.rasterClient() &&
            m.process.mustComplete[mainThreadID] == 0 {
            m.rasterFrame = nil
            m.rasterPending = true
        }

        return result
    }

    const reserved = 0 // QMSG.reserved is private to PM.

    msg := m.readMessageAt(index, blocking || flags & pmRemove != 0)
    sample := m.callerInput().lastMessage

    m.words(qmsg, msg[0], msg[1], msg[2], msg[3], sample.time, sample.at[0], sample.at[1], reserved)

    //WinPeekMsg callers must inspect WM_QUIT in QMSG themselves
    if blocking && msg[1] == quit {
        return pmFalse
    }

    return pmTrue
}

// releaseWindowBindings removes switch entries after the guest's last
// callback. Resource dialogs expose their client as the guest window, so
// closing that client also retires the synthetic frame and its shortcuts.
func (m *Machine) releaseWindowBindings(hwnd int) {
    delete(m.windowQueues, hwnd)

    closedFrame := hwnd == m.frameHWND || hwnd == m.clientHWND && m.destroying[m.frameHWND]

    for handle, entry := range m.services.switches {
        window := int(le.Uint32(entry))
        belongsToFrame := window == m.frameHWND ||
            window == m.clientHWND ||
            m.parents[window] != 0

        if window == hwnd || closedFrame && belongsToFrame {
            delete(m.services.switches, handle)
            delete(m.services.frameSwitches, handle)
        }
    }

    delete(m.accels, hwnd)

    if !closedFrame {
        return
    }

    delete(m.accels, m.frameHWND)
    delete(m.accels, m.clientHWND)

    for table, attached := range m.frameTables {
        if attached {
            m.releaseFrameTable(table)
        }
    }

    clear(m.frameTables)
}

// releaseFrameTable transfers a shared resource to another bound frame.
// Only the last frame using the table drops the process-wide handle.
func (p *Presentation) releaseFrameTable(table int) {
    for view := range p.messageFrames {
        if view == p || view.destroying[view.frameHWND] {
            continue
        }

        for _, handle := range view.accels {
            if handle == table {
                view.frameTables[table] = true

                return
            }
        }
    }

    delete(p.tables, table)
}

// destroyWindow hides a window and sends WM_DESTROY while its children
// are still available to its procedure. Mark it before dispatch so a
// reentrant call or a cycle of ownership cannot destroy it twice.
func (m *Machine) destroyWindow(hwnd int) {
    if target := m.messageFrame(hwnd); target != m.Presentation {
        defer m.enterFrame(target)()
    }

    if hwnd == nullHandle || m.destroying[hwnd] {
        return
    }

    const hidden = 0 // Clear WS_VISIBLE before WM_DESTROY, including on retained templates.

    m.observeFrame(hwnd, destroy)

    cover := m.windowCover(hwnd)
    m.destroying[hwnd] = true

    m.setWindowStyle(hwnd, hidden, wsVisible)
    m.uncoverWindow(hwnd, cover)

    m.discardPointerTarget(hwnd)
    delete(m.visibility, hwnd)

    if hwnd == m.frameHWND {
        delete(m.visibility, m.clientHWND)
    }

    //a modeless desktop dialog saves its state while its guest object is still live
    if hwnd == m.clientHWND && (m.templateWindow || len(m.dialogItems) > 0) && m.modal == nil &&
        m.previous != nil && m.parents[m.frameHWND] == hwndDesktop {
        m.send(hwnd, wmSaveApplication, unusedParam, unusedParam)
    }

    if hwnd == m.clientHWND && (m.templateWindow || len(m.dialogItems) > 0) &&
        (m.modal == nil || m.modal.frame == nullHandle) {
        m.destroying[m.frameHWND] = true
    }

    m.send(hwnd, destroy, unusedParam, unusedParam)
    m.destroyDependents(hwnd)

    //a procedure can release a retained WinGetPS space during WM_DESTROY
    m.releaseWindowState(hwnd)
    m.clearWindowInput(hwnd)
    m.releaseWindowBindings(hwnd)
    m.releaseGLWindow(hwnd)
    m.releaseFields(hwnd)
    m.finishUpdate(hwnd)

    delete(m.entries, hwnd)
    delete(m.values, pair{hwnd, framePointer})
    delete(m.values, pair{hwnd, qwlStyle})

    for i, b := range m.Buttons {
        if b.Handle == hwnd {
            m.Buttons = append(m.Buttons[:i], m.Buttons[i + 1:]...)

            break
        }
    }

    m.clearText(hwnd)

    if m.systemClasses[hwnd] == wcSlider {
        m.clearSliderScale(hwnd)
    }

    m.discardSpace(hwnd)
    delete(m.owners, hwnd)
    delete(m.systemClasses, hwnd)
    delete(m.inks, hwnd)
    delete(m.scrollbars, hwnd)

    subtree := messageFilter{window: hwnd}

    for key := range m.windowTimers {
        if m.matchesMessage(subtree, key[0], wmTimer) {
            delete(m.windowTimers, key)
        }
    }

    delete(m.controls, hwnd)
    delete(m.books, hwnd)
    delete(m.spins, hwnd)

    if view := m.containers[hwnd]; view != nil {
        for address := range view.blocks {
            m.freePages(address)
        }

        delete(m.containers, hwnd)
    }

    if m.manualFrame {
        //system menus and notebook context menus can outlive a guest callback
        for menu := range m.loadedMenus {
            if m.parents[menu] == hwnd {
                m.releaseMenu(menu)
            }
        }
    }

    m.unlinkWindow(hwnd)
    delete(m.pages, hwnd)
    m.releaseMenu(hwnd)
    delete(m.checks, hwnd)

    delete(m.procs, hwnd)

    if hwnd == m.clientHWND {
        m.dismissed.forget(m.Presentation)
    }

    if hwnd == m.frameHWND && m.previous == nil {
        m.post(event{0, quit})
    }
}

// origin translates a PM window's origin into desktop coordinates. Use
// the same implicit frame ancestry as WinQueryWindow and bound cycles.
func (m *Presentation) origin(hwnd int) pair {
    var point pair

    for range maxWindowDepth {
        if hwnd == nullHandle || hwnd == hwndDesktop {
            return point
        }

        point[0] += m.origins[hwnd][0]
        point[1] += m.origins[hwnd][1]
        hwnd = m.windowParent(hwnd)
    }

    panic("invalid PM parent chain")
}

// newAccel validates and retains a CP-specific table of six-byte ACCEL entries.
func (p *Presentation) newAccel(b []byte) int {
    if len(b) < 4 {
        return 0
    }

    n := int(le.Uint16(b))

    if n > 4096 || len(b) < 4 + 6 * n {
        return 0
    }

    h := p.next()
    p.tables[h] = bytes.Clone(b[:4 + 6 * n])

    return h
}
