package pm

// kbdFlushBuffer removes unread keys without canceling a line edit.
func (m *Machine) kbdFlushBuffer(a farArgs) int {
    if a.popWord() != nullHandle {
        return rcKeyParameter
    }

    m.console.key, m.console.keys = noQueuedKey, nil

    return rcOK
}

// kbdStringIn collects a CP850 line at a Pascal STRINGINBUF boundary.
// In ASCII mode the turnaround byte is stored but excluded from cchIn.
// Binary reads return complete key packets, including extended scan codes.
func (m *Machine) kbdStringIn(a farArgs) int {
    const recordBytes = 2 * wordBytes // STRINGINBUF.cb and cchIn.

    if a.popWord() != nullHandle {
        return rcKeyParameter
    }

    mode := a.popWord()
    info, out := m.popPointer(&a), m.popPointer(&a)

    if mode != kbdWait && mode != kbdNoWait {
        return rcKeyInvalidWait
    }

    if !m.guestBuffer(info, recordBytes, dataPermissions) {
        return rcKeyParameter
    }

    limit := int(le.Uint16(m.read(info, wordBytes)))
    t := m.console

    if limit == 0 || len(t.line) >= limit || !m.guestBuffer(out, limit, writeAccess) {
        return rcKeyParameter
    }

    if t.key == noQueuedKey {
        if mode == kbdNoWait {
            m.putShort(info + wordBytes, 0)

            return rcOK
        }

        return m.waitForInput(keyboardWait)
    }

    if m.workerID == mainThreadID {
        t.reading = false
    }

    ended := false

    for t.key != noQueuedKey && len(t.line) < limit && !ended {
        var rc int

        ended, rc = m.consumeLineKey(limit)

        if rc != rcOK {
            return rc
        }
    }

    if mode == kbdWait && !ended && len(t.line) < limit {
        return m.waitForInput(keyboardWait)
    }

    count := len(t.line)

    if ended && t.keyStatus[maskOffset] & binaryInput == 0 {
        count--
    }

    m.write(out, t.line)
    m.putShort(info + wordBytes, count)

    t.line = nil

    return rcOK
}

// consumeLineKey processes one complete keyboard packet and reports a line
// turnaround or a binary read. Keep a two-byte scan pair together on retry.
func (m *Machine) consumeLineKey(limit int) (bool, int) {
    const extendedKey = 0xe0 // Enhanced keyboard prefix.

    t := m.console
    mask := t.keyStatus[maskOffset]
    ascii := mask & binaryInput == 0
    ch := byte(t.key)
    packet := []byte{ch}

    if ch == noCharacter || ch == extendedKey {
        packet = append(packet, byte(t.key >> byteBits))
    }

    if len(t.line) + len(packet) > limit {
        return false, rcKeyInvalidLength
    }

    t.consumeKey()

    if ascii && ch == '\b' {
        if len(t.line) > 0 {
            t.line = t.line[:len(t.line) - 1]

            if mask & echoOn != 0 {
                m.videoTTY([]byte("\b \b"))
            }
        }

        return false, rcOK
    }

    t.line = append(t.line, packet...)

    if mask & echoOn != 0 && len(packet) == 1 {
        m.videoTTY(packet)
    }

    return !ascii || ch == t.keyStatus[enterOffset], rcOK
}
