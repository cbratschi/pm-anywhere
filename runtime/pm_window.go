package pm

import (
    "slices"
    "time"
    "unicode/utf8"
)

// maxWindowDepth bounds parent traversal when a guest supplies a cycle.
const maxWindowDepth = 64

// ownsWindow recognizes windows and menus managed by this presentation.
// A procedure may still read its instance data while handling WM_DESTROY.
func (p *Presentation) ownsWindow(hwnd int) bool {
    if hwnd == nullHandle || hwnd == p.frameHWND && p.desktopWindow != nullHandle {
        return false
    }

    if hwnd == hwndDesktop || hwnd == hwndObject || hwnd == p.frameHWND || hwnd == p.clientHWND ||
        p.parents[hwnd] != nullHandle {
        return true
    }

    _, menu := p.loadedMenus[hwnd]

    return menu
}

// liveWindow excludes a handle while WM_DESTROY is in progress.
func (p *Presentation) liveWindow(hwnd int) bool {
    return p.ownsWindow(hwnd) && !p.destroying[hwnd]
}

// winIsWindow reports whether the handle refers to a live PM window or menu.
// During a frame notification, the sender still owned its window at send time.
func (m *Machine) winIsWindow(p params) int {
    if event := m.observer.current; event != nil && event.window == p[1] {
        return pmTrue
    }

    _, view, local := m.observedWindow(p[1])

    if view == nil || !view.liveWindow(local) {
        return pmFalse
    }

    return pmTrue
}

// winIsWindowVisible checks WS_VISIBLE on the window and its entire parent
// chain in the owning presentation. Occlusion affects WinIsWindowShowing
// separately and never clears a window's visibility style.
func (m *Machine) winIsWindowVisible(p params) int {
    _, view, h := m.observedWindow(p[0])

    if view == nil || !view.liveWindow(h) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    for range maxWindowDepth {
        if h == nullHandle || h == hwndObject || view.destroying[h] {
            return pmFalse
        }

        if style, ok := view.values[pair{h, qwlStyle}]; ok && style & wsVisible == 0 {
            return pmFalse
        }

        if h == hwndDesktop {
            return pmTrue
        }

        h = view.windowParent(h)
    }

    return pmFalse
}

// winQueryWindow returns the owner or a window related by hierarchy and stacking
// order.
func (m *Machine) winQueryWindow(p params) int {
    if p[1] == qwOwner {
        owner, view, local := m.observedWindow(p[0])

        if view == nil {
            return nullHandle
        }

        return m.desktopHandle(owner, view.owners[local])
    }

    return m.relativeWindow(p[0], p[1])
}

// winQueryWindowProcess writes optional virtual process and thread identifiers for a
// guest window.
func (m *Machine) winQueryWindowProcess(p params) int {
    owner, view, local := m.observedWindow(p[0])

    if view == nil || !view.liveWindow(local) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    _, tid := owner.resolveQueue(view.windowQueue(local))

    if p[1] != nullPointer {
        m.words(p[1], owner.word(pib))
    }

    if p[2] != nullPointer {
        m.words(p[2], tid)
    }

    return pmTrue
}

// classReference identifies one built-in WC_* class or a registered guest
// name. A missing WinCreateStdWindow client leaves both fields empty.
type classReference struct {
    system int
    name   string
}

// readWindowClass accepts tagged and decimal atom names at the PM boundary.
// Registered private classes can have a NULL procedure. Their names still
// distinguish them from unregistered classes.
func (m *Machine) readWindowClass(address int) (classReference, int) {
    name, id, problem := m.atomArgument(&m.atoms.system, address)

    if problem != rcOK {
        return classReference{}, problem
    }

    if id != noAtom {
        if standardControlClass(id) || id == wcFrame || id == wcMenu || id == wcTitleBar {
            return classReference{system: id}, rcOK
        }

        name = integerAtomName(id)
    }

    return classReference{name: name}, rcOK
}

