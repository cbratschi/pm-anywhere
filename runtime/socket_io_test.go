package pm

import (
    "bytes"
    "context"
    "errors"
    "io"
    "net"
    "net/netip"
    "testing"
    "testing/synctest"
    "time"
)

// socketFixture creates a process with one controlled peer and an
// independent descriptor. The legacy and current addresses share a port.
func socketFixture(t *testing.T, kind int, legacy bool, serve func(net.Conn)) (*Machine, int) {
    t.Helper()

    m := newAPIMachine(t)
    network := "tcp4"

    if kind == socketDatagram {
        network = "udp4"
    }

    m.network.transport = socketPeer{name: socketTestHost, network: network, port: echoPort, serve: serve}

    t.Cleanup(m.network.close)

    endpoint := netip.AddrPortFrom(netip.MustParseAddr(socketTestIP), echoPort)
    address := socketAddress(endpoint, legacy)

    m.write(rasterPage, address)

    fd := callOrdinal(t, m, "TCPIP32.16", socketIPv4, kind, socketDefault)

    if fd < firstSocket {
        t.Fatal("socket creation failed", m.socketErrno(params{}))
    }

    return m, fd
}

// TestSocketDatagram checks advertised and actual buffer sizes, truncation
// of the caller's source record and old and new sockaddr family layouts.
func TestSocketDatagram(t *testing.T) {
    const (
        payload = "datagram"
        buffer  = rasterPage + socketAddrBytes
        length  = buffer + len(payload)
        source  = length + dwordBytes
        prefix  = 8    // Family, port and address without sin_zero.
        guard   = 0x5a // Detect any write beyond the guest's short buffer.
    )

    for _, module := range []string{"TCPIP32", "SO32DLL"} {
        t.Run(module, func(t *testing.T) {
            legacy := module == "SO32DLL"
            m, fd := socketFixture(t, socketDatagram, legacy, func(conn net.Conn) {
                data := make([]byte, len(payload))

                if _, err := io.ReadFull(conn, data); err == nil {
                    conn.Write(data)
                }
            })
            want := []byte{16, 2, 0, 7, 192, 0, 2, 19, guard} // OS/2 sockaddr_in, 192.0.2.19:7.

            if legacy {
                want[0], want[1] = socketIPv4, 0
            }

            m.write(rasterPage, want[:prefix])
            m.write(buffer, []byte(payload))
            m.words(length, prefix)
            m.write(source, bytes.Repeat([]byte{guard}, socketAddrBytes))

            sent := socketOrdinal(t, m, module + ".14", fd, buffer, len(payload), socketNoFlags, rasterPage, socketAddrBytes)

            if sent != len(payload) {
                t.Fatalf("sendto returned %d, error %d", sent, m.socketErrno(params{}))
            }

            m.write(buffer, make([]byte, len(payload)))

            got := socketOrdinal(t, m, module + ".11", fd, buffer, len(payload), socketNoFlags, source, length)

            if got != len(payload) || string(m.read(buffer, got)) != payload ||
                m.word(length) != prefix || !bytes.Equal(m.read(source, len(want)), want) {
                t.Fatalf("recvfrom returned %d with address %x", got, m.read(source, len(want)))
            }
        })
    }
}

// TestSocketQueuedCancellation parks a second reader behind a live read.
// Cancellation must wake only the queued reader without advancing time.
func TestSocketQueuedCancellation(t *testing.T) {
    synctest.Test(t, func(t *testing.T) {
        const payload = "first reader"

        client, peer := net.Pipe()

        defer client.Close()
        defer peer.Close()

        slot := make(chan struct{}, directionSlots)
        read := func(ctx context.Context, data []byte) <-chan error {
            done := make(chan error, peerResultCapacity)

            go func() {
                _, err := socketTransfer(ctx, slot, client.SetReadDeadline, client.Read, data)

                done <- err
            }()

            return done
        }
        data := make([]byte, len(payload))
        first := read(t.Context(), data)

        synctest.Wait()

        ctx, cancel := context.WithCancel(t.Context())
        second := read(ctx, make([]byte, len(payload)))

        synctest.Wait()
        cancel()
        synctest.Wait()

        select {
        case err := <-second:
            if !errors.Is(err, context.Canceled) {
                t.Fatalf("canceled reader returned %v", err)
            }

        default:
            t.Fatal("canceled reader still queued")
        }

        if _, err := peer.Write([]byte(payload)); err != nil {
            t.Fatal(err)
        }

        if err := <-first; err != nil || string(data) != payload {
            t.Fatalf("first read returned %q: %v", data, err)
        }
    })
}

