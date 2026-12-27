package pm

import "strings"

// pipe is a session-only byte stream between guest handles.
type pipe struct {
    name      string
    data      []byte
    connected bool
    server    int // Owner of the named pipe's server end.
    mode      int // Creation flags returned to the server by DosQueryNPHState.
}

// pipeAPI supports local byte streams and redirection of a guest tool's
// standard output and error. It never creates an operating system pipe.
func (m *Machine) pipeAPI(api string, p params) int {
    if m.pipes == nil {
        m.pipes = map[int]*pipe{}
    }

    h := p[0]
    stream := m.pipes[h]

    switch api {
        case "DosCreatePipe":
            if len(m.pipes) > 14 {
                return rcTooManyOpenFiles
            }

            reader, writer := m.next(), m.next()
            stream = &pipe{name: "anonymous", connected: true}
            m.pipes[reader], m.pipes[writer] = stream, stream

            m.words(p[0], reader)
            m.words(p[1], writer)

        case "DosCreateNPipe", "DosOpen":
            name := strings.ToUpper(m.text(h))

            if !strings.HasPrefix(name, "\\PIPE\\") || len(m.pipes) >= 16 {
                return rcAccessDenied
            }

            var found *pipe

            for _, s := range m.pipes {
                if s.name == name {
                    found = s

                    break
                }
            }

            if api == "DosOpen" {
                if found == nil {
                    return rcFileNotFound
                }

                if found.connected {
                    return rcPipeBusy
                }

                found.connected = true

                m.words(p[2], 1)
            } else {
                if found != nil {
                    return rcPipeBusy
                }

                found = &pipe{name: name, mode: p[3] & 0x85ff}
            }

            id := m.next()
            m.pipes[id] = found

            if api == "DosCreateNPipe" {
                found.server = id
            }

            m.words(p[1], id)

        case "DosQueryNPHState":
            if stream == nil || stream.server == 0 {
                return rcInvalidHandle
            }

            state := stream.mode & 0x4ff

            if h == stream.server {
                state = stream.mode | 0x4000
            }

            m.words(p[1], state)

        case "DosDupHandle":
            target := m.word(p[1])

            if stream == nil && (h != 1 && h != 2) {
                return rcInvalidHandle
            }

            if target == 0xffffffff {
                if len(m.pipes) >= 16 {
                    return rcTooManyOpenFiles
                }

                target = m.next()
            } else if target != 1 && target != 2 {
                return rcInvalidHandle
            }

            if stream == nil {
                stream = &pipe{}
            }

            if stream.name == "" && target <= 2 {
                delete(m.pipes, target)
            } else {
                m.pipes[target] = stream
            }

            m.words(p[1], target)

        case "DosWaitNPipe":
            name := strings.ToUpper(m.text(h))

            for _, candidate := range m.pipes {
                if candidate.server != 0 && candidate.name == name {
                    if candidate.connected {
                        return rcSemTimeout
                    }

                    return 0
                }
            }

            return rcFileNotFound

        case "DosDisconnectNPipe":
            if stream == nil || stream.server != h {
                return rcInvalidHandle
            }

            if !stream.connected {
                return rcPipeNotConnected
            }

            for fd, peer := range m.pipes {
                if peer == stream && fd != h {
                    delete(m.pipes, fd)
                }
            }

            stream.connected = false
            stream.data = nil

        case "DosConnectNPipe":
            if stream == nil {
                return rcInvalidHandle
            }

            if !stream.connected {
                return rcPipeNotConnected
            }

        case "DosPeekNPipe", "DosRead":
            if stream == nil {
                return rcInvalidHandle
            }

            n := min(len(stream.data), p[2])

            m.write(p[1], stream.data[:n])
            m.words(p[3], n)

            if api == "DosRead" {
                stream.data = stream.data[n:]
            } else {
                m.words(p[4], min(65535, len(stream.data)))

                state := 4

                for fd, peer := range m.pipes {
                    if fd != h && peer == stream {
                        state = 3
                    }
                }

                m.words(p[5], state)
            }

        case "DosWrite":
            if stream == nil {
                return rcInvalidHandle
            }

            if p[2] > 1 << 20 - len(stream.data) {
                return rcDiskFull
            }

            stream.data = append(stream.data, m.read(p[1], p[2])...)

            m.words(p[3], p[2])

        case "DosClose":
            delete(m.pipes, h)

        default:
            return rcInvalidHandle
    }

    return 0
}

// maxPipeHandles bounds active redirections in one guest session.
// Keep pipe data independent of the regular file quota and host pipes.
const (
    maxPipeHandles = 16
    maxPipeBytes   = 1 << 20 // Buffered bytes per stream with no active reader.
)

// pipeTable prepares the session map only when an operation needs a new handle.
func (m *Machine) pipeTable() map[int]*pipe {
    if m.pipes == nil {
        m.pipes = make(map[int]*pipe)
    }

    return m.pipes
}

// dosCreatePipe returns a connected reader and writer on one private stream.
func (m *Machine) dosCreatePipe(p params) int {
    const endpoints = 2 // Both ends need a process-local handle.

    if len(m.pipes) > maxPipeHandles - endpoints {
        return rcTooManyOpenFiles
    }

    reader, writer := m.next(), m.next()
    stream := &pipe{name: "anonymous", connected: true}
    table := m.pipeTable()
    table[reader], table[writer] = stream, stream

    m.words(p[0], reader)
    m.words(p[1], writer)

    return rcOK
}

// dosCreateNPipe creates the server end of a named guest pipe for an assigned child.
func (m *Machine) dosCreateNPipe(p params) int {
    //only sessions with an explicitly assigned child can create named pipes
    if m.Child == nil {
        return rcAccessDenied
    }

    return m.openNamedPipe(m.text(p[0]), p, true)
}

