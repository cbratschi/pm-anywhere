package pm

// pipe holds one incoming byte stream. Named endpoints have separate
// buffers, so a duplex client can never consume its own request.
type pipe struct {
    name  string
    data  []byte
    named *pipeEnd // Nil for anonymous redirections and saved standard handles.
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

    reader := m.availableHandle(firstFileHandle)
    writer := m.availableHandle(reader + 1)

    if reader == nullHandle || writer == nullHandle {
        return rcTooManyOpenFiles
    }

    stream := &pipe{name: "anonymous"}
    table := m.pipeTable()
    table[reader], table[writer] = stream, stream

    m.words(p[0], reader)
    m.words(p[1], writer)

    return rcOK
}

// dosDupHandle duplicates a stream or restores a guest standard output handle.
func (m *Machine) dosDupHandle(p params) int {
    const newHandle = 0xffffffff // Request a previously unused handle.

    h := p[0]
    stream, reserved := m.pipes[h]
    target := m.word(p[1])

    if stream == nil && (reserved || h != stdoutHandle && h != stderrHandle) {
        return rcInvalidHandle
    }

    if target == newHandle {
        if len(m.pipes) >= maxPipeHandles {
            return rcTooManyOpenFiles
        }

        target = m.availableHandle(firstFileHandle)

        if target == nullHandle {
            return rcTooManyOpenFiles
        }
    } else if target != stdoutHandle && target != stderrHandle {
        return rcInvalidHandle
    }

    if stream == nil {
        stream = &pipe{}
    }

    if _, exists := m.pipes[target]; !exists && len(m.pipes) >= maxPipeHandles && stream.name != "" {
        return rcTooManyOpenFiles
    }

    if old := m.pipes[target]; old != stream {
        if old != nil {
            m.closePipe(target, old)
        }

        if stream.named != nil {
            stream.named.refs++
        }
    }

    if stream.name == "" && target < firstFileHandle {
        delete(m.pipes, target)
    } else {
        m.pipeTable()[target] = stream
    }

    if mode, set := m.process.fileModes[h]; set {
        m.process.fileModes[target] = mode
    } else {
        delete(m.process.fileModes, target)
    }

    m.words(p[1], target)

    return rcOK
}

// dosPeekNPipe copies available bytes and reports the peer state without consuming
// data.
func (m *Machine) dosPeekNPipe(p params) int {
    h := p[0]
    stream := m.pipes[h]

    if stream == nil {
        return rcBadPipe
    }

    if stream.named != nil {
        return m.peekNamedPipe(stream, p)
    }

    m.copyPipeData(stream, p)
    m.words(p[4], min(wordMask, len(stream.data)))

    state := pipeClosing

    for fd, peer := range m.pipes {
        if fd != h && peer == stream {
            state = pipeConnected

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
