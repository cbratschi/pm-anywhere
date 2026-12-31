package pm

import (
    "maps"
    "slices"
)

// VideoInput reports a DIVE frame covering the current PM client. An
// embedded movie must not take pointer input from the rest of a window.
func (m *Machine) VideoInput() bool {
    if !m.videoClient() || m.Modal() || m.FixedDialog() {
        return false
    }

    h := m.clientHWND

    if m.focus != h || m.capture != nullHandle && m.capture != h {
        return false
    }

    frame := m.Drawing
    size := m.sizes[h]

    return frame.X == 0 && frame.Y == 0 && frame.W == size[0] && frame.H == size[1]
}

// videoPress records the make code and the original target so a later
// release cannot accidentally go to a different window.
func (m *Machine) videoPress(msg event, scan int) event {
    if m.display.held == nil {
        m.display.held = make(map[int]event)
    }

    msg[2] |= kcScanCode | scan << scanShift

    if _, down := m.display.held[scan]; down {
        msg[2] |= kcPrevDown
    } else {
        m.display.held[scan] = msg
    }

    return msg
}

// releaseScan posts the matching WM_CHAR break event without translating
// the key again. Retain both valid halves of mp2 so a client tracking
// character keys can release the original key even after a modifier changed.
func (m *Machine) releaseScan(scan, modifiers int) bool {
    msg, held := m.display.held[scan]

    if !held {
        return false
    }

    delete(m.display.held, scan)

    if !m.liveWindow(msg[0]) {
        return false
    }

    msg[2] &^= keyModifiers
    msg[2] |= kcKeyUp | kcPrevDown | modifiers & keyModifiers

    m.post(msg)

    return true
}

// KeyUp releases a held video key. Text clients and PM accelerators retain
// the single key event delivered by Key.
func (m *Machine) KeyUp(ch rune, vk, modifiers int) error {
    if m.releaseScan(scanCode(ch, vk), modifiers) && !m.Busy() {
        return m.Run()
    }

    return nil
}

// queueVideoMotion keeps only the latest adjacent physical mouse sample
// while the guest renders a frame. A peek, a button edge or a guest post
// protects the earlier QMSG and its desktop position from replacement.
func (m *Machine) queueVideoMotion(move event) {
    if len(m.queue) != 0 {
        last := &m.queue[len(m.queue) - 1]

        if last.serial == m.display.motionSerial && last.serial > m.queueSeen &&
            last.event[0] == move[0] && last.event[1] == wmMouseMove {
            *last = stampMessage(move, m.pointer, last.serial)

            return
        }
    }

    m.post(move)

    m.display.motionSerial = m.queueSerial
}

// VideoButton forwards a physical PM button edge in logical top-left
// client coordinates. The adapter supplies the PM ordinal and KC_* flags.
// A release can land outside the client after pointer capture.
func (m *Machine) VideoButton(button, x, y, modifiers int, down bool) error {
    if m.postVideoButton(button, x, y, modifiers, down) && !m.Busy() {
        return m.Run()
    }

    return nil
}

// postVideoButton pairs each accepted press with exactly one release.
// Only a new press needs a hit test. PM numbers the secondary button
// before the middle button, regardless of host button order.
func (m *Machine) postVideoButton(button, x, y, modifiers int, down bool) bool {
    const firstButton = 1 // WM_BUTTON1DOWN addresses the primary button.

    if button < firstButton || button > mouseButtons {
        return false
    }

    index := button - firstButton
    release := &m.display.buttons[index]
    flags := (modifiers & keyModifiers) << wordBits

    if !down {
        if release[0] == nullHandle {
            return false
        }

        release[2], release[3] = m.clientPoint(x, y), flags

        return m.releaseVideoButton(release)
    }

    size := m.sizes[m.clientHWND]

    if release[0] != nullHandle || !m.VideoInput() || m.windows.inputDisabled || m.Busy() ||
        x < 0 || x >= size[0] || y < 0 || y >= size[1] {
        return false
    }

    messages := [mouseButtons]pair{
        {wmButton1Down, wmButton1Up},
        {wmButton2Down, wmButton2Up},
        {wmButton3Down, wmButton3Up},
    }
    point := m.clientPoint(x, y)

    *release = event{m.clientHWND, messages[index][1], point, flags}

    m.post(event{m.clientHWND, messages[index][0], point, flags})

    return true
}

// releaseVideoButton queues the matching up message if its client survives.
func (m *Machine) releaseVideoButton(release *event) bool {
    msg := *release
    *release = event{}

    if msg[0] == nullHandle || !m.liveWindow(msg[0]) {
        return false
    }

    m.post(msg)

    return true
}

// releaseVideoInput queues simultaneous key and mouse releases in stable
// order before focus can move to a dialog or another application.
func (m *Machine) releaseVideoInput() bool {
    posted := false

    for _, scan := range slices.Sorted(maps.Keys(m.display.held)) {
        posted = m.releaseScan(scan, noModifiers) || posted
    }

    for i := range m.display.buttons {
        posted = m.releaseVideoButton(&m.display.buttons[i]) || posted
    }

    return posted
}

// ReleaseKeys releases all held video inputs when the host loses focus.
func (m *Machine) ReleaseKeys() error {
    if m.releaseVideoInput() && !m.Busy() {
        return m.Run()
    }

    return nil
}
