package pm

// pipeHeaderBytes is the hidden USHORT preceding each message. The
// AVAILDATA.cbpipe count includes these bytes even for a byte-mode reader.
const pipeHeaderBytes = wordBytes

// bufferedPipeBytes includes the unconsumed message headers.
func (s *pipe) bufferedPipeBytes() int {
    return len(s.data) + len(s.named.messages) * pipeHeaderBytes
}

// pipeSpace returns the remaining byte capacity in the peer's input queue.
// Unspecified sizes use the session's bounded stream capacity.
func (s *pipe) pipeSpace() int {
    size := s.named.inbound

    if s.serverEnd() {
        size = s.named.outbound
    }

    if size == 0 {
        size = pipeMaxBuffer
    }

    return max(0, size - s.named.peer.bufferedPipeBytes())
}

// writablePipe reports whether a write can make progress. Byte pipes can
// transfer a prefix. A blocking message larger than the preferred buffer
// can use an empty queue up to the OS/2 message-length limit.
func (s *pipe) writablePipe(size int) bool {
    room := s.pipeSpace()

    if s.named.mode & pipeTypeMessage == 0 {
        return room > 0
    }

    return room >= pipeHeaderBytes + size ||
        s.named.mode & pipeNoWait == 0 && len(s.named.peer.data) == 0
}

// writeNamedPipe transmits to the other endpoint only. All payloads are
// copied from guest memory before publication to a suspended receiver.
func (m *Machine) writeNamedPipe(s *pipe, p params) int {
    end := s.named
    count := p[2]
    message := end.mode & pipeTypeMessage != 0

    if end.access & openAccessMask == openAccessReadOnly {
        return rcAccessDenied
    }

    if end.state == pipeClosing {
        return rcBrokenPipe
    }

    if end.state != pipeConnected {
        return rcPipeNotConnected
    }

    if message && (count == 0 || count > wordMask) {
        return rcInvalidParameter
    }

    if !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if count == 0 {
        m.words(p[3], 0)

        return rcOK
    }

    if !s.writablePipe(count) {
        if end.mode & pipeNoWait != 0 {
            m.words(p[3], 0)

            return rcOK
        }

        return m.blockPipe(pipeRequest{operation: pipeWrite, endpoint: s, handle: p[0], size: count})
    }

    if !message {
        count = min(count, s.pipeSpace())
    }

    if !m.guestBuffer(p[1], count, readAccess) {
        return rcInvalidAddress
    }

    peer := end.peer
    peer.data = append(peer.data, m.read(p[1], count)...)

    if message {
        peer.named.messages = append(peer.named.messages, uint16(count))
    }

    m.words(p[3], count)
    m.notifyPipes()

    return rcOK
}

// pipeReadSize limits a transfer to the first message when the receiving
// handle has message-read mode. Peeking never consumes a message header.
func (s *pipe) pipeReadSize(limit int) (int, bool) {
    if s.named.mode & pipeReadMessage != 0 && len(s.named.messages) != 0 {
        first := int(s.named.messages[0])

        return min(limit, first), limit < first
    }

    return min(limit, len(s.data)), false
}

// consumePipe removes exactly the copied bytes and maintains lengths for
// subsequent mode changes, including byte reads spanning several messages.
func (s *pipe) consumePipe(count int) {
    s.data = s.data[count:]

    for count > 0 && len(s.named.messages) > 0 {
        size := int(s.named.messages[0])

        if count < size {
            s.named.messages[0] -= uint16(count)

            break
        }

        count -= size
        s.named.messages = s.named.messages[1:]
    }
}

// readNamedPipe reads bytes queued for this endpoint and reports any
// remaining partial message. A closed peer leaves its queued bytes readable.
func (m *Machine) readNamedPipe(s *pipe, p params) int {
    if s.named.access & openAccessMask == openAccessWriteOnly {
        return rcAccessDenied
    }

    if !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if len(s.data) == 0 && p[2] != 0 {
        switch s.named.state {
            case pipeClosing:
                m.words(p[3], 0)

                return rcOK

            case pipeConnected:
                if s.named.mode & pipeNoWait != 0 {
                    m.words(p[3], 0)

                    return rcNoData
                }

                return m.blockPipe(pipeRequest{operation: pipeRead, endpoint: s, handle: p[0], actual: p[3]})

            default:
                return rcPipeNotConnected
        }
    }

    count, more := s.pipeReadSize(p[2])

    if count > 0 && !m.guestBuffer(p[1], count, writeAccess) {
        return rcInvalidAddress
    }

    m.write(p[1], s.data[:count])
    m.words(p[3], count)
    s.consumePipe(count)
    m.notifyPipes()

    if more {
        return rcMoreData
    }

    return rcOK
}

// peekNamedPipe copies a prefix without consuming it. AVAILDATA contains
// two little-endian USHORTs followed by a separately addressed ULONG state.
func (m *Machine) peekNamedPipe(s *pipe, p params) int {
    if s.named.access & openAccessMask == openAccessWriteOnly {
        return rcAccessDenied
    }

    count, _ := s.pipeReadSize(p[2])

    if count > 0 && !m.guestBuffer(p[1], count, writeAccess) ||
        !m.guestBuffer(p[3], dwordBytes, writeAccess) ||
        !m.guestBuffer(p[4], dwordBytes, writeAccess) ||
        !m.guestBuffer(p[5], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    available := min(wordMask, s.bufferedPipeBytes())

    if len(s.named.messages) != 0 {
        available |= int(s.named.messages[0]) << wordBits
    }

    m.write(p[1], s.data[:count])
    m.words(p[3], count)
    m.words(p[4], available)
    m.words(p[5], s.named.state)

    return rcOK
}
