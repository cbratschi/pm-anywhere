package desktop

import (
    "strconv"
    "syscall"
    "unsafe"

    "golang.org/x/sys/windows"
)

// user32 provides the Windows entry points for process and window DPI handling.
var (
    user32             = syscall.NewLazyDLL("user32.dll")
    setAwareness       = user32.NewProc("SetProcessDpiAwarenessContext")
    setLegacyAwareness = user32.NewProc("SetProcessDPIAware")
    windowDPI          = user32.NewProc("GetDpiForWindow")
    monitorForWindow   = user32.NewProc("MonitorFromWindow")
    getMonitorInfo     = user32.NewProc("GetMonitorInfoW")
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

// monitorInfo mirrors MONITORINFO. Both rectangles use signed virtual desktop
// coordinates in physical pixels, so monitors can extend left of the primary.
type monitorInfo struct {
    size   uint32
    screen windows.Rect
    work   windows.Rect // Usable area after Windows reserves the taskbar and other app bars.
    flags  uint32
}

// updateMonitorArea gives the current Tk interpreter the display that owns
// hwnd. A newly created dialog uses its parent's monitor until it is mapped.
// Leave the previous area intact if Windows is still replacing the wrapper.
func updateMonitorArea(hwnd uintptr) {
    const nearest = 2 // MONITOR_DEFAULTTONEAREST

    if hwnd == 0 {
        return
    }

    monitor, _, _ := monitorForWindow.Call(hwnd, nearest)

    if monitor == 0 {
        return
    }

    info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
    ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))

    if ok == 0 {
        return
    }

    call(
        "setMonitorArea",
        num(int(info.work.Left)),
        num(int(info.work.Top)),
        num(int(info.work.Right - info.work.Left)),
        num(int(info.work.Bottom - info.work.Top)),
        num(int(info.screen.Left)),
        num(int(info.screen.Top)),
        num(int(info.screen.Right - info.screen.Left)),
        num(int(info.screen.Bottom - info.screen.Top)),
    )
}
