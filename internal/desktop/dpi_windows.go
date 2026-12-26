package desktop

import (
    "strconv"
    "syscall"
)

// user32 provides the Windows entry points for process and window DPI handling.
var (
    user32             = syscall.NewLazyDLL("user32.dll")
    setAwareness       = user32.NewProc("SetProcessDpiAwarenessContext")
    setLegacyAwareness = user32.NewProc("SetProcessDPIAware")
    windowDPI          = user32.NewProc("GetDpiForWindow")
)

// enableDPI runs before Tk creates the first window. Per-monitor v2 keeps
// Windows from stretching a 96 DPI frame into a higher-resolution surface.
func enableDPI() {
    if setAwareness.Find() == nil {
        const perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2

        if ok, _, _ := setAwareness.Call(perMonitorV2); ok != 0 {
            return
        }
    }

    if setLegacyAwareness.Find() == nil {
        setLegacyAwareness.Call()
    }
}

// monitorDPI uses the actual window so moving it between displays can change
// scale independently of the system DPI that Tk saw at startup.
func monitorDPI() int {
    if windowDPI.Find() == nil {
        id, err := strconv.ParseUint(call("winfo", "id", "."), 0, 64)

        if err == nil {
            if dpi, _, _ := windowDPI.Call(uintptr(id)); dpi != 0 {
                return int(dpi)
            }
        }
    }

    return toolkitDPI()
}