// creationClass resolves the class before allocating any window handles.
// A null or empty client class is permitted only for WinCreateStdWindow.
func (m *Machine) creationClass(address int, optional bool) (classReference, int) {
    if optional && address == nullPointer {
        return classReference{}, rcOK
    }

    class, problem := m.readWindowClass(address)

    if problem != rcOK || class.system != registeredClass {
        return class, problem
    }

    if class.name == "" {
        if optional {
            return class, rcOK
        }

        return class, pmerrInvalidAtomName
    }

    if _, ok := m.classes[class.name]; !ok {
        return class, pmerrAtomNameNotFound
    }

    return class, rcOK
}

// csPublic is the PMWIN.H CS_PUBLIC class flag reserved for the shell.
const csPublic = 0x00000010

// winQueryClassInfo copies CLASSINFO for a registered guest or system class.
// Built-in controls expose the same field extent and original procedure as
// live instances. Querying a class never returns an instance's subclass.
func (m *Machine) winQueryClassInfo(p params) int {
    const classInfoBytes = 3 * dwordBytes // flClassStyle, pfnWindowProc, cbWindowData.

    ref, problem := m.readWindowClass(p[1])

    if problem != rcOK {
        return m.pmFailure(problem)
    }

    var class windowClass

    if ref.system == registeredClass {
        if ref.name == "" {
            return m.pmFailure(pmerrInvalidAtomName)
        }

        var ok bool

        class, ok = m.classes[ref.name]

        if !ok {
            return m.pmFailure(pmerrAtomNameNotFound)
        }
    }

    if !m.guestBuffer(p[2], classInfoBytes, writeAccess) {
        return pmFalse
    }

    if ref.system != registeredClass {
        original := systemClassProcedure(ref.system)

        if original == nil {
            return pmFalse
        }

        class = windowClass{style: csPublic, proc: m.procedureAddress(original), dataBytes: systemFieldBytes}

        if class.proc == nullPointer {
            return pmFalse
        }

        if ref.system == wcStatic {
            class.style |= csHitTest
        }
    }

    m.words(p[2], class.style, class.proc, class.dataBytes)

    return pmTrue
}

