package pm

import (
    "fmt"
    "time"
    "unicode/utf8"
)

// maxWindowDepth bounds parent traversal when a guest supplies a cycle.
const maxWindowDepth = 64

// ownsWindow recognizes windows and menus managed by this presentation.
// A procedure may still read its instance data while handling WM_DESTROY.
func (p *Presentation) ownsWindow(hwnd int) bool {
    if hwnd == nullHandle {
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
func (m *Machine) winIsWindow(p params) int {
    view := m.messageFrame(p[1])

    if !view.liveWindow(p[1]) {
        return pmFalse
    }

    return pmTrue
}

// winIsWindowVisible checks the visible style up to the frame and rejects a
// destroying ancestor.
func (m *Machine) winIsWindowVisible(p params) int {
    for h, i := p[0], 0; h != nullHandle && i < maxWindowDepth; h, i = m.parents[h], i + 1 {
        if m.destroying[h] || h == hwndObject {
            return pmFalse
        }

        if h == hwndDesktop || h == m.frameHWND {
            return pmTrue
        }

        if style, ok := m.values[pair{h, qwlStyle}]; ok && style & wsVisible == 0 {
            return pmFalse
        }
    }

    return pmFalse
}

// winQueryWindow returns the owner or a window related by hierarchy and stacking
// order.
func (m *Machine) winQueryWindow(p params) int {
    if p[1] == qwOwner && m.owners[p[0]] != nullHandle {
        return m.owners[p[0]]
    }

    return m.relativeWindow(p[0], p[1])
}

// winQueryWindowProcess writes optional virtual process and thread identifiers for a
// guest window.
func (m *Machine) winQueryWindowProcess(p params) int {
    if p[1] != nullPointer {
        m.words(p[1], pmProcessID)
    }

    if p[2] != nullPointer {
        m.words(p[2], pmThreadID)
    }

    return pmTrue
}

// winQueryClassInfo copies the registered CLASSINFO fields in guest order.
func (m *Machine) winQueryClassInfo(p params) int {
    class, ok := m.classes[m.text(p[1])]

    if !ok || p[2] == nullPointer {
        return pmFalse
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

    old := view.procs[p[0]]
    view.procs[p[0]] = p[1]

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

// winCreateStdWindow creates a frame and its standard client using the guest class.
func (m *Machine) winCreateStdWindow(p params) int {
    m.allowWindowCreation()

    return m.standardWindow(p)
}

// winCreateWindow creates a guest child or custom frame and initializes its controls.
func (m *Machine) winCreateWindow(p params) int {
    m.allowWindowCreation()

    return m.childWindow(p)
}

// winRegisterClass records the procedure, style and instance byte count.
// Bound windows keep their original storage limit if a name is registered again.
func (m *Machine) winRegisterClass(p params) int {
    if p[4] < 0 || p[4] > maxClassBytes {
        return m.pmFailure(pmerrParameterRange)
    }

    m.classes[m.text(p[1])] = windowClass{
        proc:      p[2],
        style:     p[3],
        dataBytes: p[4],
    }

    return pmTrue
}

// winQueryClassName returns the number of bytes copied for a system atom
// or the registered name. Subclassing an instance preserves its class name.
func (m *Machine) winQueryClassName(p params) int {
    view := m.messageFrame(p[0])

    if atom := view.systemClasses[p[0]]; atom != noAtom {
        return m.putText(p[2], fmt.Sprintf("#%d", atom), p[1])
    }

    return m.putText(p[2], view.fields[p[0]].class, p[1])
}

// winDestroyWindow tears down a window and releases its frame bindings.
func (m *Machine) winDestroyWindow(p params) int {
    m.destroyWindow(p[0])

    return pmTrue
}

// winBeginEnumWindows starts a stable traversal of the requested children.
func (m *Machine) winBeginEnumWindows(p params) int {
    return m.beginEnumeration(p)
}

// winGetNextWindow returns and consumes the next handle in an active traversal.
func (m *Machine) winGetNextWindow(p params) int {
    handles := m.enumerations[p[0]]

    if len(handles) == 0 {
        return nullHandle
    }

    m.enumerations[p[0]] = handles[1:]

    return handles[0]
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

// winWindowFromID resolves a child control by its parent and identifier.
func (m *Machine) winWindowFromID(p params) int {
    return m.messageFrame(p[0]).controlChild(p[0], p[1])
}

// winSetParent reparents a control, maintaining its ID mapping and popup state.
func (m *Machine) winSetParent(p params) int {
    if p[1] == hwndObject && m.parents[p[0]] == hwndDesktop {
        delete(m.popupTimers, p[0])
        m.clearText(p[0])
    }

    if parent := m.parents[p[0]]; parent != p[1] {
        for key, child := range m.children {
            if key[0] == parent && child == p[0] {
                delete(m.children, key)

                m.children[pair{p[1], key[1]}] = child

                break
            }
        }

        m.parents[p[0]] = p[1]
    }

    return pmTrue
}

// winSetOwner records the owner of the current client window.
func (m *Machine) winSetOwner(p params) int {
    if p[0] == m.clientHWND {
        m.clientOwner = p[1]
    }

    return pmTrue
}

// queueText reads a control caption using the active PM queue encoding.
func (m *Machine) queueText(at int) string {
    return dialogCaption(m.stringBytes(at, maxGuestText), m.queueEncoding())
}

// winSetWindowText changes a title and updates the associated frame or
// button label. An owner can implement custom stepping by replacing the
// focused spin button's entry text in response to an arrow notification.
func (m *Machine) winSetWindowText(p params) int {
    p[0] = m.controlTarget(p[0])

    previous := m.titles[p[0]]
    spin := m.parents[p[0]]

    m.titles[p[0]] = m.queueText(p[1])

    if previous != m.titles[p[0]] && m.spins[spin] != nil &&
        (m.focus == spin || m.focus == p[0]) && m.children[pair{spin, spinEntryID}] == p[0] {
        m.notifySpin(spin, spbnChange)
    }

    if p[0] == m.children[pair{m.frameHWND, fidTitleBar}] && p[0] != nullHandle {
        m.titles[m.frameHWND] = m.titles[p[0]]
    }

    if p[0] == m.clientHWND && len(m.dialogItems) > 0 {
        m.titles[m.frameHWND] = m.titles[m.clientHWND]
    }

    for i, b := range m.Buttons {
        if b.Handle == p[0] && b.Resource == nullHandle {
            m.Buttons[i].Label = m.titles[p[0]]

            break
        }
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

    page := singleBytePages[m.queueEncoding()]

    var data []byte

    for _, ch := range m.titles[m.controlTarget(p[0])] {
        if len(data) == p[1] - terminator {
            break
        }

        b, ok := page.EncodeRune(ch)

        if !ok {
            b = '?'
        }

        data = append(data, b)
    }

    m.write(p[2], append(data, stringTerminator))

    return len(data)
}

// winQueryWindowTextLength returns the number of characters in the control title.
func (m *Machine) winQueryWindowTextLength(p params) int {
    return utf8.RuneCountInString(m.titles[m.controlTarget(p[0])])
}

// winEnableWindow changes the disabled state of a guest window.
func (m *Machine) winEnableWindow(p params) int {
    m.Disabled[p[0]] = p[1] == pmFalse

    return pmTrue
}

// winIsWindowEnabled reports whether the window accepts interaction.
func (m *Machine) winIsWindowEnabled(p params) int {
    if m.Disabled[p[0]] {
        return pmFalse
    }

    return pmTrue
}

// winShowWindow applies visibility to the indicated guest frame or child.
func (m *Machine) winShowWindow(p params) int {
    return m.showWindow(p[0], p[1] != pmFalse)
}

// winFocusChange notifies the previous popup and repaints a newly focused popup.
func (m *Machine) winFocusChange(p params) int {
    old := m.popupWindow()
    m.focus = p[1]

    if old != nullHandle && old != p[1] {
        m.post(event{old, wmFocusChange, p[1], pmFalse})
    }

    if h := m.popupWindow(); h != nullHandle && h != old {
        m.post(event{h, paint})
    }

    return pmTrue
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

    old := m.focus
    m.pendingFocus = nullHandle
    m.focus = hwnd

    if hwnd == m.clientHWND && m.procs[m.clientHWND] != nullPointer && !m.hasCaret {
        m.post(event{m.clientHWND, wmSetFocus, old, pmTrue})
    }

    return pmTrue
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
// PM identifies the main window in mp2 even when FID_CLIENT receives it.
// A guest can associate its help instance during this callback.
func (m *Machine) activateWindow(hwnd int) {
    old := m.activeWindow

    if hwnd == old {
        return
    }

    m.activeWindow = hwnd

    if old != nullHandle && !m.destroying[old] {
        m.notifyActivation(old, pmFalse)
    }

    if hwnd != nullHandle && m.activeWindow == hwnd {
        m.notifyActivation(hwnd, pmTrue)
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

    return m.frameHWND
}
