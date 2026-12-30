package pm

import (
    "time"

    "golang.org/x/text/encoding/charmap"
)

// dosQueryNPHState returns the endpoint's access-independent pipe mode.
func (m *Machine) dosQueryNPHState(p params) int {
    s := m.pipes[p[0]]

    if s == nil || s.named == nil {
        return rcBadPipe
    }

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    m.words(p[1], s.named.mode)

    return rcOK
}

// dosSetNPHState replaces only the blocking and read modes. Duplicated
// handles share the change. A thread waiting on I/O keeps its blocking mode.
func (m *Machine) dosSetNPHState(p params) int {
    s := m.pipes[p[0]]

    if s == nil || s.named == nil {
        return rcBadPipe
    }

    mode := p[1]

    if mode &^ pipeMutable != 0 || mode & pipeReadMessage != 0 && s.named.mode & pipeTypeMessage == 0 {
        return rcInvalidParameter
    }

    if mode & pipeNoWait != 0 && s.named.mode & pipeNoWait == 0 {
        //the initial thread retries its import outside the worker queues
        if r := m.mainPipe; r != nil && r.endpoint == s && m.pipeResult(r, time.Now()) == wait {
            return rcPipeBusy
        }

        for _, w := range m.blocked {
            if w.pipe != nil && w.pipe.endpoint == s {
                return rcPipeBusy
            }
        }
    }

    s.named.mode = s.named.mode &^ pipeMutable | mode

    return rcOK
}

// dosQueryNPipeInfo returns a packed PIPEINFO or the local client's null
// network ID. A short buffer receives the prefix that fits before overflow.
func (m *Machine) dosQueryNPipeInfo(p params) int {
    const (
        pipeInfoLevel = 1                     // PIPEINFO
        clientIDLevel = 2                     // LAN client ID, zero for private pipes.
        outOffset     = 0                     // cbOut, USHORT
        inOffset      = outOffset + wordBytes // cbIn, USHORT
        maxOffset     = inOffset + wordBytes  // cbMaxInst, BYTE
        currentOffset = maxOffset + 1         // cbCurInst, BYTE
        lengthOffset  = currentOffset + 1     // cbName, BYTE
        nameOffset    = lengthOffset + 1      // szName, ASCIIZ
    )

    s := m.pipes[p[0]]

    if s == nil || s.named == nil {
        return rcBadPipe
    }

    var data []byte

    switch p[1] {
        case pipeInfoLevel:
            name, err := charmap.CodePage850.NewEncoder().Bytes([]byte(s.name))

            if err != nil {
                return rcInvalidName
            }

            _, count := m.pipeServers(s.name)
            data = make([]byte, nameOffset)

            le.PutUint16(data[outOffset:], uint16(min(s.named.outbound, wordMask)))
            le.PutUint16(data[inOffset:], uint16(min(s.named.inbound, wordMask)))

            data[maxOffset] = byte(s.named.mode & pipeInstanceMask)
            data[currentOffset] = byte(count)

            if len(name) <= byteMask {
                data[lengthOffset] = byte(len(name))
            }

            data = append(data, name...)
            data = append(data, stringTerminator)

        case clientIDLevel:
            data = make([]byte, dwordBytes)

        default:
            return rcInvalidLevel
    }

    n := min(len(data), p[3])

    if n > 0 && !m.guestBuffer(p[2], n, writeAccess) {
        return rcInvalidAddress
    }

    m.write(p[2], data[:n])

    if n != len(data) {
        return rcBufferOverflow
    }

    return rcOK
}