// winSubclassWindow installs a replacement procedure and returns the previous
// procedure or the bound PM default.
func (m *Machine) winSubclassWindow(p params) int {
    view := m.messageFrame(p[0])

    if !view.hasFields(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    old := m.windowProcedure(view, p[0])

    m.replaceWindowProcedure(view, p[0], p[1])

    if old == nullPointer {
        return m.defaultProc
    }

    return old
}

// allowWindowCreation applies the one-time budget for the first page of controls
// created during a host input event.
func (m *Machine) allowWindowCreation() {
    if m.windowAllowance > 0 {
        m.useAllowance(time.Now(), &m.windowAllowance)
    }
}

// winCreateStdWindow resolves an optional FID_CLIENT before creating a
// desktop or embedded frame. Only stock controls can be predefined clients.
func (m *Machine) winCreateStdWindow(p params) int {
    m.allowWindowCreation()

    class, problem := m.creationClass(p[3], true)

    if problem != rcOK {
        return m.pmFailure(problem)
    }

    if class.system != registeredClass {
        if !standardControlClass(class.system) {
            return nullHandle
        }

        p[3] = systemClassPrefix | class.system
    } else if class.name == "" {
        p[3] = nullPointer
    }

    //the resource arguments are ignored when no control needs the module
    if p[2] != nullPointer && m.word(p[2]) & frameResourceFlags != 0 {
        if uint(p[7]) > wordMask {
            return m.pmFailure(pmerrParameterRange)
        }

        if m.dialogModule(p[6]) == nil {
            return m.pmFailure(pmerrResourceNotFound)
        }
    }

    if p[0] != nullHandle && p[0] != hwndDesktop {
        return m.createChildFrame(p)
    }

    return m.standardWindow(p, class)
}

// winCreateWindow creates a guest child or custom frame and initializes its controls.
func (m *Machine) winCreateWindow(p params) int {
    m.allowWindowCreation()

    return m.childWindow(p)
}

// winRegisterClass saves one private class and its system atom. A guest
// application cannot register shell classes or shadow a system control.
// Bound windows keep their original storage limit after a replacement.
func (m *Machine) winRegisterClass(p params) int {
    if p[3] & csPublic != 0 {
        return m.pmFailure(pmerrInvalidFlag)
    }

    if p[4] < 0 || p[4] > maxClassBytes {
        return m.pmFailure(pmerrParameterRange)
    }

    class, problem := m.readWindowClass(p[1])

    if problem != rcOK {
        return m.pmFailure(problem)
    }

    if class.system != registeredClass || class.name == "" {
        return m.pmFailure(pmerrInvalidAtomName)
    }

    //one system atom reference per registered name, even across replacements
    if _, exists := m.classes[class.name]; !exists &&
        m.winAddAtom(params{systemAtomTable, p[1]}) == noAtom {
        return pmFalse
    }

    m.classes[class.name] = windowClass{
        proc:      p[2],
        style:     p[3],
        dataBytes: p[4],
    }

    return pmTrue
}

// winQueryClassName copies a canonical system atom or registered class
// name. The signed LONG capacity includes the terminator. Subclassing a
// window does not change its class identity.
func (m *Machine) winQueryClassName(p params) int {
    _, view, local := m.observedWindow(p[0])

    if view == nil {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if !view.hasFields(local) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    name := view.fields[local].class

    if id := view.systemClasses[local]; name == "" && id != registeredClass {
        name = integerAtomName(id)
    }

    return m.putAtomName(p[2], int(int32(p[1])), name)
}

// winDestroyWindow tears down a window and releases its frame bindings.
func (m *Machine) winDestroyWindow(p params) int {
    hwnd := p[0]

    if hwnd == hwndDesktop || hwnd == hwndObject || !m.messageFrame(hwnd).liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    m.destroyWindow(hwnd)

    return pmTrue
}

// winBeginEnumWindows starts a stable traversal of the requested children.
func (m *Machine) winBeginEnumWindows(p params) int {
    return m.beginEnumeration(p)
}

// winGetNextWindow returns one HWND or NULLHANDLE after the last window.
// The following call starts at the top of the same enumeration again.
func (m *Machine) winGetNextWindow(p params) int {
    walk := m.enumerations[p[0]]

    if walk == nil {
        return nullHandle
    }

    if walk.next == len(walk.children) {
        walk.next = 0

        return nullHandle
    }

    h := walk.children[walk.next]

    walk.next++

    return h
}

// winEndEnumWindows releases a traversal handle.
func (m *Machine) winEndEnumWindows(p params) int {
    delete(m.enumerations, p[0])

    return pmTrue
}

// winIsChild tests membership in the guest window tree.
func (m *Machine) winIsChild(p params) int {
    if !m.isDescendant(p[0], p[1]) {
        return pmFalse
    }

    return pmTrue
}

// liveChild resolves an immediate child by ID, including the standard
// combo subwindows. A window being destroyed no longer occupies its slot.
func (p *Presentation) liveChild(parent, id int) int {
    child := p.controlChild(parent, id)

    if p.destroying[child] {
        return nullHandle
    }

    return child
}

// winMultWindowFromIDs writes one HWND for every ID in the inclusive
// USHORT range. A missing child consumes a NULLHANDLE slot and contributes
// nothing to the returned count. The destination must fit before a combo
// lookup is allowed to create either of its implicit children.
func (m *Machine) winMultWindowFromIDs(p params) int {
    const (
        minID = 0 // Zero is a valid QWS_ID.
        none  = 0 // Return count on failure.
    )

    parent, output, first, last := p[0], p[1], p[2], p[3]
    view := m.messageFrame(parent)

    if !view.liveWindow(parent) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if first < minID || first > last || last > wordMask {
        return none
    }

    slots := last - first + 1

    if !m.guestBuffer(output, slots * dwordBytes, writeAccess) {
        return none
    }

    if view != m.Presentation {
        defer m.enterFrame(view)()
    }

    handles := make([]int, slots)
    found := none

    for i := range handles {
        handles[i] = view.liveChild(parent, first + i)

        if handles[i] != nullHandle {
            found++
        }
    }

    m.words(output, handles...)

    return found
}

// winWindowFromID looks up a child or owned window. Keep direct children
// first, including the implicit controls of a combo box. The PM Programming
// Guide also allows a distinct owner to retrieve its window by ID.
func (m *Machine) winWindowFromID(p params) int {
    parent, id := p[0], p[1]
    view := m.messageFrame(parent)

    if view != m.Presentation {
        defer m.enterFrame(view)()
    }

    if h := view.liveChild(parent, id); h != nullHandle {
        return h
    }

    if !view.liveWindow(parent) || id < 0 || id > wordMask {
        return nullHandle
    }

    return view.ownedWindow(parent, id)
}

// detachInput releases input held by a window subtree moving to HWND_OBJECT.
// An object window has no screen representation. Leaving focus there would
// suppress the next WM_FOCUSCHANGE when the guest shows the window again.
func (p *Presentation) detachInput(hwnd int) {
    if hwnd == nullHandle {
        return
    }

    if p.focus == hwnd || p.isDescendant(p.focus, hwnd) {
        p.focus = nullHandle
    }

    if p.capture == hwnd || p.isDescendant(p.capture, hwnd) {
        p.capture = nullHandle
    }

    if p.buttonOrigin == hwnd || p.isDescendant(p.buttonOrigin, hwnd) {
        p.clearPress()
    }
}

// winSetParent changes a window's parent without resetting its ID, owner
// or timers. Visible regions follow the new ancestry even without redrawing.
func (m *Machine) winSetParent(p params) int {
    if p[0] == p[1] || m.isDescendant(p[1], p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if p[1] == hwndObject && m.parents[p[0]] != hwndObject {
        m.detachInput(p[0])
        m.clearText(p[0])
    }

    if parent := m.parents[p[0]]; parent != p[1] {
        defer m.exposeReparented(p[0], m.windowCover(p[0]), p[2] != pmFalse)

        if len(m.visibility) != 0 {
            m.changeVisibility(p[0], false)

            defer m.changeVisibility(p[0], true)
        }

        m.moveChildID(p[0], p[1])
        m.detachDesktopClient(p[0])

        m.parents[p[0]] = p[1]

        if m.systemClasses[p[0]] == wcMenu && m.windowID(p[0]) == fidMenu {
            m.refreshActionBar(parent)
            m.refreshActionBar(p[1])
        }

        if m.formatted {
            m.layoutToolbar()
        }

        if len(m.windows.stacking) != 0 {
            delete(m.windows.stacking, p[0])
            m.rankWindows(m.windowChildren(parent))
        }
    }

    return pmTrue
}

// winSetOwner replaces or clears a window's notification owner without
// changing its parent, ID, focus or position. An invalid HWND leaves the
// previous relationship intact and sets PMERR_INVALID_HWND.
func (m *Machine) winSetOwner(p params) int {
    h, owner := p[0], p[1]
    view := m.messageFrame(h)

    if !view.liveWindow(h) || h == hwndDesktop || h == hwndObject ||
        owner != nullHandle && !m.messageFrame(owner).liveWindow(owner) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    view.owners[h] = owner

    if c := view.controls[h]; c != nil {
        c.owner = owner
    }

    if h == view.clientHWND {
        view.clientOwner = owner
    }

    return pmTrue
}

// queueText reads a control caption using the active PM queue encoding.
func (m *Machine) queueText(at int) string {
    return dialogCaption(m.stringBytes(at, maxGuestText), m.queueEncoding())
}

// winSetWindowText changes a title and updates the associated frame or
// button label. Subclasses receive WM_SETWINDOWPARAMS first. The default
// procedure commits only the text that the subclass passes through.
func (m *Machine) winSetWindowText(p params) int {
    if view := m.messageFrame(p[0]); view != m.Presentation {
        defer m.enterFrame(view)()
    }

    p[0] = m.controlTarget(p[0])

    if m.systemClasses[p[0]] == wcMLE {
        entry := m.multilineEntry(p[0])
        text := m.stringBytes(p[1], entry.limit)
        entry.text = string(text)
        entry.start, entry.end, entry.top = 0, 0, 0
        entry.left, entry.reveal = 0, false
        entry.undo = nil

        return pmTrue
    }

    if c := m.controls[p[0]]; c != nil && c.Class == wcEntryField {
        return m.setEntryText(c, p[1])
    }

    if m.procs[p[0]] != nullPointer {
        return m.sendWindowText(p[0], p[1], len(m.stringBytes(p[1], maxGuestText)))
    }

    return m.setWindowCaption(p[0], m.queueText(p[1]))
}

// setCaptionParams handles text passed on to the default window procedure.
func (m *Machine) setCaptionParams(hwnd, data int) int {
    if !m.guestBuffer(data, wndTextSize, readAccess) || m.word(data) & wpmText == 0 {
        return pmFalse
    }

    length := min(m.word(data + wndTextLength), maxGuestText)
    text := m.word(data + wndTextAddress)

    if length != 0 && !m.guestBuffer(text, length, readAccess) {
        return pmFalse
    }

    return m.setWindowCaption(hwnd, dialogCaption(m.stringBytes(text, length), m.queueEncoding()))
}

// setWindowCaption synchronizes the default window text and linked frame title.
func (m *Machine) setWindowCaption(hwnd int, value string) int {
    previous := m.titles[hwnd]

    m.titles[hwnd] = value

    if field := m.controls[hwnd]; field != nil && field.Class == wcComboBox {
        field.firstChar = entryStart
    }

    if parent := m.parents[hwnd]; hwnd != nullHandle && hwnd == m.children[pair{parent, fidTitleBar}] {
        m.titles[parent] = m.titles[hwnd]
    } else if title := m.children[pair{hwnd, fidTitleBar}]; title != nullHandle {
        m.titles[title] = m.titles[hwnd]
    }

    if hwnd == m.clientHWND && (m.templateWindow || len(m.dialogItems) > 0) {
        m.titles[m.frameHWND] = m.titles[m.clientHWND]
    }

    if m.titles[hwnd] != previous {
        m.loadButtonBitmap(hwnd, m.Image)
        m.positionToolbarControl(hwnd)
    }

    return pmTrue
}

// winQueryWindowText copies the control title in the active queue encoding.
// Replace unrepresentable characters when crossing resource code pages.
func (m *Machine) winQueryWindowText(p params) int {
    const terminator = 1 // Capacity includes the trailing NUL.

    if p[1] < terminator || p[2] == nullPointer {
        return 0
    }

    _, view, local := m.observedWindow(p[0])

    if view == nil {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if entry := view.entries[local]; entry != nil {
        length := min(len(entry.text), p[1] - terminator)

        m.write(p[2], append([]byte(entry.text[:length]), stringTerminator))

        return length
    }

    return m.putQueueText(p[2], view.titles[view.controlTarget(local)], p[1])
}

// putQueueText copies a PM caption or list item to a byte buffer in the
// active queue code page. Capacity includes the NUL and the result excludes it.
func (m *Machine) putQueueText(address int, text string, capacity int) int {
    if capacity < singleUnit || address == nullPointer {
        return 0
    }

    page := singleBytePages[m.queueEncoding()]

    var data []byte

    for _, ch := range text {
        if len(data) == capacity - singleUnit {
            break
        }

        b, ok := page.EncodeRune(ch)

        if !ok {
            b = '?'
        }

        data = append(data, b)
    }

    m.write(address, append(data, stringTerminator))

    return len(data)
}

// winQueryWindowTextLength returns the number of characters in the control title.
func (m *Machine) winQueryWindowTextLength(p params) int {
    _, view, local := m.observedWindow(p[0])

    if view == nil {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if entry := view.entries[local]; entry != nil {
        return len(entry.text)
    }

    return utf8.RuneCountInString(view.titles[view.controlTarget(local)])
}

// windowDisabled includes an inherited disable without changing a child's
// WS_DISABLED style. A cycle in the parent chain cannot accept input.
func (p *Presentation) windowDisabled(h int) bool {
    for range maxWindowDepth {
        if p.Disabled[h] {
            return true
        }

        if h == nullHandle || h == hwndDesktop || h == hwndObject {
            return false
        }

        h = p.windowParent(h)
    }

    return true
}

// updateDisabled updates derived input and paint state when WS_DISABLED
// changes. Descendants inherit the disable without receiving WM_ENABLE or
// losing their own style. Their owner-drawn surfaces still need repainting.
func (p *Presentation) updateDisabled(h int, disabled bool) {
    if p.Disabled[h] == disabled {
        return
    }

    before := p.windowDisabled(h)
    p.Disabled[h] = disabled

    if p.windowDisabled(h) == before {
        return
    }

    p.paintSerial++

    if disabled {
        if p.focus == h || p.isDescendant(p.focus, h) {
            p.focus = nullHandle
        }

        if p.pendingFocus == h || p.isDescendant(p.pendingFocus, h) {
            p.pendingFocus = nullHandle
        }

        if p.buttonOrigin == h || p.isDescendant(p.buttonOrigin, h) {
            p.clearPress()
        }
    }

    for i := range p.Buttons {
        button := &p.Buttons[i]
        button.Disabled = p.windowDisabled(button.Handle)
    }

    var paintButtons []int

    for child := range p.controls {
        if p.userButton(child) && !p.destroying[child] && (child == h || p.isDescendant(child, h)) {
            paintButtons = append(paintButtons, child)
        }
    }

    slices.Sort(paintButtons)

    for _, child := range paintButtons {
        p.post(event{child, paint})
    }
}

// winEnableWindow applies WS_DISABLED and sends WM_ENABLE to the addressed
// procedure before returning. Repeating the existing state is a no-op.
func (m *Machine) winEnableWindow(p params) int {
    h, disabled := p[0], p[1] == pmFalse
    view := m.messageFrame(h)

    if !view.liveWindow(h) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if view.Disabled[h] != disabled {
        var style int

        if disabled {
            style = wsDisabled
        }

        view.setWindowStyle(h, style, wsDisabled)
        m.sendWindowMessage(params{h, wmEnable, guestBool(!disabled), unusedParam})
    }

    return pmTrue
}

// winIsWindowEnabled reports the enabled state including disabled parents.
func (m *Machine) winIsWindowEnabled(p params) int {
    view := m.messageFrame(p[0])

    if !view.liveWindow(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    return guestBool(!view.windowDisabled(p[0]))
}

// winShowWindow applies visibility to the indicated guest frame or child.
func (m *Machine) winShowWindow(p params) int {
    if p[1] != pmFalse {
        m.resumeDialog(p[0])
    }

    return m.showWindow(p[0], p[1] != pmFalse)
}

// winFocusChange forwards the caller's FC_* flags during both phases
// of a focus transfer. The HWND belongs to the requesting PM thread.
func (m *Machine) winFocusChange(p params) int {
    return m.transferFocus(p[1], p[2])
}

// winSetFocus assigns focus to a local window or requests activation of
// a sibling frame. The current callback still owns its window procedure,
// so its document must retain its own input target for the next activation.
func (m *Machine) winSetFocus(p params) int {
    hwnd := p[1]
    target := m.messageFrame(hwnd)

    if target != m.Presentation && m.sender == nil && m.modal == nil && !m.workerFrame {
        if !target.liveWindow(hwnd) || target.destroying[target.frameHWND] {
            return pmFalse
        }

        m.pendingFocus = hwnd

        return pmTrue
    }

    m.pendingFocus = nullHandle

    result := m.transferFocus(hwnd, fcDefault)

    if result == pmTrue {
        m.refreshPointer()
    }

    return result
}

// activatePendingFocus switches to a live sibling between messages. A target
// destroyed by the requesting callback must not displace the current frame.
func (m *Machine) activatePendingFocus() {
    hwnd := m.pendingFocus
    m.pendingFocus = nullHandle
    target := m.messageFrame(hwnd)

    if target == m.Presentation || !target.liveWindow(hwnd) || target.destroying[target.frameHWND] {
        return
    }

    if m.ActivateFrame(target.frameHWND) {
        m.winSetFocus(params{hwndDesktop, hwnd})
    }
}

// winQueryFocus returns the requested keyboard focus even before the
// caller yields the message queue to a different frame.
func (m *Machine) winQueryFocus(_ params) int {
    if m.pendingFocus != nullHandle {
        return m.pendingFocus
    }

    return m.focus
}

// winSetActiveWindow activates a valid window or records the PM handle error.
func (m *Machine) winSetActiveWindow(p params) int {
    if p[1] != nullHandle && m.winIsWindow(params{nullHandle, p[1]}) == pmFalse {
        return m.pmFailure(pmerrInvalidHWND) // PMERR_INVALID_HWND
    }

    m.activateWindow(p[1])

    return pmTrue
}

// activateWindow sends WM_ACTIVATE only when the active window changes.
// A standard frame with no focus gives its initial focus
// to FID_CLIENT after activation. A selection made by a guest callback,
// including an explicit transfer to NULLHANDLE, takes precedence.
func (m *Machine) activateWindow(hwnd int) {
    old := m.activeWindow

    if hwnd == old {
        return
    }

    current := m.Presentation
    revision := m.focusRevision
    client := m.children[pair{hwnd, fidClient}]
    first := m.focus == nullHandle && hwnd == m.frameHWND && client != nullHandle
    m.activeWindow = hwnd

    if old != nullHandle && !m.destroying[old] {
        m.notifyActivation(old, pmFalse)
    }

    if hwnd == nullHandle || current != m.Presentation || m.activeWindow != hwnd {
        return
    }

    m.notifyActivation(hwnd, pmTrue)

    if first && current == m.Presentation && m.activeWindow == hwnd && m.focusRevision == revision &&
        m.focus == nullHandle && m.pendingFocus == nullHandle && m.inputFocus == nullHandle &&
        m.children[pair{hwnd, fidClient}] == client && m.liveWindow(client) && !m.windowDisabled(client) {
        m.transferFocus(client, fcDefault)
    }
}

// notifyActivation routes a frame notification to its client when present.
func (m *Machine) notifyActivation(hwnd, active int) {
    target := hwnd

    if child := m.children[pair{hwnd, fidClient}]; child != nullHandle {
        target = child
    }

    m.send(target, wmActivate, active, hwnd)
}

// winQueryActiveWindow returns the active window, modal frame or current top-level
// frame.
func (m *Machine) winQueryActiveWindow(_ params) int {
    if h := m.activeWindow; h != nullHandle && !m.destroying[h] {
        return h
    }

    if m.modal != nil && m.modal.frame != nullHandle {
        return m.modal.frame
    }

    if m.DesktopClient() {
        return m.clientHWND
    }

    return m.frameHWND
}
