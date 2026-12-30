package pm

import (
    "strings"
    "time"
)

// pipeInstanceMask and the other pipe fields come from Toolkit BSEDOS.H.
// The server and client use independent blocking and read modes.
const (
    pipeInstanceMask   = 0x00ff                       // NP_ICOUNT
    pipeReadMessage    = 0x0100                       // NP_READMODE_MESSAGE
    pipeTypeMessage    = 0x0400                       // NP_TYPE_MESSAGE
    pipeServer         = 0x4000                       // NP_END_SERVER
    pipeNoWait         = 0x8000                       // NP_NOWAIT
    pipeMutable        = pipeReadMessage | pipeNoWait // DosSetNPHState
    pipeDisconnected   = 1                            // NP_STATE_DISCONNECTED
    pipeListening      = 2                            // NP_STATE_LISTENING
    pipeConnected      = 3                            // NP_STATE_CONNECTED
    pipeClosing        = 4                            // NP_STATE_CLOSING
    pipeNoInherit      = 0x0080                       // NP_NOINHERIT
    pipeThrough        = 0x4000                       // NP_NOWRITEBEHIND
    pipeInitialRef     = 1                            // The creating or opening handle owns the first reference.
    pipePrefix         = "/PIPE/"                     // Use the virtual drive's internal separators.
    pipeMaxBuffer      = 1 << wordBits                // Toolkit CP3 named pipe size limit in bytes.
    pipeDefaultTimeout = 50 * time.Millisecond        // DosCreateNPipe msec of zero.
)

// pipeEnd records one named endpoint in the opening process. Duplicates
// share this state. The receiver stores message lengths independently of
// the unframed data so byte-mode reads may span several messages.
type pipeEnd struct {
    watch    pipeWatch // Optional DosSetNPipeSem registration for this endpoint.
    peer     *pipe
    owner    *Machine // Names are private even when a standard handle is inherited.
    refs     int      // Open handles, including duplicates and inherited redirections.
    state    int
    mode     int           // DosQueryNPHState bits, including maximum instances.
    access   int           // DosOpen access and inheritance flags for this endpoint.
    outbound int           // Server-to-client buffer size in bytes.
    inbound  int           // Client-to-server buffer size in bytes.
    timeout  time.Duration // Default wait specified by the first server.
    messages []uint16      // Unconsumed bytes in each queued message.
}

// localPipeName validates the entire private name before canonicalizing it.
// UNC names and parent components cannot resolve to a local endpoint.
func localPipeName(name string) (string, bool) {
    if len(name) < len(pipePrefix) {
        return "", false
    }

    prefix := strings.ReplaceAll(name[:len(pipePrefix)], "\\", "/")

    if !strings.EqualFold(prefix, pipePrefix) {
        return "", false
    }

    subpath := strings.ReplaceAll(name[len(pipePrefix):], "\\", "/")
    relative, err := treeName(subpath, maxRelativePathUnits - len(pipePrefix))

    if err != nil {
        return "", true
    }

    return strings.ReplaceAll(pipePrefix + relative, "/", "\\"), true
}

// pipeServers counts distinct local instances of a name. Prefer a listening
// instance, then the oldest handle, independently of Go's map iteration.
func (m *Machine) pipeServers(name string) (*pipe, int) {
    var first *pipe
    var handle int

    seen := make(map[*pipe]bool)

    for id, s := range m.pipes {
        if s == nil || s.name != name || !s.serverEnd() || s.named.owner != m {
            continue
        }

        seen[s] = true
        listening := s.named.state == pipeListening

        if first == nil || listening && first.named.state != pipeListening ||
            listening == (first.named.state == pipeListening) && id < handle {
            first, handle = s, id
        }
    }

    return first, len(seen)
}

// serverEnd reports whether the handle denotes a named server endpoint.
func (s *pipe) serverEnd() bool {
    return s != nil && s.named != nil && s.named.mode & pipeServer != 0
}

// dosCreateNPipe creates a disconnected process-private server. The first
// instance fixes the instance limit and timeout for subsequent creations.
func (m *Machine) dosCreateNPipe(p params) int {
    const (
        validOpen = openAccessMask | pipeNoInherit | pipeThrough
        validMode = pipeInstanceMask | pipeTypeMessage | pipeMutable
    )

    name, _ := localPipeName(m.text(p[0]))

    if name == "" {
        return rcPathNotFound
    }

    access, mode := p[2], p[3]

    if access &^ validOpen != 0 || access & openAccessMask > openAccessReadWrite ||
        mode &^ validMode != 0 || mode & (pipeReadMessage | pipeTypeMessage) == pipeReadMessage {
        return rcInvalidParameter
    }

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    first, count := m.pipeServers(name)
    timeout := time.Duration(uint32(p[6])) * time.Millisecond

    if timeout == 0 {
        timeout = pipeDefaultTimeout
    }

    if first != nil {
        limit := first.named.mode & pipeInstanceMask

        if count >= limit {
            return rcPipeBusy
        }

        if (first.named.mode ^ mode) & pipeTypeMessage != 0 ||
            (first.named.access ^ access) & openAccessMask != 0 {
            return rcInvalidParameter
        }

        mode = mode &^ pipeInstanceMask | limit
        timeout = first.named.timeout
    }

    if mode & pipeInstanceMask == 0 {
        return rcInvalidParameter
    }

    if len(m.pipes) >= maxPipeHandles || p[4] > pipeMaxBuffer || p[5] > pipeMaxBuffer {
        return rcNotEnoughMemory
    }

    id := m.availableHandle(firstFileHandle)

    if id == nullHandle {
        return rcTooManyOpenFiles
    }

    end := &pipeEnd{
        owner:    m,
        refs:     pipeInitialRef,
        state:    pipeDisconnected,
        mode:     mode | pipeServer,
        access:   access,
        outbound: p[4],
        inbound:  p[5],
        timeout:  timeout,
    }

    m.pipeTable()[id] = &pipe{name: name, named: end}

    m.words(p[1], id)

    return rcOK
}

