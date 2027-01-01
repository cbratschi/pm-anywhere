package pm

import (
    "os"
    "runtime"
)

// nativeAPIFrame is a guest-only flat import snapshot. It shares no guest
// or host memory pointers with the API handler.
type nativeAPIFrame struct {
    pc, valid uint32
    args      [maxArgumentWords]uint32
}

// nativeAPITurn is supplied by the native bridge. It returns the same
// Unicorn stop code and EIP, optionally with a validated flat call frame.
var nativeAPITurn func(*Machine, int, uint64, uintptr) (int32, nativeAPIFrame)

// apiBridgeState retains the session-local bridge selection and statistics.
type apiBridgeState struct {
    configured, enabled bool
    turns, frames       int
    frame               nativeAPIFrame // Pointer-free scratch copied by value before dispatch or reentry.
}

// nativeBridgeEnabled caches the host selection once per process rather
// than consulting environment settings at every guest trap.
func (m *Machine) nativeBridgeEnabled() bool {
    if !m.apiBridge.configured {
        m.apiBridge.configured = true
        m.apiBridge.enabled = runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" &&
            nativeAPITurn != nil && os.Getenv("PMANYWHERE_API_BRIDGE") != "reference"
    }

    return m.apiBridge.enabled
}

// decoded returns the same unsigned flat stack words as arguments.
func (frame nativeAPIFrame) decoded() params {
    var p params

    for i, word := range frame.args {
        p[i] = int(word)
    }

    return p
}
