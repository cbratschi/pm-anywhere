package pm

import (
    "io"
    "net"
    "sync"
    "testing"
)

// TestSocketSelect checks the legacy EMX array ABI with a real asynchronous
// connect. A partial read must retain the rest of the first readiness probe.
func TestSocketSelect(t *testing.T) {
    const (
        flag       = rasterPage + socketAddrBytes
        length     = flag + dwordBytes
        descriptor = length + dwordBytes
        buffer     = descriptor + 2 * dwordBytes // One read slot and one write slot.
        ready      = 1                         // Exactly one ready descriptor.
        single     = 1                         // One entry in the selected array.
        none       = 0                         // No entries in this array.
        poll       = 0                         // Return immediately.
        indefinite = 0xffffffff                // Signed LONG timeout of -1.
        omitted    = 0xffffffff                // Unready entry on return.
        enabled    = 1                         // FIONBIO on.
        prefix     = "abc"
        suffix     = "defgh"
        data       = prefix + suffix
    )

    release := make(chan struct{})
    send := sync.OnceFunc(func() {
        close(release)
    })

    m, fd := socketFixture(t, socketStream, true, func(conn net.Conn) {
        <-release

        io.WriteString(conn, data)
    })

    t.Cleanup(send)

    m.words(flag, enabled, dwordBytes, fd, fd)

    if callOrdinal(t, m, "SO32DLL.8", fd, ioNonblocking, flag, dwordBytes) != rcOK ||
        callOrdinal(t, m, "SO32DLL.3", fd, rasterPage, socketAddrBytes) != socketError ||
        m.socketErrno(params{}) != soceInProgress {
        t.Fatal("did not start a nonblocking connection")
    }

    if socketOrdinal(t, m, "SO32DLL.12", descriptor, none, single, none, indefinite) != ready ||
        m.word(descriptor) != fd || m.getSocketOption(params{fd, socketLevel, socketLastError, flag, length}) != rcOK ||
        m.word(flag) != rcOK || m.word(length) != dwordBytes {
        t.Fatal("connection was not writable after select")
    }

    if callOrdinal(t, m, "SO32DLL.12", descriptor, single, single, none, poll) != ready ||
        m.word(descriptor) != omitted || m.word(descriptor + dwordBytes) != fd ||
        callOrdinal(t, m, "SO32DLL.10", fd, buffer, len(data), socketNoFlags) != socketError ||
        m.socketErrno(params{}) != soceWouldBlock {
        t.Fatal("a poll consumed input or marked the wrong slot")
    }

    m.words(descriptor, fd)
    send()

    for _, part := range []string{prefix, suffix, ""} {
        if socketOrdinal(t, m, "SO32DLL.12", descriptor, single, none, none, indefinite) != ready ||
            m.word(descriptor) != fd || m.socketIOCtl(params{fd, ioAvailable, flag, dwordBytes}) != rcOK ||
            m.word(flag) < len(part) {
            t.Fatal("buffered input or EOF was not reported as readable")
        }

        count := callOrdinal(t, m, "SO32DLL.10", fd, buffer, max(len(part), len(prefix)), socketNoFlags)

        if count != len(part) || string(m.read(buffer, count)) != part {
            t.Fatalf("expected %q, got %d bytes", part, count)
        }
    }
}

// TestSocketSelectReuse parks a select, releases its descriptor and creates
// a different socket with the same number before the original thread wakes.
func TestSocketSelectReuse(t *testing.T) {
    const (
        single     = 1          // Read array length.
        none       = 0          // No write or exception slots.
        indefinite = 0xffffffff // Signed LONG timeout of -1.
    )

    m := newAPIMachine(t)
    create := []int{socketIPv4, socketStream, socketDefault}
    fd := callOrdinal(t, m, "TCPIP32.16", create...)
    poll := params{rasterPage, single, none, none, indefinite}

    m.words(rasterPage, fd)

    if m.arraySelect(poll) != wait || !m.NetworkWaiting() || m.closeSocket(params{fd}) != rcOK ||
        callOrdinal(t, m, "TCPIP32.16", create...) != fd || m.arraySelect(poll) != socketError ||
        m.socketErrno(params{}) != soceNotSocket || m.NetworkWaiting() {
        t.Fatal("descriptor reuse completed an earlier select")
    }
}
