package pm

// clipboardItem stores an OS/2 data handle or a guest memory pointer,
// together with the format's CFI flags. A zero value requests delayed rendering.
type clipboardItem struct {
    data  int
    flags int
}

// privateClipboard stores one machine's logical clipboard across PM frames.
// Opening it cannot read or replace the host user's clipboard.
type privateClipboard struct {
    version   uint64 // Last desktop publication represented by this process.
    opened    bool
    thread    int
    owner     int
    viewer    int  // The single viewer HWND is independent of the data owner.
    changed   bool // Pending WM_DRAWCLIPBOARD for this open interval.
    order     []int
    formats   map[int]clipboardItem
    rendering int // Requested format during WM_RENDERFMT, otherwise noClipFormat.
}

// sendClipboardMessage dispatches synchronously to a live window in its own
// presentation, including an inactive document or a suspended dialog.
func (m *Machine) sendClipboardMessage(hwnd, message, value int) {
    if hwnd != nullHandle && m.messageFrame(hwnd).liveWindow(hwnd) {
        m.sendWindowMessage(params{hwnd, message, value, unusedParam})
    }
}

// emptyClipboard notifies the previous owner and releases guest-owned
// buffers transferred with CFI_POINTER unless CFI_OWNERFREE was set.
func (m *Machine) emptyClipboard() {
    old := m.clipboard
    m.clipboard.owner = nullHandle
    m.clipboard.formats = nil
    m.clipboard.order = nil
    m.clipboard.changed = old.changed || len(old.formats) != 0

    m.sendClipboardMessage(old.owner, wmDestroyClipboard, unusedParam)

    for _, entry := range old.formats {
        m.releaseClipboardPointer(entry)
    }
}

// releaseClipboardPointer frees a transferred pointer after its last
// clipboard reference disappears. The application owns CFI_OWNERFREE data.
func (m *Machine) releaseClipboardPointer(entry clipboardItem) {
    if entry.flags & (cfiPointer | cfiOwnerFree) != cfiPointer ||
        entry.data == nullPointer || m.alloc[entry.data] == 0 {
        return
    }

    for _, retained := range m.clipboard.formats {
        if retained.flags & cfiPointer != 0 && retained.data == entry.data {
            return
        }
    }

    m.freePages(entry.data)
}

// cfiOwnerFree and related CFI_* flags describe format data ownership.
// A guest pointer always belongs to the local machine.
const (
    cfiOwnerFree    = 0x0001
    cfiOwnerDisplay = 0x0002
    cfiHandle       = 0x0200
    cfiPointer      = 0x0400
    cfiStorage      = cfiHandle | cfiPointer
    cfiAllowed      = cfiOwnerFree | cfiOwnerDisplay | cfiStorage
    noClipFormat    = 0   // No further formats, or the start of enumeration.
    maxClipFormats  = 128 // Bound the number of payloads retained per session.
)

// accessible reports whether this guest thread owns the open clipboard.
func (board *privateClipboard) accessible(thread int) bool {
    return board.opened && board.thread == thread
}

// winQueryClipbrdOwner returns the window responsible for delayed clipboard data.
func (m *Machine) winQueryClipbrdOwner(_ params) int {
    m.receiveClipboard()

    board := &m.clipboard

    return board.owner
}

// winQueryClipbrdViewer returns the current viewer without opening the clipboard.
func (m *Machine) winQueryClipbrdViewer(_ params) int {
    hwnd := m.clipboard.viewer

    if hwnd != nullHandle && !m.messageFrame(hwnd).liveWindow(hwnd) {
        return nullHandle
    }

    return hwnd
}

// winSetClipbrdViewer replaces the viewer while the calling thread holds
// the clipboard. Releasing it with NULLHANDLE establishes no new viewer.
func (m *Machine) winSetClipbrdViewer(p params) int {
    board := &m.clipboard
    hwnd := p[1]

    if !board.accessible(m.workerID) {
        return pmFalse
    }

    if hwnd != nullHandle && !m.messageFrame(hwnd).liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if m.desktop != nil {
        shared := &m.desktop.clipboard

        if previous := shared.viewer; previous != nil {
            previous.clipboard.viewer = nullHandle
        }

        shared.viewer = nil

        if hwnd != nullHandle {
            shared.viewer = m
        }
    }

    board.viewer = hwnd

    return guestBool(hwnd != nullHandle)
}

// winOpenClipbrd opens the virtual clipboard exclusively for the current thread.
func (m *Machine) winOpenClipbrd(_ params) int {
    board := &m.clipboard

    if board.opened || m.desktop != nil && m.desktop.clipboard.opening != nil {
        return pmFalse
    }

    if m.desktop != nil {
        m.receiveClipboard()

        m.desktop.clipboard.opening = m
    }

    board.opened = true
    board.thread = m.workerID

    return pmTrue
}

