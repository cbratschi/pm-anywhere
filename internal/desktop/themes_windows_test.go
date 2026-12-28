package desktop

import (
    "fmt"
    "strconv"
    "strings"
    "syscall"
    "unsafe"
)

// init registers Windows system menu, taskbar and focus checks for the
// cross-platform dialog tests.
func init() {
    checkHostMenu = invokeHostReturn
    checkWindowRoles = verifyWindowRoles
}

// verifyWindowRoles checks every mapped wrapper after startup or a theme
// switch. Only the root may have a taskbar button, and an active dialog
// must keep keyboard focus on its own content.
func verifyWindowRoles(w *window) error {
    var parent uintptr

    for i, frame := range w.owners {
        dialog := frame.host.(*ownedDialog)

        if i == 0 {
            if err := verifyWindowRole(dialog.hwnd, 0); err != nil {
                return err
            }
        } else if dialog.hwnd != parent {
            return fmt.Errorf("dialog %d lost its owner chain", i)
        }

        if err := verifyWindowRole(dialog.child, dialog.hwnd); err != nil {
            return err
        }

        parent = dialog.child
    }

    hwnd := applicationWindow()

    if parent == 0 {
        if err := verifyWindowRole(hwnd, 0); err != nil {
            return err
        }

        return verifyToolRoles()
    }

    if hwnd != parent {
        return fmt.Errorf("stale dialog wrapper on %s", w.Theme)
    }

    icon := w.guest.Image.Icon(w.owners[0].view.IconID())

    if icon != nil && call("appIcon", "cget", "-data") != photo(icon) {
        return fmt.Errorf("dialog changed the application icon on %s", w.Theme)
    }

    foreground, _, _ := user32.NewProc("GetForegroundWindow").Call()
    focus, _, _ := currentFocus.Call()
    root, _, _ := rootWindow.Call(focus, rootAncestor)

    if foreground == hwnd && (root != hwnd || focus == hwnd) {
        return fmt.Errorf("foreground dialog lost focus on %s", w.Theme)
    }

    return nil
}

// verifyToolRoles checks visible menu and palette wrappers. A borderless
// Tk popup can lack a Win32 owner, so its tool-window flag is essential.
func verifyToolRoles() error {
    for _, name := range []string{".pmMenu0", ".pmTool"} {
        if call("winfo", "exists", name) != "1" || call("winfo", "ismapped", name) != "1" {
            continue
        }

        id, err := strconv.ParseUint(call("winfo", "id", name), 0, 64)

        if err != nil {
            return err
        }

        hwnd, _, _ := rootWindow.Call(uintptr(id), rootAncestor)
        style, _, _ := windowStyle.Call(hwnd, extendedStyle)

        if hwnd == 0 || style & (appWindow | toolWindow) != toolWindow {
            return fmt.Errorf("popup %s can create a taskbar button, style %x", name, style)
        }
    }

    return nil
}

// verifyWindowRole checks the shell flags and Win32 owner of one wrapper.
// A zero owner identifies the main application window.
func verifyWindowRole(hwnd, parent uintptr) error {
    expected := uintptr(appWindow)

    if parent != 0 {
        expected = toolWindow
    }

    style, _, _ := windowStyle.Call(hwnd, extendedStyle)
    owner, _, _ := getWindow.Call(hwnd, queryOwner)

    if hwnd == 0 || style & (appWindow | toolWindow) != expected || owner != parent {
        return fmt.Errorf(
            "window %x has style %x and owner %x, want role %x and owner %x",
            hwnd,
            style,
            owner,
            expected,
            parent,
        )
    }

    return nil
}

// invokeHostReturn finds the Warp 4 command on the current Windows wrapper.
// Dispatch the same WM_SYSCOMMAND that selecting it with the mouse produces.
func invokeHostReturn() error {
    const (
        byPosition    = 0x0400 // MF_BYPOSITION
        systemCommand = 0x0112 // WM_SYSCOMMAND
        captionUnits  = 128    // UTF-16 buffer including the terminator.
    )

    hwnd := applicationWindow()
    bar, _, _ := user32.NewProc("GetMenu").Call(hwnd)
    entries, _, _ := user32.NewProc("GetMenuItemCount").Call(bar)
    expected := number(call(".menubar", "index", "end"))

    //the final Tk cascade belongs to the system menu outside the menu bar
    if expected < 1 || int(entries) != expected {
        return fmt.Errorf("Host window shows %d menu entries, want %d", int32(entries), expected)
    }

    menu, _, _ := user32.NewProc("GetSystemMenu").Call(hwnd, 0)
    count, _, _ := user32.NewProc("GetMenuItemCount").Call(menu)
    label := user32.NewProc("GetMenuStringW")

    if menu == 0 || int32(count) < 1 {
        return fmt.Errorf("missing system menu in Host window mode")
    }

    for i := range count {
        var caption [captionUnits]uint16

        label.Call(menu, i, uintptr(unsafe.Pointer(&caption[0])), captionUnits, byPosition)

        if !strings.HasPrefix(syscall.UTF16ToString(caption[:]), "PM Anywhere") {
            continue
        }

        command, _, _ := user32.NewProc("GetMenuItemID").Call(menu, i)

        user32.NewProc("SendMessageW").Call(hwnd, systemCommand, command, 0)

        return nil
    }

    return fmt.Errorf("no Warp 4 return command on the Windows title bar")
}
