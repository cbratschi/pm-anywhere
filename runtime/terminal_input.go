package pm

import "strings"

// keyboardCall reads and writes the terminal's KBDINFO and one queued key.
// Nonblocking reads return an empty KBDKEYINFO when there is no keystroke.
func (m *Machine) keyboardCall(api string, a farArgs) int {
    device := m.console
    offset := 2

    if api == "KbdCharIn" {
        offset = 4
    }

    out := m.farPointer(a, offset)

    if out == 0 {
        return rcKeyParameter
    }

    switch api {
        case "KbdGetStatus", "KbdSetStatus":
            if le.Uint16(m.read(out, 2)) != 10 {
                return rcKeyInvalidLength
            }

            if api == "KbdGetStatus" {
                status := device.keyStatus

                m.write(out, status[:])
            } else {
                data := m.read(out, 10)
                mask := le.Uint16(data[2:])

                if mask & 3 == 3 {
                    return rcKeyInvalidEchoMask
                }

                if mask & 12 == 12 {
                    return rcKeyInvalidInputMask
                }

                copy(device.keyStatus[:], data)
            }

        case "KbdPeek", "KbdCharIn":
            key := device.key

            if api == "KbdCharIn" {
                if a.word(2) > 1 {
                    return rcKeyInvalidWait
                }

                if key == 0 && a.word(2) == 0 {
                    device.reading = true

                    return wait
                }

                device.reading = false
                device.key = 0
            }

            var packet [10]byte

            if key != 0 {
                packet[0] = byte(key)
                packet[1] = byte(key >> 8)
                packet[2] = 0x40
                packet[4] = byte(key >> 16)
            }

            m.write(out, packet[:])

        default:
            return 1
    }

    return 0
}

// mouseCall handles one private text-mode mouse per terminal. A pending
// event remains queued until MouReadEventQue successfully copies it out.
func (m *Machine) mouseCall(api string, a farArgs) int {
    device := m.console

    if api != "MouOpen" && (!device.mouseOpen || a.word(0) != 1) {
        return rcMouseNoDevice
    }

    switch api {
        case "MouOpen":
            out := m.farPointer(a, 0)

            if out == 0 {
                return rcInvalidParameter
            }

            device.mouseOpen = true
            device.mask = 127
            device.mouseHidden = false

            m.putShort(out, 1)

        case "MouClose":
            device.mouseOpen = false
            device.queued = false

        case "MouRemovePtr":
            device.mouseHidden = true

        case "MouDrawPtr":
            device.mouseHidden = false

        case "MouGetNumButtons":
            m.putShort(m.farPointer(a, 2), 3)

        case "MouGetEventMask":
            m.putShort(m.farPointer(a, 2), device.mask)

        case "MouSetEventMask":
            mask := int(le.Uint16(m.read(m.farPointer(a, 2), 2)))

            if mask &^ 127 != 0 {
                return rcMouseInvalidMask
            }

            device.mask = mask

        case "MouGetNumQueEl":
            n := 0

            if device.queued {
                n = 1
            }

            m.words(m.farPointer(a, 2), n | 1 << 16)

        case "MouGetPtrPos":
            //pass only event bytes to cgo, outside the pointer-bearing terminal
            mouse := device.mouse

            m.write(m.farPointer(a, 2), mouse[6:])

        case "MouReadEventQue":
            block := le.Uint16(m.read(m.farPointer(a, 2), 2))

            if block > 1 {
                return rcMouseInvalidWait
            }

            if !device.queued {
                if block == 1 && m.term != nil {
                    return wait
                }

                return rcMouseNoData
            }

            mouse := device.mouse

            m.write(m.farPointer(a, 6), mouse[:])

            device.queued = false

        default:
            return 1
    }

    return 0
}

// kbdStatusBytes is the KBDINFO size. The keyboard wait flag has the
// opposite meaning from the mouse wait flag in the 16-bit APIs.
const (
    kbdStatusBytes = 10
    kbdKeyBytes    = 10            // KBDKEYINFO including its time field.
    echoOn         = 0x01          // KEYBOARD_ECHO_ON.
    echoOff        = 0x02          // KEYBOARD_ECHO_OFF.
    binaryInput    = 0x04          // KEYBOARD_BINARY_MODE.
    asciiInput     = 0x08          // KEYBOARD_ASCII_MODE.
    maskOffset     = wordBytes     // KBDINFO.fsMask follows cb.
    enterOffset    = 2 * wordBytes // KBDINFO.chTurnAround follows fsMask.
    kbdWait        = 0             // IO_WAIT
    kbdNoWait      = 1             // IO_NOWAIT
    noQueuedKey    = 0             // The session has no character or scan code.
)

