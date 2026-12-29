package pm

import (
    "bytes"
    "fmt"
    "sort"
)

// resourceAccelerator loads an RT_ACCELTABLE and records whether the
// frame owns it. WinLoadAccelTable alone leaves ownership with the caller.
func (m *Machine) resourceAccelerator(id int, attached bool) int {
    handle := m.newAccel(m.Image.Resource(rtAccelTable, id))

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

    for view := m.messageSource(); view != nil; view = view.previous {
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

// beginEnumeration takes a stable snapshot of the current child windows.
func (m *Machine) beginEnumeration(p params) int {
    if m.enumerations == nil {
        m.enumerations = make(map[int][]int)
    }

    id := m.next()

    var handles []int

    if p[0] == 1 && m.procs[m.clientHWND] != 0 {
        handles = append(handles, m.frameHWND)
    }

    for key, child := range m.children {
        if key[0] == p[0] && !m.destroying[child] {
            handles = append(handles, child)
        }
    }

    sort.Ints(handles)

    m.enumerations[id] = handles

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

// pushFrame isolates window procedures and drawing state while keeping the
// guest's registered classes, resources and handle sequence process-wide.
func (m *Machine) pushFrame() {
    if m.VideoInput() {
        m.releaseVideoInput()
    }

    old := m.Presentation
    m.Presentation = newPresentation()
    m.previous = old
    m.warp3 = old.warp3
    m.ecs = old.ecs
    m.classes = old.classes
    m.serial = old.serial
    m.bitmaps = old.bitmaps
    m.bitmapDepths = old.bitmapDepths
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

// standardWindow binds the registered client procedure, loads its menu and
// delivers WM_CREATE before the initial size and paint events. It inherits
// the nearest document frame's dimensions across temporary dialogs.
func (m *Machine) standardWindow(p params) int {
    className, caption, resourceID, clientOut := p[3], p[4], p[7], p[8]

    if m.previous != nil && m.destroying[m.frameHWND] {
        m.previous.serial = m.serial
        m.previous.timerSerial = m.timerSerial
        m.Presentation = m.previous
    }

    //a worker's startup dialog may still cover the application's first frame
    base := m.Presentation

    for base.FixedDialog() && base.previous != nil {
        base = base.previous
    }

    bounds := base.sizes[base.frameHWND]

    if m.procs[m.clientHWND] != 0 {
        m.pushFrame()

        m.workerFrame = m.workerID != 0
        m.sizes[m.frameHWND] = bounds
        m.sizes[m.clientHWND] = base.sizes[base.clientHWND]
    }

    //object windows such as Help Manager instances can predate a visible frame
    m.parents[m.frameHWND] = hwndDesktop
    m.parents[m.clientHWND] = m.frameHWND
    m.parents[m.menuHWND] = m.frameHWND
    m.ResourceID = resourceID
    m.values[pair{m.frameHWND, qwlStyle}] = p[1]
    //the frame controls initial visibility of its standard client
    m.values[pair{m.clientHWND, qwlStyle}] = p[5] | wsVisible

    if p[2] != 0 {
        m.frameFlags = m.word(p[2])
    }

    //FCF_VERTSCROLL installs the standard vertical frame control
    if p[2] != 0 && m.frameFlags & fcfVertScroll != 0 {
        handle := m.next()
        m.children[pair{m.frameHWND, fidVertScroll}] = handle
        m.systemClasses[handle] = wcScrollbar
        m.owners[handle] = m.frameHWND
        m.parents[handle] = m.frameHWND
        m.scrollbars[handle] = scrollbar{}
    }

    if p[2] != 0 && m.frameFlags & fcfAccelTable != 0 {
        m.accels[m.frameHWND] = m.resourceAccelerator(resourceID, true)
    }

    m.titles[m.frameHWND] = m.text(caption)

    m.bindClass(m.clientHWND, m.text(className))

    check(m.procs[m.clientHWND] != 0, "unknown PM client class")

    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND

    if res := m.Image.Resource(rtMenu, resourceID); res != nil {
        m.Menu = parseMenu(&reader{res, 0}, 0)
        m.children[pair{m.frameHWND, fidMenu}] = m.menuHWND
    }

    //WM_CREATE can open a modeless dialog with a different frame and queue
    owner := m.Presentation

    m.words(clientOut, owner.clientHWND)
    m.send(owner.clientHWND, create, unusedParam, unusedParam)
    owner.resize(bounds[0], bounds[1])

    return owner.frameHWND
}

// childWindow creates a PM control or a registered child window. A WC_MENU
// can supply a frame action bar without an RT_MENU resource. PMApp's bitmap
// buttons encode their command ID as the control ID minus 0x2000.
func (m *Machine) childWindow(p params) int {
    const (
        buttonCommandOffset = 0x2000 // Added to command IDs by PMApp.
        frameDataSize       = 10     // Size of the packed FRAMECDATA in bytes.
        valueSetDataSize    = 8      // Header followed by the grid dimensions.
    )

    parent, class, caption := p[0], p[1], p[2]
    left, width, height, id := p[4], p[6], p[7], p[10]
    handle := m.next()
    classID := 0

    if class >= systemClassPrefix {
        classID = class & wordMask
    }

    if classID == wcMenu && len(m.loadedMenus) >= maxLoadedMenus {
        return nullHandle
    }

    if m.parents == nil {
        m.parents = make(map[int]int)
    }

    m.parents[handle] = parent

    if classID == wcListBox {
        height = m.listBoxHeight(handle, p[3], height)
    }

    m.children[pair{parent, id}] = handle
    m.sizes[handle] = pair{width, height}
    m.origins[handle] = pair{int(int32(left)), int(int32(p[5]))}
    title := m.text(caption)
    m.titles[handle] = title
    m.values[pair{handle, qwlStyle}] = p[3]

    if classID == wcMenu {
        m.systemClasses[handle] = wcMenu
        m.owners[handle] = p[8]
        m.loadedMenus[handle] = nil

        if parent == m.frameHWND && id == fidMenu && p[3] & msActionBar != 0 {
            m.attachMenu(handle)

            m.frameFlags |= fcfMenu
        }

        return handle
    }

    if classID == wcFrame && parent == hwndDesktop &&
        !m.manualFrame && m.procs[m.clientHWND] == 0 {
        m.attachFrame(handle, p[11])
    } else if m.manualFrame && classID == wcFrame &&
        p[11] != 0 && m.word(p[11]) & wordMask >= frameDataSize {
        m.createFrameControls(handle, m.word(p[11] + 2))
    }

    field := isFieldClass(classID)
    paneControl := field || classID == wcButton || classID == wcStatic || classID == wcValueSet
    dialogControl := paneControl || classID == wcSlider || classID == wcSpinButton ||
        classID == wcNotebook || classID == wcContainer || classID == wcMLE || classID == wcScrollbar
    inDialog := dialogControl && parent == m.clientHWND && m.standardDialogFrame()

    if m.manualFrame || inDialog {
        m.owners[handle] = p[8]

        if classID == wcSlider && p[11] != 0 && m.word(p[11]) >= sliderDataSize {
            m.readSliderData(handle, p[11])
        }

        if class >= systemClassPrefix {
            m.systemClasses[handle] = classID
        }

        if classID == wcSpinButton {
            if m.spins == nil {
                m.spins = make(map[int]*spinControl)
            }

            m.spins[handle] = &spinControl{}

            //the spin button owns an entry field with ID 1
            entry := m.next()

            m.children[pair{handle, spinEntryID}] = entry
            m.parents[entry] = handle
            m.owners[entry] = handle
            m.systemClasses[entry] = wcEntryField
            m.controls[entry] = &standardControl{
                owner:     handle,
                selection: litNone,
                dialogItem: dialogItem{
                    Handle: entry,
                    ID:     spinEntryID,
                    Class:  wcEntryField,
                },
            }
        }

        if classID == wcNotebook {
            if m.books == nil {
                m.books = make(map[int]*notebook)
            }

            m.books[handle] = &notebook{handle: handle, id: id}
        }

        if parent == m.frameHWND && id == fidClient && m.modal == nil {
            m.clientHWND = handle
            m.focus = handle
            m.sizes[handle] = m.sizes[parent]
        }
    }

    if classID == wcScrollbar {
        m.scrollbars[handle] = scrollbar{}
    }

    if inDialog || paneControl && m.inFilePane(parent) || field && m.manualFrame {
        owner := p[8]

        if owner == nullHandle {
            owner = parent
        }

        item := dialogItem{
            ID:     id,
            Handle: handle,
            Class:  classID,
            Style:  p[3],
        }

        if inDialog {
            //static labels often share a 16-bit ID, so preserve each handle in creation order
            item.ID &= wordMask
            item.X, item.Y = m.origins[handle][0], m.origins[handle][1]
            item.W, item.H = width, height
            m.systemClasses[handle] = classID
            m.owners[handle] = owner
            m.dialogItems = append(m.dialogItems, item)
        }

        m.controls[handle] = &standardControl{
            owner:      owner,
            selection:  litNone,
            dialogItem: item,
        }

        if classID == wcValueSet && p[11] != 0 && m.word(p[11]) & wordMask >= valueSetDataSize {
            m.controls[handle].initCells(m.word(p[11] + 4))
        }

        m.Disabled[handle] = p[3] & wsDisabled != 0

        return handle
    }

    if classID == wcButton {
        var rid int

        _, bitmapErr := fmt.Sscanf(title, "#%d", &rid)

        // PMApp also puts ordinary WC_BUTTON text controls in the toolbar.
        // Keep their PM IDs, positions and original captions.
        if bitmapErr == nil ||
            parent == m.children[pair{m.frameHWND, toolbarID}] && parent != 0 && title != "" {
            label := ""

            if bitmapErr != nil {
                label = title
            }

            check(len(m.Buttons) < maxFrameButtons, "toolbar limit")

            commandID := id

            if id >= buttonCommandOffset {
                commandID -= buttonCommandOffset
            }

            if len(m.Buttons) > 0 && left == 0 {
                left = m.Buttons[len(m.Buttons) - 1].X + max(width, 24)
            }

            // PM coordinates are signed. Keep unreasonable guest geometry out of
            // native window managers, including unsigned "default size" sentinels.
            // Some toolbars park controls below the window until WinSetWindowPos.
            bottom := max(0, int(int32(p[5])))

            if left < 0 ||
                left > maxSurfaceAxis ||
                bottom > maxButtonBottom ||
                width < 1 ||
                width > maxButtonWidth ||
                height < 1 ||
                height > maxButtonHeight {
                return handle
            }

            m.Buttons = append(m.Buttons, Button{
                OwnerDraw: p[3] & buttonKindMask == bsUserButton,
                Handle:    handle,
                Resource:  rid,
                Label:     label,
                Command:   commandID,
                X:         left,
                Y:         bottom,
                W:         width,
                H:         height,
            })
        }
    } else if class < systemClassPrefix {
        m.bindClass(handle, m.text(class))

        m.send(handle, create, p[11], 0)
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
    if p.previous == nil && p.sender == nil {
        return p
    }

    for view := p.messageSource(); view != nil; view = view.previous {
        if hwnd == view.frameHWND || hwnd == view.clientHWND || view.parents[hwnd] != 0 {
            return view
        }
    }

    return p
}

// sendWindowMessage delivers WinSendMsg in the receiving frame's context.
// A modeless dialog can notify an inactive document before it is destroyed.
// Both frames allocate window handles and timers from the same sequences.
func (m *Machine) sendWindowMessage(p params) int {
    active := m.Presentation
    target := active.messageFrame(p[0])

    if target == active || target.destroying[p[0]] {
        return m.sendToOwner(p)
    }

    sender := target.sender
    target.sender = active.messageSource()
    target.serial, target.timerSerial = active.serial, active.timerSerial
    m.Presentation = target

    defer func() {
        active.serial, active.timerSerial = target.serial, target.timerSerial
        target.sender = sender
        m.Presentation = active
    }()

    return m.sendToOwner(p)
}

// nextMessage fills a guest QMSG. WinPeekMsg can inspect without removing
// the event. An empty blocking queue yields to the host without spinning
// and lets native owners process pending input between parallel workers.
func (m *Machine) nextMessage(p params, blocking bool) int {
    qmsg, flags := p[1], p[5]

    //resume only after WM_DESTROY and all nested guest callbacks return
    if (blocking || m.depth == rootDepth) && m.previous != nil && m.destroying[m.frameHWND] {
        m.previous.serial = m.serial
        m.previous.timerSerial = m.timerSerial
        m.Presentation = m.previous

        m.post(event{m.clientHWND, paint})
    }

    if m.pendingFocus != nullHandle && len(m.queue) == 0 && m.atMainRoot() {
        m.activatePendingFocus()
    }

    if blocking && len(m.queue) == 0 && m.manualFrame &&
        m.modal == nil && m.atMainRoot() && m.yieldUI != nil {
        m.discoverFrame()
    }

    if len(m.queue) == 0 {
        if !blocking {
            return pmFalse
        }

        if m.parallel != nil && m.AsyncWorkers {
            m.yieldWorkers()
        }

        return wait
    }

    msg := m.frontEvent()

    if blocking || flags & pmRemove != 0 {
        m.queue = m.queue[1:]
    }

    m.words(qmsg, msg[0], msg[1], msg[2], msg[3], 0, 0, 0, 0)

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
    closedFrame := hwnd == m.frameHWND || hwnd == m.clientHWND && m.destroying[m.frameHWND]

    for handle, entry := range m.services.switches {
        window := int(le.Uint32(entry))
        belongsToFrame := window == m.frameHWND ||
            window == m.clientHWND ||
            m.parents[window] != 0

        if window == hwnd || closedFrame && belongsToFrame {
            delete(m.services.switches, handle)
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
    for view := p.messageSource(); view != nil; view = view.previous {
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

// destroyWindow notifies the client before its parent. A callback may try to
// destroy the same handle again, so mark it before dispatching WM_DESTROY.
func (m *Machine) destroyWindow(hwnd int) {
    if hwnd == 0 || m.destroying[hwnd] {
        return
    }

    m.destroying[hwnd] = true

    delete(m.visibility, hwnd)

    if hwnd == m.frameHWND {
        delete(m.visibility, m.clientHWND)
    }

    //a modeless desktop dialog saves its state while its guest object is still live
    if hwnd == m.clientHWND && m.FixedDialog() && m.modal == nil &&
        m.previous != nil && m.parents[m.frameHWND] == hwndDesktop {
        m.send(hwnd, wmSaveApplication, 0, 0)
    }

    if c := m.controls[hwnd]; c != nil && c.Class == wcComboBox {
        for _, id := range []int{comboListID, comboEditID} {
            key := pair{hwnd, id}
            child := m.children[key]

            if child != 0 {
                m.destroyWindow(child)
                delete(m.children, key)
                delete(m.parents, child)
                delete(m.sizes, child)
                delete(m.origins, child)
            }
        }
    }

    m.releaseWindowState(hwnd)

    if hwnd == m.clientHWND && len(m.dialogItems) > 0 &&
        (m.modal == nil || m.modal.frame == 0) {
        m.destroying[m.frameHWND] = true
    }

    if hwnd == m.frameHWND {
        m.send(m.clientHWND, destroy, 0, 0)
        m.releaseFields(m.clientHWND)
        m.finishUpdate(m.clientHWND)
    }

    m.send(hwnd, destroy, 0, 0)
    m.releaseWindowBindings(hwnd)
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

    delete(m.spaces, hwnd)
    delete(m.owners, hwnd)
    delete(m.systemClasses, hwnd)
    delete(m.inks, hwnd)
    delete(m.scrollbars, hwnd)
    delete(m.popupTimers, hwnd)

    for key := range m.objectTimers {
        if key[0] == hwnd {
            delete(m.objectTimers, key)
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

        for key, child := range m.children {
            if child == hwnd {
                delete(m.children, key)
            }
        }

        delete(m.pages, hwnd)
    }

    m.releaseMenu(hwnd)
    delete(m.checks, hwnd)

    delete(m.procs, hwnd)

    if hwnd == m.frameHWND && m.previous == nil {
        m.post(event{0, quit})
    }
}

// loadString selects one of sixteen length-prefixed strings after the code page
// field in an RT_STRING resource. The return value excludes the trailing NUL.
func (m *Machine) loadString(id, capacity, destination int) int {
    raw := m.Image.Resource(rtString, id / 16 + 1)

    if raw == nil {
        return 0
    }

    r := reader{raw, 2}

    for range id % 16 {
        r.take(r.u8())
    }

    text := bytes.TrimRight(r.take(r.u8()), "\x00")

    return m.putText(destination, decode(text), capacity)
}

// origin accumulates parent coordinates, bounding guest-created cycles.
func (m *Presentation) origin(hwnd int) pair {
    var point pair

    for range 64 {
        if hwnd == 0 || hwnd == 1 {
            return point
        }

        point[0] += m.origins[hwnd][0]
        point[1] += m.origins[hwnd][1]
        hwnd = m.parents[hwnd]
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
