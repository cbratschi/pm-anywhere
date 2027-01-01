package desktop

import (
    "errors"
    "fmt"
    "syscall"

    pm "pmanywhere/runtime"
)

// newWindowInterpreter creates a separate Tk widget hierarchy on the UI
// thread. Tcl and Tk use the same read-only library mounts as the main frame.
// On failure the existing interpreter remains current.
func newWindowInterpreter() (uintptr, error) {
    child, _, _ := syscall.SyscallN(tk.create)

    if child == 0 {
        return 0, errors.New("cannot create window interpreter")
    }

    previous := tk.interp
    tk.interp = child
    ready := false

    defer func() {
        tk.interp = previous

        if !ready {
            syscall.SyscallN(tk.deleteInterp, child)
        }
    }()

    if _, err := evalWords("set", "tcl_library", "//zipfs:/tcl/tcl_library"); err != nil {
        return 0, err
    }

    rc, _, _ := syscall.SyscallN(tk.start, child)

    if _, err := tkResult(rc); err != nil {
        return 0, fmt.Errorf("initialize window Tcl library: %w", err)
    }

    if _, err := evalWords("set", "tk_library", "//zipfs:/app/tk_library"); err != nil {
        return 0, err
    }

    rc, _, _ = syscall.SyscallN(tk.initGUI, child)

    if _, err := tkResult(rc); err != nil {
        return 0, fmt.Errorf("initialize window Tk library: %w", err)
    }

    if err := loadWindowScripts(); err != nil {
        return 0, err
    }

    ready = true

    return child, nil
}

// Win32 keeps an owned dialog above its parent. Activate only windows on
// this UI thread, leaving a foreground application on another thread alone.
var (
    enableParent    = user32.NewProc("EnableWindow")
    activeWindow    = user32.NewProc("GetActiveWindow")
    setActiveWindow = user32.NewProc("SetActiveWindow")
    getWindow       = user32.NewProc("GetWindow")
)

// ownedDialog preserves a suspended window's widgets, image and input queue.
// Both Tcl interpreters share the thread's Tk event loop.
type ownedDialog struct {
    parent *window
    interp uintptr // Tcl interpreter of the suspended window.
    hwnd   uintptr // Parent's outer HWND, which must survive nested dialogs.
    child  uintptr // Most recent child wrapper, zero until the first paint.
    focus  string  // Previously focused entry or canvas, if still present.
}

// retainSurface moves the mapping used by the native bitmap window callback
// with its saved window state. No device context or texture is recreated.
func (w *window) retainSurface() {
    if layer := &w.surface.layer; layer.hwnd != 0 {
        layers[layer.hwnd] = layer
    }
}

// openDialogWindow prepares a hidden dialog without reconfiguring the
// mapped parent. The parent never changes size, title or taskbar identity.
func (w *window) openDialogWindow(view *pm.Presentation) dialogHost {
    if call("winfo", "ismapped", ".") != "1" {
        active := w.guest.Presentation
        w.guest.Presentation = view

        w.paintFrame()

        w.guest.Presentation = active

        if host := w.dialogHost(); host != nil {
            host.present()
        } else {
            showApplication()
        }
    }

    child, err := newWindowInterpreter()

    if err != nil {
        panic(err)
    }

    bounds := call("mappedFrameBounds")
    percent := call("set", "::pmPercent")
    original := *w
    original.owners = nil

    host := &ownedDialog{
        parent: &original,
        interp: tk.interp,
        hwnd:   applicationWindow(),
        focus:  call("focus"),
    }

    original.retainSurface()

    tk.interp = child
    *w = window{
        Options: original.Options,
        guest:   original.guest,
        audio:   original.audio,
        dpi:     original.dpi,
        owners:  w.owners,
    }

    call("wm", "attributes", ".", "-toolwindow", "1")
    call("set", "::pmPercent", percent)

    //the owner's fit to the work area does not constrain the new dialog
    if original.placement.Visible {
        w.updateScale()
    }

    call("setDensity", num(w.dpi))
    call("buildWindow")
    call("set", "::ownerLevel", "1")
    call("set", "::ownerBounds(1)", bounds)
    updateMonitorArea(host.hwnd)

    return host
}

// ownerIndex selects GWLP_HWNDPARENT on a Win32 top-level window.
const ownerIndex = ^uintptr(7)

// bindOwner establishes the Win32 owner relationship on the Tk wrapper.
// Changing native decorations may cause Tk to replace that wrapper.
func bindOwner(child, parent uintptr) {
    if child == 0 || parent == 0 || child == parent {
        panic("invalid native dialog owner")
    }

    setTaskbarRole(child, false)
    setProc.Call(child, ownerIndex, parent)

    if owner, _, _ := getWindow.Call(child, queryOwner); owner != parent {
        panic("could not attach native dialog to its owner")
    }
}