// pipeInstanceMask and the other NP_* masks separate the instance count,
// transfer mode and blocking behavior in an OS/2 named pipe state word.
const (
    pipeInstanceMask = 0x00ff // NP_ICOUNT
    pipeReadMessage  = 0x0100 // NP_READMODE_MESSAGE
    pipeTypeMessage  = 0x0400 // NP_TYPE_MESSAGE
    pipeNoWait       = 0x8000 // NP_NOWAIT
)

// openNamedPipe connects to a session pipe or reserves its server handle. An existing
// server can have only one connected client.
func (m *Machine) openNamedPipe(path string, p params, create bool) int {
    const serverMode = pipeNoWait | pipeReadMessage | pipeTypeMessage | pipeInstanceMask

    name := strings.ToUpper(path)

    if !strings.HasPrefix(name, "\\PIPE\\") || len(m.pipes) >= maxPipeHandles {
        return rcAccessDenied
    }

    var found *pipe

    for _, s := range m.pipes {
        if s.name == name {
            found = s

            break
        }
    }

    if !create {
        if found == nil {
            return rcFileNotFound
        }

        if found.connected {
            return rcPipeBusy
        }

        found.connected = true

        m.words(p[2], fileExisted)
    } else {
        if found != nil {
            return rcPipeBusy
        }

        found = &pipe{name: name, mode: p[3] & serverMode}
    }

    id := m.next()
    m.pipeTable()[id] = found

    if create {
        found.server = id
    }

    m.words(p[1], id)

    return rcOK
}

// dosQueryNPHState writes the mode visible to this end of a named pipe.
func (m *Machine) dosQueryNPHState(p params) int {
    const (
        clientMode = pipeTypeMessage | pipeInstanceMask // The client inherits the type and instance count.
        serverEnd  = 0x4000                             // NP_END_SERVER
    )

    h := p[0]
    stream := m.pipes[h]

    if stream == nil || stream.server == nullHandle {
        return rcInvalidHandle
    }

    state := stream.mode & clientMode

    if h == stream.server {
        state = stream.mode | serverEnd
    }

    m.words(p[1], state)

    return rcOK
}

// dosDupHandle duplicates a stream or restores a guest standard output handle.
func (m *Machine) dosDupHandle(p params) int {
    const newHandle = 0xffffffff // Request a previously unused handle.

    h := p[0]
    stream := m.pipes[h]
    target := m.word(p[1])

    if stream == nil && (h != stdoutHandle && h != stderrHandle) {
        return rcInvalidHandle
    }

    if target == newHandle {
        if len(m.pipes) >= maxPipeHandles {
            return rcTooManyOpenFiles
        }

        target = m.next()
    } else if target != stdoutHandle && target != stderrHandle {
        return rcInvalidHandle
    }

    if stream == nil {
        stream = &pipe{}
    }

    if stream.name == "" && target < firstFileHandle {
        delete(m.pipes, target)
    } else {
        m.pipeTable()[target] = stream
    }

    m.words(p[1], target)

    return rcOK
}

// dosWaitNPipe reports whether the requested local server is ready to connect.
func (m *Machine) dosWaitNPipe(p params) int {
    name := strings.ToUpper(m.text(p[0]))

    for _, candidate := range m.pipes {
        if candidate.server != nullHandle && candidate.name == name {
            if candidate.connected {
                return rcSemTimeout
            }

            return rcOK
        }
    }

    return rcFileNotFound
}

// dosDisconnectNPipe removes peers and drops buffered data on the server end.
func (m *Machine) dosDisconnectNPipe(p params) int {
    h := p[0]
    stream := m.pipes[h]

    if stream == nil || stream.server != h {
        return rcInvalidHandle
    }

    if !stream.connected {
        return rcPipeNotConnected
    }

    for fd, peer := range m.pipes {
        if peer == stream && fd != h {
            delete(m.pipes, fd)
        }
    }

    stream.connected = false
    stream.data = nil

    return rcOK
}

// dosConnectNPipe checks whether the peer has opened a private pipe.
func (m *Machine) dosConnectNPipe(p params) int {
    stream := m.pipes[p[0]]

    if stream == nil {
        return rcInvalidHandle
    }

    if !stream.connected {
        return rcPipeNotConnected
    }

    return rcOK
}

// dosPeekNPipe copies available bytes and reports the peer state without consuming
// data.
func (m *Machine) dosPeekNPipe(p params) int {
    const (
        connected = 3 // NP_STATE_CONNECTED
        closing   = 4 // NP_STATE_CLOSING
    )

    h := p[0]
    stream := m.pipes[h]

    if stream == nil {
        return rcInvalidHandle
    }

    m.copyPipeData(stream, p)
    m.words(p[4], min(wordMask, len(stream.data)))

    state := closing

    for fd, peer := range m.pipes {
        if fd != h && peer == stream {
            state = connected

            break
        }
    }

    m.words(p[5], state)

    return rcOK
}

// copyPipeData copies the requested prefix and reports the byte count to both the
// guest and the reader.
func (m *Machine) copyPipeData(stream *pipe, p params) int {
    n := min(len(stream.data), p[2])

    m.write(p[1], stream.data[:n])
    m.words(p[3], n)

    return n
}

// writePipe appends guest bytes to a bounded private stream and reports the transfer
// size.
func (m *Machine) writePipe(stream *pipe, p params) int {
    if p[2] > maxPipeBytes - len(stream.data) {
        return rcDiskFull
    }

    stream.data = append(stream.data, m.read(p[1], p[2])...)

    m.words(p[3], p[2])

    return rcOK
}