// winQueryClipbrdFmtInfo optionally writes the registered format flags.
func (m *Machine) winQueryClipbrdFmtInfo(p params) int {
    m.receiveClipboard()

    board := &m.clipboard

    entry, ok := board.formats[p[1]]

    if !ok {
        return pmFalse
    }

    if p[2] != nullPointer {
        m.words(p[2], entry.flags)
    }

    return pmTrue
}

// winEnumClipbrdFmts returns the next registered format in insertion order.
func (m *Machine) winEnumClipbrdFmts(p params) int {
    m.receiveClipboard()

    board := &m.clipboard

    previous := noClipFormat

    for _, format := range board.order {
        if previous == p[1] {
            return format
        }

        previous = format
    }

    return noClipFormat
}

// winCloseClipbrd releases the opening thread's exclusive access before
// notifying the viewer once about any changes. Its procedure may reopen
// the clipboard synchronously to retrieve and display the new contents.
func (m *Machine) winCloseClipbrd(_ params) int {
    board := &m.clipboard

    if !board.accessible(m.workerID) {
        return pmFalse
    }

    board.opened = false

    if m.desktop != nil {
        m.desktop.clipboard.opening = nil

        if board.changed {
            m.publishClipboard()
        }
    }

    if board.changed {
        board.changed = false

        m.sendClipboardMessage(board.viewer, wmDrawClipboard, unusedParam)
    }

    return pmTrue
}

// winEmptyClipbrd notifies the previous owner and releases transferred data.
func (m *Machine) winEmptyClipbrd(_ params) int {
    board := &m.clipboard

    if !board.accessible(m.workerID) {
        return pmFalse
    }

    m.emptyClipboard()

    return pmTrue
}

// winSetClipbrdOwner assigns a valid owner window or clears it.
func (m *Machine) winSetClipbrdOwner(p params) int {
    board := &m.clipboard

    //a worker can register the owner between emptying the clipboard and
    //reopening it to supply the image. Keep data access on the opening thread
    if board.opened && board.thread != m.workerID {
        return pmFalse
    }

    if p[1] != nullHandle && m.winIsWindow(params{nullHandle, p[1]}) == pmFalse {
        return m.pmFailure(pmerrInvalidHWND)
    }

    board.owner = p[1]

    return pmTrue
}

// winSetClipbrdData registers a guest pointer, handle or delayed format.
// A NULL handle advertises the format but returns FALSE because no data
// has been transferred yet (PM programming reference, ulh and rc).
func (m *Machine) winSetClipbrdData(p params) int {
    board := &m.clipboard
    previous, exists := board.formats[p[2]]
    rendering := board.rendering != noClipFormat && board.rendering == p[2] && exists && previous.data == nullHandle

    //a worker may be reading while its PM owner supplies the requested format
    if !board.accessible(m.workerID) && !(rendering && board.opened && m.workerID == mainThreadID) {
        return pmFalse
    }

    if p[2] == noClipFormat {
        return m.pmFailure(pmerrInvalidIntegerAtom)
    }

    if p[3] &^ cfiAllowed != 0 || p[3] & cfiStorage == cfiStorage {
        return m.pmFailure(pmerrInvalidFlag)
    }

    if p[1] == nullHandle && board.owner == nullHandle {
        return pmFalse
    }

    if board.formats == nil {
        board.formats = make(map[int]clipboardItem)
    }

    if !exists {
        if len(board.order) >= maxClipFormats {
            return pmFalse
        }

        board.order = append(board.order, p[2])
    }

    board.formats[p[2]] = clipboardItem{data: p[1], flags: p[3]}

    if exists {
        m.releaseClipboardPointer(previous)
    }

    //materializing an advertised format during a read is not a fresh copy
    if !rendering {
        board.changed = true
    }

    return guestBool(p[1] != nullHandle)
}

// winQueryClipbrdData requests delayed rendering once and returns the resulting guest
// handle.
func (m *Machine) winQueryClipbrdData(p params) int {
    board := &m.clipboard

    if !board.accessible(m.workerID) {
        return pmFalse
    }

    entry, exists := board.formats[p[1]]

    if m.desktop != nil && exists && p[1] == cfText && entry.data == nullPointer &&
        board.owner == nullHandle && !board.changed {
        return m.materializeText()
    }

    if exists && entry.data == nullHandle && board.owner != nullHandle && board.rendering == noClipFormat {
        board.rendering = p[1]

        m.sendClipboardMessage(board.owner, wmRenderFmt, p[1])

        board.rendering = noClipFormat
    }

    return board.formats[p[1]].data
}
