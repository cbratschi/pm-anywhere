package desktop

import (
    "fmt"
    "os"
    "syscall"
    "unsafe"
)

// init confines the opt-in benchmark to a separate, noninteractive desktop.
func init() {
    prepareBenchDisplay = useBenchmarkDesktop
}

// useBenchmarkDesktop binds only the benchmark's locked Tk thread to a new
// Windows desktop before the first window exists. The process owns that
// desktop until exit. No access to switch the user's display is requested.
func useBenchmarkDesktop() error {
    const (
        readObjects  = 0x0001
        createWindow = 0x0002
        createMenu   = 0x0004
        writeObjects = 0x0080
        access       = readObjects | createWindow | createMenu | writeObjects
    )

    name, _ := syscall.UTF16PtrFromString(fmt.Sprintf("PMAnywhere-Bench-%d", os.Getpid()))
    desktop, _, err := user32.NewProc("CreateDesktopW").Call(
        uintptr(unsafe.Pointer(name)),
        0,
        0,
        0,
        access,
        0,
    )

    if desktop == 0 {
        return fmt.Errorf("create benchmark desktop: %w", err)
    }

    ok, _, err := user32.NewProc("SetThreadDesktop").Call(desktop)

    if ok == 0 {
        user32.NewProc("CloseDesktop").Call(desktop)

        return fmt.Errorf("attach benchmark thread: %w", err)
    }

    return nil
}