// kbdGetStatus copies the private KBDINFO after validating its length.
func (m *Machine) kbdGetStatus(a farArgs) int {
    a.popWord() // HKBD

    out := m.popPointer(&a)

    if out == nullPointer {
        return rcKeyParameter
    }

    if le.Uint16(m.read(out, wordBytes)) != kbdStatusBytes {
        return rcKeyInvalidLength
    }

    status := m.console.keyStatus

    m.write(out, status[:])

    return rcOK
}

// kbdSetStatus updates this terminal's KBDINFO after checking that echo
// and input mode choices are mutually exclusive.
func (m *Machine) kbdSetStatus(a farArgs) int {
    const (
        echoOptions  = echoOn | echoOff
        inputOptions = binaryInput | asciiInput
    )

    a.popWord() // HKBD

    addr := m.popPointer(&a)

    if addr == nullPointer {
        return rcKeyParameter
    }

    if le.Uint16(m.read(addr, wordBytes)) != kbdStatusBytes {
        return rcKeyInvalidLength
    }

    data := m.read(addr, kbdStatusBytes)
    mask := le.Uint16(data[maskOffset:])

    if mask & echoOptions == echoOptions {
        return rcKeyInvalidEchoMask
    }

    if mask & inputOptions == inputOptions {
        return rcKeyInvalidInputMask
    }

    copy(m.console.keyStatus[:], data)

    return rcOK
}

// kbdPeek returns the next KBDKEYINFO without removing it from the queue.
func (m *Machine) kbdPeek(a farArgs) int {
    a.popWord() // HKBD

    out := m.popPointer(&a)

    if out == nullPointer {
        return rcKeyParameter
    }

    m.writeKeyInfo(out, m.console.key)

    return rcOK
}

// kbdCharIn consumes a queued key, suspending a blocking call while empty.
// A nonblocking read returns an empty KBDKEYINFO if there is no keystroke.
func (m *Machine) kbdCharIn(a farArgs) int {
    a.popWord() // HKBD

    mode := a.popWord()
    out := m.popPointer(&a)

    if out == nullPointer {
        return rcKeyParameter
    }

    if mode > kbdNoWait {
        return rcKeyInvalidWait
    }

    key := m.console.key

    if key == noQueuedKey && mode == kbdWait {
        m.console.reading = true

        return wait
    }

    m.console.reading = false
    m.console.key = noQueuedKey

    m.writeKeyInfo(out, key)

    return rcOK
}

// writeKeyInfo writes the same KBDKEYINFO bytes that a monitor receives.
func (m *Machine) writeKeyInfo(out, key int) {
    packet := keyInfo(key)

    m.write(out, packet[:])
}

// keyInfo converts one packed terminal key to a guest KBDKEYINFO. An
// empty queue yields a zeroed record without FINAL_CHAR_IN.
func keyInfo(key int) [kbdKeyBytes]byte {
    const (
        statusOffset   = 2    // KBDKEYINFO.fbStatus follows chChar and chScan.
        stateOffset    = 4    // KBDKEYINFO.fsState, low byte.
        finalCharacter = 0x40 // FINAL_CHAR_IN
    )

    var packet [kbdKeyBytes]byte

    if key != noQueuedKey {
        le.PutUint16(packet[:], uint16(key))

        packet[statusOffset] = finalCharacter
        packet[stateOffset] = byte(key >> wordBits)
    }

    return packet
}

// mouseHandle identifies the one private mouse per terminal. The mask
// admits motion and changes to any of the three virtual buttons.
const (
    mouseHandle     = 1
    mouseMotion     = 0x01 // MOUSE_MOTION without a pressed button.
    mouseLeftDown   = 0x04 // MOUSE_BN1_DOWN.
    mouseRightDown  = 0x10 // MOUSE_BN2_DOWN.
    mouseMiddleDown = 0x40 // MOUSE_BN3_DOWN.
    mouseEventMask  = 0x7f
    mouseButtons    = 3
    mouseQueueSize  = 1 // The terminal retains only the newest event.
)

// mouseTimeOffset and the following offsets describe packed MOUEVENTINFO.
// The timestamp is a ULONG in milliseconds. Row and column are USHORTs.
const (
    mouseTimeOffset   = wordBytes
    mouseRowOffset    = mouseTimeOffset + dwordBytes
    mouseColumnOffset = mouseRowOffset + wordBytes
    mouseEventBytes   = mouseColumnOffset + wordBytes
)

