package desktop

import (
    "os"
    "strconv"
    "syscall"
)

// extendedStyle selects GWL_EXSTYLE. Only the main frame belongs in the
// taskbar. Tk can replace a wrapper when switching native decorations.
const (
    extendedStyle = ^uintptr(19) // GWL_EXSTYLE
    toolWindow    = 0x80         // WS_EX_TOOLWINDOW
    appWindow     = 0x40000      // WS_EX_APPWINDOW
    queryOwner    = 4            // GW_OWNER
    rootAncestor  = 2            // GA_ROOT
)

// rootWindow and the other Win32 calls manage taskbar roles and focus on
// the outer Tk wrapper that Windows inspects when building its task list.
var (
    rootWindow       = user32.NewProc("GetAncestor")
    windowStyle      = user32.NewProc("GetWindowLongPtrW")
    foregroundWindow = user32.NewProc("SetForegroundWindow")
    allowActivation  = user32.NewProc("AllowSetForegroundWindow")
    currentFocus     = user32.NewProc("GetFocus")
    setFocus         = user32.NewProc("SetFocus")
)

// LaunchWindow passes a Windows example's -launch request to a single GUI
// process and reports whether the caller can exit. The command script stays
// alive until the GUI starts handling messages. A direct launch, or a failure
// to create the child, continues in this process with the same arguments.
//
// Only the launcher and its child can receive foreground permission. Windows
// may decline the request or revoke it if the user switches applications.
func LaunchWindow() bool {
    const startupTimeout = 5000 // Maximum wait in milliseconds, including slow guest startup.

    if len(os.Args) < 2 || os.Args[1] != "-launch" {
        allowActivation.Call(uintptr(os.Getpid()))

        return false
    }

    //consume the launcher's option even when the fallback runs in place
    os.Args = append(os.Args[:1], os.Args[2:]...)

    exe, err := os.Executable()

    if err != nil {
        return false
    }

    attr := &syscall.ProcAttr{
        Env:   os.Environ(),
        Files: make([]uintptr, 3), // The GUI does not inherit the command window's streams.
    }

    pid, handle, err := syscall.StartProcess(exe, os.Args, attr)

    if err != nil {
        return false
    }

    defer syscall.CloseHandle(syscall.Handle(handle))

    allowActivation.Call(uintptr(pid))
    user32.NewProc("WaitForInputIdle").Call(handle, startupTimeout)

    return true
}

// contentWindow returns the Tk client HWND in the current interpreter.
// A missing or malformed identifier produces a null handle.
func contentWindow() uintptr {
    id, err := strconv.ParseUint(call("winfo", "id", "."), 0, 64)

    if err != nil {
        return 0
    }

    return uintptr(id)
}

// applicationWindow resolves the current Tk wrapper. Tk may replace it when
// switching between a native title bar and an override-redirect frame.
func applicationWindow() uintptr {
    hwnd, _, _ := rootWindow.Call(contentWindow(), rootAncestor)

    return hwnd
}

// prepareTaskbar keeps a custom PM frame in Alt+Tab and the taskbar.
// A startup dialog can be mapped before the session has finished opening.
func prepareTaskbar() {
    hwnd := applicationWindow()
    owner, _, _ := getWindow.Call(hwnd, queryOwner)
    main := owner == 0 && call("wm", "attributes", ".", "-toolwindow") == "0"

    setTaskbarRole(hwnd, main)
    updateMonitorArea(hwnd)
}

// setTaskbarRole keeps only application frames eligible for a taskbar button.
// Update both flags together without moving, raising or activating the window.
func setTaskbarRole(hwnd uintptr, main bool) {
    const refreshFrame = 0x23 // SWP_FRAMECHANGED | SWP_NOMOVE | SWP_NOSIZE

    if hwnd == 0 {
        return
    }

    current, _, _ := windowStyle.Call(hwnd, extendedStyle)
    next := current &^ (appWindow | toolWindow)

    if main {
        next |= appWindow
    } else {
        next |= toolWindow
    }

    if current != next {
        setProc.Call(hwnd, extendedStyle, next)
        positionWindow(hwnd, 0, 0, 0, 0, refreshFrame)
    }
}

// attachTool keeps a newly mapped modeless palette above its document.
// Tk's borderless wrapper can lose its Win32 owner. Insert the palette
// directly above the document without changing focus or raising the owner.
func attachTool(wrapper string) {
    const (
        previousWindow = 3     // GW_HWNDPREV
        keepPlacement  = 0x213 // SWP_NOSIZE | SWP_NOMOVE | SWP_NOACTIVATE | SWP_NOOWNERZORDER
    )

    id, err := strconv.ParseUint(wrapper, 0, 64)

    if err != nil || id == 0 {
        return
    }

    child := uintptr(id)
    parent := applicationWindow()

    if parent == 0 || child == parent {
        return
    }

    previous, _, _ := getWindow.Call(parent, previousWindow)

    bindOwner(child, parent)

    if previous != child {
        moveWindow.Call(child, previous, 0, 0, 0, 0, keepPlacement)
    }
}

// focusContent restores keyboard input to the active wrapper's client after
// Tk replaces the title bar or closes an owned dialog. Leave a focused
// entry alone and never activate a different application.
func focusContent(hwnd uintptr) {
    active, _, _ := activeWindow.Call()

    if hwnd == 0 || active != hwnd {
        return
    }

    focus, _, _ := currentFocus.Call()
    root, _, _ := rootWindow.Call(focus, rootAncestor)

    if focus != 0 && focus != hwnd && root == hwnd {
        return
    }

    if client := contentWindow(); client != 0 && hwnd == applicationWindow() {
        setFocus.Call(client)
    }
}

// activateWindow requests foreground activation once the first frame is
// visible. Windows retains its normal foreground activation restrictions.
func activateWindow() {
    prepareTaskbar()

    if hwnd := applicationWindow(); hwnd != 0 {
        foregroundWindow.Call(hwnd)
        focusContent(hwnd)
    }
}
