package desktop

import (
    "strconv"
    "syscall"

    "golang.org/x/sys/windows"
)

// commonControls supplies thread-local subclass support for the Tk windows.
var (
    commonControls  = windows.NewLazySystemDLL("comctl32.dll")
    subclassWindow  = commonControls.NewProc("SetWindowSubclass")
    removeSubclass  = commonControls.NewProc("RemoveWindowSubclass")
    defaultSubclass = commonControls.NewProc("DefSubclassProc")
    navigationProc  = syscall.NewCallback(mouseNavigation)
)

// installMouseNavigation listens only on the File Browser window and its
// own Tk surfaces. Tk's button 4/5 bindings are reserved for the wheel.
func installMouseNavigation() func() {
    var handles []uintptr

    for _, path := range []string{".paper.view", ".tools", "."} {
        value, err := strconv.ParseUint(call("winfo", "id", path), 0, 64)

        if err != nil {
            continue
        }

        hwnd := uintptr(value)

        if ok, _, _ := subclassWindow.Call(hwnd, navigationProc, 1, activeInterpreter()); ok != 0 {
            handles = append(handles, hwnd)
        }
    }

    return func() {
        for _, hwnd := range handles {
            removeSubclass.Call(hwnd, navigationProc, 1)
        }
    }
}

// mouseNavigation consumes XBUTTON events before Windows synthesizes a
// second APPCOMMAND. Drivers may also deliver APPCOMMAND directly. Queue
// the command on the Tk thread, leaving execution to the normal event loop.
func mouseNavigation(hwnd, msg, wparam, lparam, id, data uintptr) uintptr {
    var key uintptr

    switch msg {
        case 0x020b, 0x020c, 0x020d: // WM_XBUTTONDOWN, UP, DBLCLK
            key = wparam >> 16 & 0xffff

            if msg != 0x020c && (key == 1 || key == 2) {
                return 1
            }

        case 0x0319: // WM_APPCOMMAND
            key = lparam >> 16 & 0xfff
    }

    if key == 1 || key == 2 {
        if data != 0 {
            defer selectInterpreter(activeInterpreter())

            selectInterpreter(data)
        }

        _, _ = evalWords("post", "navigate", num(101 + int(key)))

        return 1
    }

    result, _, _ := defaultSubclass.Call(hwnd, msg, wparam, lparam)

    return result
}