// validMouse checks the Pascal HMOU consumed by a device operation.
func (device *terminal) validMouse(handle int) bool {
    return device.mouseOpen && handle == mouseHandle
}

// mouOpen resets the event mask and returns the private mouse handle.
func (m *Machine) mouOpen(a farArgs) int {
    out := m.popPointer(&a)

    if out == nullPointer {
        return rcInvalidParameter
    }

    m.console.mouseOpen = true
    m.console.mask = mouseEventMask
    m.console.mouseHidden = false

    m.putShort(out, mouseHandle)

    return rcOK
}

// mouClose releases the mouse and drops any pending event.
func (m *Machine) mouClose(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    m.console.mouseOpen = false
    m.console.queued = false

    return rcOK
}

// mouRemovePtr hides the text-mode pointer until the next MouDrawPtr.
func (m *Machine) mouRemovePtr(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    m.console.mouseHidden = true

    return rcOK
}

// mouDrawPtr restores the text-mode pointer for the open mouse.
func (m *Machine) mouDrawPtr(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    m.console.mouseHidden = false

    return rcOK
}

// mouGetNumButtons writes the number of virtual mouse buttons.
func (m *Machine) mouGetNumButtons(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    m.putShort(m.popPointer(&a), mouseButtons)

    return rcOK
}

// mouGetEventMask copies the active event mask to a guest USHORT.
func (m *Machine) mouGetEventMask(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    m.putShort(m.popPointer(&a), m.console.mask)

    return rcOK
}

// mouSetEventMask rejects unsupported bits before updating the device.
func (m *Machine) mouSetEventMask(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    mask := int(le.Uint16(m.read(m.popPointer(&a), wordBytes)))

    if mask &^ mouseEventMask != 0 {
        return rcMouseInvalidMask
    }

    m.console.mask = mask

    return rcOK
}

// mouGetNumQueEl reports the current count and capacity in MOUQUEINFO.
func (m *Machine) mouGetNumQueEl(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    count := 0

    if m.console.queued {
        count = mouseQueueSize
    }

    m.words(m.popPointer(&a), count | mouseQueueSize << wordBits)

    return rcOK
}

// mouGetPtrPos copies the row and column from the most recent mouse packet.
func (m *Machine) mouGetPtrPos(a farArgs) int {
    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    //pass only event bytes to cgo, outside the pointer-bearing terminal
    mouse := m.console.mouse

    m.write(m.popPointer(&a), mouse[mouseRowOffset:])

    return rcOK
}

// mouReadEventQue waits only in an interactive session. A pending event
// remains queued until the call successfully copies it out.
func (m *Machine) mouReadEventQue(a farArgs) int {
    const mouseWait = 1 // MOU_WAIT

    if !m.console.validMouse(a.popWord()) {
        return rcMouseNoDevice
    }

    block := le.Uint16(m.read(m.popPointer(&a), wordBytes))

    if block > mouseWait {
        return rcMouseInvalidWait
    }

    if !m.console.queued {
        if block == mouseWait && m.term != nil {
            return wait
        }

        return rcMouseNoData
    }

    mouse := m.console.mouse

    m.write(m.popPointer(&a), mouse[:])

    m.console.queued = false

    return rcOK
}

// inputMonitor records a guest's registered KBD$ or MOUSE$ monitor. No
// terminal outside this machine can supply input to either buffer.
type inputMonitor struct {
    device string
    buffer int
    packet []byte
}

// monitorCall manages a local device monitor. A short read preserves the
// packet so the guest can retry with a larger output buffer.
func (m *Machine) monitorCall(api string, a farArgs) int {
    mon := &m.console.monitor

    switch api {
        case "DosMonOpen":
            device := strings.ToUpper(m.text(m.farPointer(a, 4)))
            out := m.farPointer(a, 0)

            if device != "KBD$" && device != "MOUSE$" {
                return rcMonitorInvalidDevice
            }

            if mon.device != "" || out == 0 {
                return rcMonitorInvalidParams
            }

            mon.device = device

            m.putShort(out, 1)

        case "DosMonClose":
            if mon.device == "" || a.word(0) != 1 {
                return rcMonitorInvalidHandle
            }

            *mon = inputMonitor{}

        case "DosMonReg":
            if mon.device == "" || a.word(12) != 1 {
                return rcMonitorInvalidHandle
            }

            in, out := m.farPointer(a, 8), m.farPointer(a, 4)

            if in == 0 || out == 0 || in == out || a.word(2) > 2 {
                return rcMonitorInvalidParams
            }

            if le.Uint16(m.read(in, 2)) < 128 || le.Uint16(m.read(out, 2)) < 128 {
                return rcMonitorBufferTooSmall
            }

            mon.buffer = in
            mon.packet = nil

        case "DosMonRead":
            if mon.buffer == 0 || m.farPointer(a, 10) != mon.buffer {
                return rcMonitorInvalidParams
            }

            length := m.farPointer(a, 0)
            dest := m.farPointer(a, 4)

            if length == 0 || dest == 0 || a.word(8) > 1 {
                return rcMonitorInvalidParams
            }

            if len(mon.packet) == 0 {
                if a.word(8) == 0 && m.term != nil {
                    return wait
                }

                m.putShort(length, 0)

                return rcMonitorEmpty
            }

            capacity := int(le.Uint16(m.read(length, 2)))

            m.putShort(length, len(mon.packet))

            if capacity < len(mon.packet) {
                return rcMonitorDataTooLarge
            }

            m.write(dest, mon.packet)

            mon.packet = nil

        default:
            return 1
    }

    return 0
}

