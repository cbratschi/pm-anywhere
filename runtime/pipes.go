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

// pipeInstanceMask and the other NP_* masks separate the instance count,
// transfer mode and blocking behavior in an OS/2 named pipe state word.
const (
    pipeInstanceMask = 0x00ff // NP_ICOUNT
    pipeReadMessage  = 0x0100 // NP_READMODE_MESSAGE
    pipeTypeMessage  = 0x0400 // NP_TYPE_MESSAGE
    pipeNoWait       = 0x8000 // NP_NOWAIT
)
