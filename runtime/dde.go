package pm

import "slices"

// wmDDEInitiate and related OS/2 messages control dynamic data exchange
// between guest windows. Keep host window handles outside the conversation.
const (
    wmDDEInitiate    = 0xa0 // WM_DDE_INITIATE
    wmDDERequest     = 0xa1 // WM_DDE_REQUEST
    wmDDETerminate   = 0xa8 // WM_DDE_TERMINATE
    wmDDEInitiateAck = 0xa9 // WM_DDE_INITIATEACK
)

// winDdeInitiate broadcasts a synchronous DDE request to other guest top-level
// windows.
func (m *Machine) winDdeInitiate(p params) int {
    if !m.ownsWindow(p[0]) {
        return pmFalse
    }

    var receivers []int

    for hwnd, proc := range m.procs {
        if hwnd != p[0] && proc != nullPointer && !m.destroying[hwnd] &&
            (hwnd == m.frameHWND || m.parents[hwnd] == hwndDesktop) {
            receivers = append(receivers, hwnd)
        }
    }

    slices.Sort(receivers)

    for _, receiver := range receivers {
        if m.ownsWindow(receiver) {
            m.ddeHandshake(receiver, p[0], wmDDEInitiate, p[1], p[2], p[3])
        }
    }

    return pmTrue
}

// winDdeRespond sends the conversation acknowledgment to a live guest window.
func (m *Machine) winDdeRespond(p params) int {
    if !m.ownsWindow(p[0]) {
        return pmFalse
    }

    if !m.ownsWindow(p[1]) {
        return pmFalse
    }

    return m.ddeHandshake(p[0], p[1], wmDDEInitiateAck, p[2], p[3], p[4])
}

// winDdePostMsg checks message bounds, ownership and packed DDE offsets before
// posting.
func (m *Machine) winDdePostMsg(p params) int {
    if !m.ownsWindow(p[0]) {
        return pmFalse
    }

    const (
        retry        = 0x01 // DDEPM_RETRY
        noFree       = 0x02 // DDEPM_NOFREE
        offsetsField = 8    // DDESTRUCT.offszItemName and offabData.
        headerBytes  = offsetsField + 2 * wordBytes
    )

    if !m.ownsWindow(p[1]) ||
        p[2] < wmDDERequest || p[2] > wmDDETerminate ||
        p[4] &^ (retry | noFree) != 0 ||
        p[2] != wmDDETerminate && p[3] == nullPointer ||
        len(m.queue) >= maxQueuedMessages - 1 {
        return pmFalse
    }

    if p[3] != nullPointer {
        size := m.word(p[3])
        offsets := m.word(p[3] + offsetsField)
        item, data := offsets & wordMask, offsets >> wordBits

        if size > maxFile || item != 0 && item < headerBytes ||
            data != 0 && data < headerBytes || size != 0 && data == 0 {
            return pmFalse
        }
    }

    m.post(event{p[0], p[2], p[1], p[3]})

    return pmTrue
}

// ddeHandshake keeps a DDEINIT and optional conversation context live
// through synchronous initiation or acknowledgment callbacks.
func (m *Machine) ddeHandshake(destination, sender, message, app, topic, context int) int {
    const (
        maxContext    = 256            // Limit one optional guest conversation context in bytes.
        contextOffset = 3 * dwordBytes // DDEINIT.offConvContext
        initBytes     = contextOffset + dwordBytes
    )

    size := 0

    if context != nullPointer {
        size = m.word(context)

        if size < dwordBytes || size > maxContext {
            return pmFalse
        }
    }

    ptr := m.allocatePMBlock(initBytes + size)

    if ptr == nullPointer {
        return pmFalse
    }

    defer m.freePages(ptr)

    m.words(ptr, initBytes + size, app, topic, 0)

    if size != 0 {
        m.words(ptr + contextOffset, initBytes)
        m.write(ptr + initBytes, m.read(context, size))
    }

    return m.send(destination, message, sender, ptr)
}
