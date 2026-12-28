//go:build !js

package pm

import (
    "fmt"
    "os"
    "path/filepath"
    "runtime"
    "sync"
    "unsafe"

    "pmanywhere/internal/hostlib"
)

// These typed entry points mirror the Unicorn 2 ABI on our 64-bit hosts.
// They are initialized once, before opening any engine. Only the call itself
// may access Go buffers. Handles and contexts belong to Unicorn.
var (
    installPorts          func(uintptr) int32
    ctl                   func(uintptr, uint32, uint32) int32
    openCPU               func(int32, int32, *uintptr) int32
    closeCPU, freeContext func(uintptr) int32
    memMap                func(uintptr, uint64, uintptr, uint32) int32
    memUnmap              func(uintptr, uint64, uintptr) int32
    memRead, memWrite     func(uintptr, uint64, *byte, uintptr) int32
    regRead, regWrite     func(uintptr, int32, unsafe.Pointer) int32
    emuStart              func(uintptr, uint64, uint64, uint64, uintptr) int32
    ctxAlloc              func(uintptr, *uintptr) int32
    ctxSave, ctxRestore   func(uintptr, uintptr) int32
    errorString           func(int32) string
)

// querySchedulerLimit asks GOMAXPROCS for its current value without changing it.
const querySchedulerLimit = 0

// hostProcessors respects both the scheduler limit and available logical CPUs.
func hostProcessors() int {
    return min(runtime.NumCPU(), runtime.GOMAXPROCS(querySchedulerLimit))
}

// emulate runs a bounded turn on the native Unicorn translator.
func (m *Machine) emulate(start, timeout uint64, count uintptr) int32 {
    return emuStart(m.handle, start, untilTrap, timeout, count)
}

// cpuSlice returns the Unicorn timeout in microseconds and instruction count.
// Only isolated cooperative helpers can use timed slices. Their tight loops
// avoid an instruction callback, while the parent retains its own deadline.
func cpuSlice(instructions uintptr, helper bool) (uint64, uintptr) {
    if helper {
        return 15000, 0
    }

    return 0, instructions
}

// bindCPU resolves all symbols on first use. Console inspection and the
// font importer do not require an emulator library. OnceFunc replays the
// same diagnostic to concurrent callers if initialization fails.
var bindCPU = sync.OnceFunc(func() {
    check(unsafe.Sizeof(uintptr(0)) == 8, "native execution requires a 64-bit host")

    path, err := cpuLibraryPath(os.Getenv("PMANYWHERE_UNICORN"))

    must(err)

    loadCPU(path)
})

// cpuLibraryPath accepts an absolute override or resolves the packaged CPU
// beside the host executable. Only unpackaged Unix builds use system libraries.
func cpuLibraryPath(override string) (string, error) {
    if override != "" {
        if !filepath.IsAbs(override) {
            return "", fmt.Errorf("specify the absolute path to Unicorn")
        }

        return override, nil
    }

    exe, err := os.Executable()

    if err != nil {
        return "", err
    }

    if runtime.GOOS == "windows" {
        return filepath.Join(filepath.Dir(exe), "unicorn.dll"), nil
    }

    dir, err := hostlib.Directory(exe)

    if err != nil {
        return "", err
    }

    name := "libunicorn.so.2"

    if runtime.GOOS == "darwin" {
        name = "libunicorn.2.dylib"
    }

    return filepath.Join(dir, name), nil
}

// portDevices routes native callbacks by engine handle. No pointer into
// the Go heap is stored in Unicorn. Each engine runs on one goroutine.
var portDevices sync.Map

// attachPorts installs the device hooks and returns a function that detaches the mixer.
func attachPorts(handle uintptr, s *soundBlaster) func() {
    uc(installPorts(handle))
    portDevices.Store(handle, s)

    return func() { portDevices.Delete(handle) }
}

// portIn supplies the value read by an emulated IN instruction.
func portIn(h, port, size, data uintptr) uintptr {
    s, ok := portDevices.Load(h)

    if !ok {
        return 0xffffffff
    }

    return uintptr(s.(*soundBlaster).input(int(port), int(size)))
}

// portOut applies the emulated OUT to its own session.
func portOut(h, port, size, value, data uintptr) uintptr {
    if s, ok := portDevices.Load(h); ok {
        s.(*soundBlaster).output(int(port), int(size), byte(value))
    }

    return 0
}