// TestSocketCloseDuringRead ensures a new descriptor with the same number
// cannot inherit a pending response, error or thread's result page.
func TestSocketCloseDuringRead(t *testing.T) {
    const (
        readerID = 2 // First worker, distinct from the main thread.
        output   = rasterPage + socketAddrBytes
        marker   = 0x47534e54 // Unchanged guest memory after cancellation.
    )

    closed := make(chan struct{})
    m, fd := socketFixture(t, socketStream, false, func(conn net.Conn) {
        defer close(closed)

        io.Copy(io.Discard, conn)
    })

    if socketOrdinal(t, m, "TCPIP32.3", fd, rasterPage, socketAddrBytes) != rcOK {
        t.Fatal("connect failed")
    }

    m.words(output, marker)

    m.workerID = readerID

    if callOrdinal(t, m, "TCPIP32.10", fd, output, dwordBytes, socketNoFlags) != wait {
        t.Fatal("receive did not block")
    }

    m.workerID = mainThreadID

    if callOrdinal(t, m, "TCPIP32.17", fd) != rcOK ||
        callOrdinal(t, m, "TCPIP32.16", socketIPv4, socketStream, socketDefault) != fd {
        t.Fatal("descriptor was not reusable")
    }

    m.workerID = readerID

    if callOrdinal(t, m, "TCPIP32.10", fd, output, dwordBytes, socketNoFlags) != socketError ||
        m.socketErrno(params{}) != soceInterrupted || m.word(output) != marker {
        t.Fatal("stale receive completed after soclose")
    }

    m.workerID = mainThreadID

    if m.socketErrno(params{}) != rcOK || m.network.sockets[fd].conn != nil || len(m.network.pending) != 0 {
        t.Fatal("the replacement socket or another thread inherited state")
    }

    select {
    case <-closed:

    case <-time.After(socketTestTimeout):
        t.Fatal("the host connection remained open")
    }
}

// TestSocketRechecksOutput frees the guest buffer before a reply. The
// continuation must report SOCEFAULT without touching unmapped storage.
func TestSocketRechecksOutput(t *testing.T) {
    const reply = "finished"

    m, fd := socketFixture(t, socketStream, false, func(conn net.Conn) {
        io.WriteString(conn, reply)
    })

    if socketOrdinal(t, m, "TCPIP32.3", fd, rasterPage, socketAddrBytes) != rcOK {
        t.Fatal("connect failed")
    }

    buffer := m.allocatePMBlock(page)

    if buffer == nullPointer ||
        callOrdinal(t, m, "TCPIP32.10", fd, buffer, len(reply), socketNoFlags) != wait ||
        !m.NetworkWaiting() || m.WakeDelay() == noWake {
        t.Fatal("expected a resumable guest read")
    }

    if m.freePages(buffer) != rcOK {
        t.Fatal("could not release pending buffer")
    }

    if socketOrdinal(t, m, "TCPIP32.10", fd, buffer, len(reply), socketNoFlags) != socketError ||
        m.socketErrno(params{}) != soceFault || m.NetworkWaiting() {
        t.Fatal("accepted a freed buffer")
    }
}

// TestSocketLimits bounds guest and host resources independently of input
// sizes. Invalid arguments must not begin an operation.
func TestSocketLimits(t *testing.T) {
    const (
        badLength = -1 // Signed OS/2 socket length, zero-extended by 64-bit hosts.
        lastByte  = rasterPage + page - 1
    )

    m := newAPIMachine(t)

    t.Cleanup(m.network.close)

    for range maxSockets {
        if callOrdinal(t, m, "SO32DLL.16", socketIPv4, socketDatagram, socketUDP) < firstSocket {
            t.Fatal("unexpectedly exhausted socket table")
        }
    }

    if callOrdinal(t, m, "SO32DLL.16", socketIPv4, socketDatagram, socketUDP) != socketError ||
        m.socketErrno(params{}) != soceTooMany {
        t.Fatal("unbounded descriptors")
    }

    if callOrdinal(t, m, "SO32DLL.13", firstSocket, rasterPage, maxDatagram + 1, socketNoFlags) != socketError ||
        m.socketErrno(params{}) != soceMessageSize {
        t.Fatal("accepted an oversized datagram")
    }

    m.words(rasterPage, badLength)

    if callOrdinal(t, m, "SO32DLL.3", firstSocket, lastByte, m.word(rasterPage)) != socketError ||
        m.socketErrno(params{}) != soceInvalid ||
        callOrdinal(t, m, "SO32DLL.3", firstSocket, lastByte, socketAddrBytes) != socketError ||
        m.socketErrno(params{}) != soceFault || m.NetworkWaiting() {
        t.Fatal("accepted an invalid address or length")
    }
}
