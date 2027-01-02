package pm

import "bytes"

// desktopClipboard owns a snapshot of published CF_TEXT including the NUL.
// A CFI_POINTER value is valid only in its source address space. Handles
// and delayed formats without a renderer stay local to the producer.
type desktopClipboard struct {
    opening *Machine
    writer  *Machine
    viewer  *Machine
    version uint64
    text    []byte
}

// clipboardText reads only accessible memory through the first NUL. Bound
// a single transfer to the guest document limit, even for unterminated
// strings. Never carry an address or allocation padding into another guest.
func (m *Machine) clipboardText() []byte {
    item := m.clipboard.formats[cfText]

    if item.data == nullPointer || item.flags & cfiPointer == 0 {
        return nil
    }

    var data []byte

    for len(data) < maxFile {
        at := item.data + len(data)
        count := min(page - at % page, maxFile - len(data))

        if !m.guestBuffer(at, count, readAccess) {
            return nil
        }

        part := m.read(at, count)

        if end := bytes.IndexByte(part, stringTerminator); end >= 0 {
            return append(data, part[:end + 1]...)
        }

        data = append(data, part...)
    }

    return nil
}

// publishClipboard retains the bytes independently of process lifetime.
// Notify other queues asynchronously instead of nesting another guest's CPU
// inside a PM callback. The local viewer keeps synchronous PM behavior.
func (m *Machine) publishClipboard() {
    shared := &m.desktop.clipboard
    shared.text = m.clipboardText()

    shared.version++

    shared.writer = m
    m.clipboard.version = shared.version

    if viewer := shared.viewer; viewer != nil && viewer != m && !viewer.Stopped() {
        hwnd := viewer.clipboard.viewer
        view := viewer.messageFrame(hwnd)

        if hwnd != nullHandle && view.liveWindow(hwnd) && len(view.queue) < maxQueuedMessages {
            view.post(event{hwnd, wmDrawClipboard, unusedParam, unusedParam})

            viewer.observer.wake = true
        }
    }
}

// receiveClipboard invalidates the previous process-local copy lazily.
// Reading available formats does not allocate any memory in the guest.
func (m *Machine) receiveClipboard() {
    board := &m.clipboard

    if m.desktop == nil || board.opened || board.version == m.desktop.clipboard.version {
        return
    }

    shared := &m.desktop.clipboard
    old := board.formats
    board.formats = nil
    board.order = nil
    board.owner = nullHandle
    board.version = shared.version

    for _, item := range old {
        m.releaseClipboardPointer(item)
    }

    if shared.text != nil {
        board.order = []int{cfText}
        board.formats = map[int]clipboardItem{cfText: {flags: cfiPointer}}
    }
}

// materializeText makes a private, guest-owned transfer buffer on the
// first paste. A failed allocation leaves the published text untouched.
func (m *Machine) materializeText() int {
    shared := &m.desktop.clipboard

    if shared.text == nil || shared.writer == m {
        return nullPointer
    }

    address := m.mapPages(len(shared.text), false)

    if address == nullPointer {
        return nullPointer
    }

    m.write(address, shared.text)

    m.clipboard.formats[cfText] = clipboardItem{data: address, flags: cfiPointer}

    return address
}

// detachClipboard drops references to a departing process without
// invalidating the contents published by its last completed copy.
func (m *Machine) detachClipboard() {
    shared := &m.desktop.clipboard

    if shared.opening == m {
        shared.opening = nil
    }

    if shared.writer == m {
        shared.writer = nil
    }

    if shared.viewer == m {
        shared.viewer = nil
    }
}
