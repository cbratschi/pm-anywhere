package pm

import (
    "context"
    "errors"
    "fmt"
    "net"
    "os"
    "syscall"
)

// socketError signals a failed call. OS/2 nerrno.h biases user-mode socket
// errors by SOCBASEERR independently of host errno and DOSCALLS return values.
const (
    socketError      = -1 // Failure result for signed socket calls.
    socBaseErr       = 10000
    soceInterrupted  = socBaseErr + 4  // SOCEINTR
    soceAccess       = socBaseErr + 13 // SOCEACCES
    soceFault        = socBaseErr + 14 // SOCEFAULT
    soceInvalid      = socBaseErr + 22 // SOCEINVAL
    soceTooMany      = socBaseErr + 24 // SOCEMFILE
    socePipe         = socBaseErr + 32 // SOCEPIPE
    soceAlready      = socBaseErr + 37 // SOCEALREADY
    soceNotSocket    = socBaseErr + 38 // SOCENOTSOCK
    soceDestination  = socBaseErr + 39 // SOCEDESTADDRREQ
    soceMessageSize  = socBaseErr + 40 // SOCEMSGSIZE
    soceProtocolType = socBaseErr + 41 // SOCEPROTOTYPE
    soceProtocol     = socBaseErr + 43 // SOCEPROTONOSUPPORT
    soceSocketType   = socBaseErr + 44 // SOCESOCKTNOSUPPORT
    soceNotSupported = socBaseErr + 45 // SOCEOPNOTSUPP
    soceFamily       = socBaseErr + 47 // SOCEAFNOSUPPORT
    soceNetwork      = socBaseErr + 51 // SOCENETUNREACH
    soceReset        = socBaseErr + 54 // SOCECONNRESET
    soceNoBuffers    = socBaseErr + 55 // SOCENOBUFS
    soceConnected    = socBaseErr + 56 // SOCEISCONN
    soceNotConnected = socBaseErr + 57 // SOCENOTCONN
    soceTimedOut     = socBaseErr + 60 // SOCETIMEDOUT
    soceRefused      = socBaseErr + 61 // SOCECONNREFUSED
    soceHost         = socBaseErr + 65 // SOCEHOSTUNREACH
)

// socketCode translates host errors without leaking addresses, paths or
// implementation-specific diagnostics into the guest console.
func socketCode(err error) int {
    var networkError net.Error

    switch {
        case err == nil:
            return rcOK

        case errors.Is(err, os.ErrPermission):
            return soceAccess

        case errors.Is(err, context.Canceled), errors.Is(err, net.ErrClosed):
            return soceInterrupted

        case errors.As(err, &networkError) && networkError.Timeout():
            return soceTimedOut

        case errors.Is(err, syscall.ECONNREFUSED):
            return soceRefused

        case errors.Is(err, syscall.ECONNRESET):
            return soceReset

        case errors.Is(err, syscall.EPIPE):
            return socePipe

        case errors.Is(err, syscall.ENETUNREACH):
            return soceNetwork

        default:
            return soceHost
    }
}

// socketFailure records a thread-local error and returns the OS/2 failure value.
func (m *Machine) socketFailure(code int) int {
    m.socketThread().errno = code

    return socketError
}

// socketErrno returns the last socket error on the calling thread.
func (m *Machine) socketErrno(_ params) int {
    return m.socketThread().errno
}

// printSocketError writes the guest prefix and its last socket error.
// The guest's redirected console has the same quota as DosWrite.
func (m *Machine) printSocketError(p params) int {
    prefix, _ := m.socketText(p[0])

    if prefix != "" {
        prefix += ": "
    }

    m.output([]byte(fmt.Sprintf("%ssocket error %d\r\n", prefix, m.socketThread().errno)))

    return rcOK
}