// monitorHandle identifies the session's only local device monitor.
const monitorHandle = 1

// dosMonOpen accepts a single keyboard or mouse monitor in this session.
func (m *Machine) dosMonOpen(a farArgs) int {
    out := m.popPointer(&a)
    device := strings.ToUpper(m.text(m.popPointer(&a)))
    mon := &m.console.monitor

    if device != "KBD$" && device != "MOUSE$" {
        return rcMonitorInvalidDevice
    }

    if mon.device != "" || out == nullPointer {
        return rcMonitorInvalidParams
    }

    mon.device = device

    m.putShort(out, monitorHandle)

    return rcOK
}

// dosMonClose releases the monitor and any unconsumed packet.
func (m *Machine) dosMonClose(a farArgs) int {
    mon := &m.console.monitor

    if mon.device == "" || a.popWord() != monitorHandle {
        return rcMonitorInvalidHandle
    }

    *mon = inputMonitor{}

    return rcOK
}

// dosMonReg checks that both device buffers are distinct and large
// enough before registering the input buffer for subsequent reads.
func (m *Machine) dosMonReg(a farArgs) int {
    const (
        lastPosition = 2   // Last supported position in the monitor chain.
        minBuffer    = 128 // OS/2 monitor buffers include a 128-byte header.
    )

    mon := &m.console.monitor

    a.popWord() // Device index.

    position := a.popWord()
    output := m.popPointer(&a)
    input := m.popPointer(&a)

    if mon.device == "" || a.popWord() != monitorHandle {
        return rcMonitorInvalidHandle
    }

    if input == nullPointer || output == nullPointer || input == output || position > lastPosition {
        return rcMonitorInvalidParams
    }

    if le.Uint16(m.read(input, wordBytes)) < minBuffer ||
        le.Uint16(m.read(output, wordBytes)) < minBuffer {
        return rcMonitorBufferTooSmall
    }

    mon.buffer = input
    mon.packet = nil

    return rcOK
}

// monitorWait and monitorNoWait select blocking or immediate DosMonRead behavior.
const (
    monitorWait   = 0 // Wait for the next packet when a terminal is attached.
    monitorNoWait = 1 // Return immediately if the monitor is empty.
)

// dosMonRead copies the current packet. A short read preserves the packet
// so the guest can retry with a larger output buffer.
func (m *Machine) dosMonRead(a farArgs) int {
    mon := &m.console.monitor
    length := m.popPointer(&a)
    dest := m.popPointer(&a)
    mode := a.popWord()

    if mon.buffer == nullPointer || m.popPointer(&a) != mon.buffer {
        return rcMonitorInvalidParams
    }

    if length == nullPointer || dest == nullPointer || mode > monitorNoWait {
        return rcMonitorInvalidParams
    }

    if len(mon.packet) == 0 {
        if mode == monitorWait && m.term != nil {
            return wait
        }

        m.putShort(length, len(mon.packet))

        return rcMonitorEmpty
    }

    capacity := int(le.Uint16(m.read(length, wordBytes)))

    m.putShort(length, len(mon.packet))

    if capacity < len(mon.packet) {
        return rcMonitorDataTooLarge
    }

    m.write(dest, mon.packet)

    mon.packet = nil

    return rcOK
}

// notifyMonitor queues a copy of the latest terminal input between the
// monitor and device flag words. Reading the terminal event is independent.
func (mon *inputMonitor) notifyMonitor(source string, data []byte) {
    if mon.device != source || mon.buffer == nullPointer {
        return
    }

    mon.packet = make([]byte, len(data) + 2 * wordBytes)

    copy(mon.packet[wordBytes:], data)
}