// present maps the completed dialog once. Later repaints preserve the
// selected field and the relative stacking order of every other window.
func (d *ownedDialog) present() {
    if d.child != 0 && d.child == applicationWindow() {
        return
    }

    if d.child == 0 {
        call("centerFrame")
        call("update", "idletasks")
    }

    hwnd := applicationWindow()

    bindOwner(hwnd, d.hwnd)

    if d.child == 0 {
        call("wm", "deiconify", ".")
        call("update", "idletasks")
    }

    d.child = applicationWindow()

    //mapping a wrapper can reset the styles Tk applies to a borderless window
    bindOwner(d.child, d.hwnd)
    setActiveWindow.Call(d.child)
    enableParent.Call(d.hwnd, 0)
    focusContent(d.child)
    call("focus", ".")
    call("focusMappedField")
}

// withParent runs a host operation in the preserved Tk interpreter.
// Nothing from the guest is interpreted as Tcl source.
func (d *ownedDialog) withParent(action func()) {
    dialog := tk.interp
    tk.interp = d.interp

    defer func() {
        tk.interp = dialog
    }()

    action()
}

// preview redraws only the bitmap in a suspended window.
func (d *ownedDialog) preview(drawing *pm.Drawing) {
    d.withParent(func() {
        d.parent.surface.render(drawing, d.parent.dpi, false)
    })
}

// restore re-enables the parent before removing the dialog. This lets
// Windows return input directly to the parent without activating a bystander.
func (d *ownedDialog) restore(w *window) {
    child := tk.interp
    percent := call("set", "::pmPercent")
    current, _, _ := activeWindow.Call()

    enableParent.Call(d.hwnd, 1)

    if current == d.child {
        setActiveWindow.Call(d.hwnd)
    }

    w.closeSurfaces()
    call("wm", "withdraw", ".")
    call("destroy", ".")
    syscall.SyscallN(tk.deleteInterp, child)

    tk.interp = d.interp
    options, stack := w.Options, w.owners
    *w = *d.parent
    w.owners = stack

    w.retainSurface()
    w.restoreScale(percent)

    if current == d.child {
        focusContent(d.hwnd)
    }

    if d.focus != "" && call("winfo", "exists", d.focus) == "1" {
        call("focus", d.focus)
    }

    if w.Options != options {
        w.Options = options

        w.controls()
    }
}

// restyleWindows redraws the live Win32 owner chain from the bottom up.
// Tk may replace a wrapper while switching to or from native chrome.
// Temporarily unlink owned windows so destroying an old wrapper cannot
// destroy an open dialog with it. Reconnect only the replacement handles.
func (w *window) restyleWindows(theme string) {
    if len(w.owners) == 0 {
        w.restyleFrame(theme)

        return
    }

    active, _, _ := activeWindow.Call()
    foreground := active == applicationWindow()
    replace := (w.Theme == "native") != (theme == "native")

    if replace {
        for _, frame := range w.owners {
            host := frame.host.(*ownedDialog)

            if host.child != 0 {
                setProc.Call(host.child, ownerIndex, 0)
            }
        }
    }

    var previous *ownedDialog

    for i, frame := range w.owners {
        host := frame.host.(*ownedDialog)

        host.restyle(frame.view, theme, w.owners[:i])

        if previous != nil {
            previous.attach(host.hwnd)
        }

        previous = host
    }

    w.restyleFrame(theme)
    previous.attach(applicationWindow())

    if replace && foreground {
        setActiveWindow.Call(previous.child)
        focusContent(previous.child)
    }
}

// restyle paints one disabled owner with its own presentation and widgets.
// The active guest's interpreter and presentation are restored on return.
func (d *ownedDialog) restyle(view *pm.Presentation, theme string, stack []ownerFrame) {
    parent := d.parent
    active := parent.guest.Presentation
    parent.guest.Presentation = view
    parent.owners = stack

    defer func() {
        parent.guest.Presentation = active
        parent.owners = nil
    }()

    d.withParent(func() {
        parent.restyleFrame(theme)
        parent.paintFrame()

        d.hwnd = applicationWindow()

        enableParent.Call(d.hwnd, 0)
    })
}

// attach restores the modal link without raising or moving a dialog.
func (d *ownedDialog) attach(child uintptr) {
    bindOwner(child, d.hwnd)

    d.child = child
}