// openNamedPipe connects a private client only to a listening server. A
// client opens in blocking byte-read mode, even on a message-type pipe.
func (m *Machine) openNamedPipe(name string, p params) int {
    if name == "" {
        return rcBadPipe
    }

    server, _ := m.pipeServers(name)

    if server == nil {
        return rcFileNotFound
    }

    end := server.named

    if end.state != pipeListening {
        return rcPipeBusy
    }

    access := p[6] & openAccessMask

    if access > openAccessReadWrite {
        return rcInvalidAccess
    }

    if p[5] != openActionOpenIfExists ||
        end.access & openAccessMask == openAccessReadOnly && access != openAccessWriteOnly ||
        end.access & openAccessMask == openAccessWriteOnly && access != openAccessReadOnly {
        return rcAccessDenied
    }

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) || !m.guestBuffer(p[2], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if len(m.pipes) >= maxPipeHandles {
        return rcTooManyOpenFiles
    }

    id := m.availableHandle(firstFileHandle)

    if id == nullHandle {
        return rcTooManyOpenFiles
    }

    client := &pipeEnd{
        owner:    m,
        refs:     pipeInitialRef,
        state:    pipeConnected,
        mode:     end.mode & (pipeTypeMessage | pipeInstanceMask),
        access:   p[6],
        peer:     server,
        outbound: end.outbound,
        inbound:  end.inbound,
    }
    end.peer = &pipe{name: name, named: client}
    end.state = pipeConnected
    m.pipeTable()[id] = end.peer

    m.words(p[1], id)
    m.words(p[2], fileExisted)
    m.notifyPipes()

    return rcOK
}

// dosConnectNPipe transitions the server to listening before attempting to
// wait. A nonblocking probe keeps listening after ERROR_PIPE_NOT_CONNECTED.
func (m *Machine) dosConnectNPipe(p params) int {
    if result, retry := m.resumePipeControl(pipeConnect); retry {
        return result
    }

    s := m.pipes[p[0]]

    if !s.serverEnd() {
        return rcBadPipe
    }

    switch s.named.state {
        case pipeConnected:
            return rcOK

        case pipeClosing:
            return rcBrokenPipe
    }

    s.named.state = pipeListening

    m.notifyPipes()

    if s.named.mode & pipeNoWait != 0 {
        return rcPipeNotConnected
    }

    return m.blockPipe(pipeRequest{operation: pipeConnect, endpoint: s, handle: p[0]})
}

// dosWaitNPipe waits for any listening instance, without reserving it.
// The initial thread retries its import on a host turn with the same deadline.
func (m *Machine) dosWaitNPipe(p params) int {
    if result, retry := m.resumePipeControl(pipeWaitName); retry {
        return result
    }

    name, _ := localPipeName(m.text(p[0]))

    if name == "" {
        return rcBadPipe
    }

    s, _ := m.pipeServers(name)

    if s == nil {
        return rcFileNotFound
    }

    if s.named.state == pipeListening {
        return rcOK
    }

    var deadline time.Time

    if p[1] != semIndefinite {
        timeout := time.Duration(uint32(p[1])) * time.Millisecond

        if timeout == 0 {
            timeout = s.named.timeout
        }

        deadline = time.Now().Add(timeout)
    }

    return m.blockPipe(pipeRequest{operation: pipeWaitName, name: name, deadline: deadline})
}

// dosDisconnectNPipe acknowledges a closed client or forcibly detaches
// a connected one. Invalidated client slots remain reserved until DosClose.
func (m *Machine) dosDisconnectNPipe(p params) int {
    s := m.pipes[p[0]]

    if !s.serverEnd() {
        return rcBadPipe
    }

    if peer := s.named.peer; peer != nil {
        for handle, candidate := range m.pipes {
            if candidate == peer {
                m.pipes[handle] = nil

                peer.named.refs--
            }
        }

        peer.named.peer = nil
        peer.named.state = pipeClosing
        peer.data, peer.named.messages = nil, nil
    }

    s.named.peer = nil
    s.named.state = pipeDisconnected
    s.data, s.named.messages = nil, nil

    m.notifyPipes()

    return rcOK
}

// closePipe releases one handle. Keep a connection alive while duplicates
// remain, and let the survivor read buffered data before end-of-file.
func (m *Machine) closePipe(handle int, s *pipe) {
    delete(m.pipes, handle)

    if s == nil || s.named == nil {
        return
    }

    defer m.notifyPipes()

    s.named.refs--

    if s.named.refs != 0 {
        return
    }

    if peer := s.named.peer; peer != nil {
        peer.named.peer = nil
        peer.named.state = pipeClosing
        s.named.peer = nil
    }

    s.named.state = pipeClosing
}
