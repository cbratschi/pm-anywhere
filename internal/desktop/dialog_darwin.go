//go:build darwin && cgo

package desktop

/*
#include <stdint.h>
uintptr_t pmOwnDialog(uintptr_t parent, uintptr_t child);
void pmReleaseDialog(uintptr_t child, uintptr_t token);
int pmTestGLKey(uintptr_t drawable, int key);
int pmFocusGLWindow(uintptr_t drawable);
uintptr_t pmMonitorGLKeys(uintptr_t drawable, uintptr_t interp);
void pmReleaseGLKeys(uintptr_t monitor);
int pmTestGLClick(uintptr_t drawable);
*/
import "C"

import (
    "fmt"
    "os"
    "strconv"

    pm "pmanywhere/runtime"
)

// macDialog retains the live owner while a separate Aqua window handles
// the guest's modal queue. Each level has its own controls and geometry.
type macDialog struct {
    parent   *window
    interp   uintptr     // Owner's Tcl interpreter on the shared UI thread.
    drawable C.uintptr_t // Tk drawable identifying the owner to AppKit.
    child    C.uintptr_t // Drawable for the dialog associated with this owner.
    monitor  C.uintptr_t // AppKit event monitor active only during this dialog.
    focus    string
    visible  bool
}

// macDrawable returns the current Aqua toplevel identifier in Tk's X namespace.
func macDrawable() C.uintptr_t {
    return macDrawableFor(".")
}

// macDrawableFor looks up a specific Tk toplevel. A launcher may be on
// another display while the guest root remains withdrawn.
func macDrawableFor(window string) C.uintptr_t {
    const (
        autoBase = 0 // Tk returns the identifier with a hexadecimal prefix.
        width    = strconv.IntSize
    )

    id, err := strconv.ParseUint(call("winfo", "id", window), autoBase, width)

    if err != nil {
        panic(err)
    }

    return C.uintptr_t(id)
}

// openDialogWindow builds a withdrawn child. AppKit never sees the parent
// change size or acquire the new dialog's controls, even during nested loops.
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

    //a withdrawn child has no useful screen coordinates yet
    area := macMonitorArea()
    bounds := call("mappedFrameBounds")
    percent := call("set", "::pmPercent")
    saved := *w
    saved.owners = nil
    host := &macDialog{
        parent:   &saved,
        interp:   activeInterpreter(),
        drawable: macDrawable(),
        focus:    call("focus"),
    }

    call("pmMenu::close")
    call("closeChoices")
    call("hidePopup")
    call("syncCaret", "0")
    call("captionState", "0")
    selectInterpreter(child)

    *w = window{
        Options: saved.Options,
        guest:   saved.guest,
        audio:   saved.audio,
        dpi:     saved.dpi,
        owners:  w.owners,
    }

    call("set", "::pmPercent", percent)

    //the owner's fit to the work area does not constrain the new dialog
    if saved.placement.Visible {
        w.updateScale()
    }

    call("setDensity", num(w.dpi))
    call("buildWindow")
    call("set", "::ownerLevel", "1")
    call("set", "::ownerBounds(1)", bounds)
    call(area...)

    return host
}

// present exposes only the final, painted dialog size and preserves focus
// across subsequent edits and paints.
func (d *macDialog) present() {
    if d.visible {
        return
    }

    call("showWindow")

    d.child = macDrawable()
    d.monitor = C.pmOwnDialog(d.drawable, d.child)
    d.visible = true
}

// withParent temporarily selects the suspended widget namespace.
func (d *macDialog) withParent(action func()) {
    current := activeInterpreter()

    selectInterpreter(d.interp)

    defer selectInterpreter(current)

    action()
}

// preview replaces only the suspended owner's live bitmap.
func (d *macDialog) preview(drawing *pm.Drawing) {
    d.withParent(func() {
        d.parent.surface.render(drawing, d.parent.dpi, false)
    })
}

// restore disposes of the dialog and resumes the original window with its
// existing controls, editor and display scale.
func (d *macDialog) restore(w *window) {
    child := activeInterpreter()
    percent := call("set", "::pmPercent")
    options, stack := w.Options, w.owners

    C.pmReleaseDialog(d.child, d.monitor)
    w.closeSurfaces()
    call("wm", "withdraw", ".")
    call("destroy", ".")
    selectInterpreter(d.interp)
    deleteInterpreter(child)

    *w = *d.parent
    w.owners = stack

    if call("set", "::pmPercent") != percent {
        call("set", "::pmPercent", percent)
        call("beginScale")
        w.updateScale()
        w.controls()
        call("finishScale")
    }

    if w.Options != options {
        w.Options = options

        w.controls()
    }

    target := d.focus

    if target == "" || call("winfo", "exists", target) != "1" {
        target = "."
    }

    call("raise", ".")
    call("focus", "-force", target)
    call("captionState", "1")
    call("syncCaret")
}

// restyleWindows applies a user-selected frame style to the complete
// chain of visible PM owners without recreating their top-level windows.
func (w *window) restyleWindows(theme string) {
    //AppKit would translate each attached child when a title bar changes
    for _, frame := range w.owners {
        host := frame.host.(*macDialog)

        C.pmReleaseDialog(host.child, host.monitor)
    }

    for i, frame := range w.owners {
        host := frame.host.(*macDialog)
        parent := host.parent
        active := parent.guest.Presentation

        parent.guest.Presentation = frame.view
        parent.owners = w.owners[:i]

        host.withParent(func() {
            parent.restyleFrame(theme)
            parent.paintFrame()
            call("syncCaret", "0")
        })

        parent.guest.Presentation = active
        parent.owners = nil
    }

    w.restyleFrame(theme)

    for _, frame := range w.owners {
        host := frame.host.(*macDialog)

        host.monitor = C.pmOwnDialog(host.drawable, host.child)
    }
}

// nativeGLTestKey sends an AppKit orbit or zoom key only to the current
// test window. It reports a missing or non-key window before dispatch.
func nativeGLTestKey(key int) error {
    const queuedEvent = 1 // AppKit accepted the window-local test event.

    if result := int(C.pmTestGLKey(macDrawable(), C.int(key))); result != queuedEvent {
        return fmt.Errorf("Aqua test window cannot receive physical key events (%d)", result)
    }

    return nil
}

// focusNativeGLWindow activates the real Aqua document on an explicit
// GL launch or client press. Timer-driven paints never steal host focus.
func (w *window) focusNativeGLWindow() {
    if C.pmFocusGLWindow(macDrawable()) != 0 {
        call("focus", "-force", ".paper.view")

        w.installNativeGLKeys()
    }
}

// installNativeGLKeys restores the window-local route when a plain GL frame
// becomes visible again, without activating or raising any window.
func (w *window) installNativeGLKeys() {
    if os.Getenv("PMANYWHERE_GL_INPUT_TRACE") != "" &&
        w.glKeyMonitor == 0 && call("winfo", "ismapped", ".") == "1" {
        w.glKeyMonitor = uintptr(C.pmMonitorGLKeys(macDrawable(), C.uintptr_t(activeInterpreter())))
    }
}

// releaseNativeGLKeys removes the window-local event filter before its
// canvas, interpreter or document is replaced.
func (w *window) releaseNativeGLKeys() {
    if w.glKeyMonitor != 0 {
        C.pmReleaseGLKeys(C.uintptr_t(w.glKeyMonitor))

        w.glKeyMonitor = 0
    }
}

// nativeGLTestClick posts a real Aqua click to the current test window.
func nativeGLTestClick(x, y int) error {
    if C.pmTestGLClick(macDrawable()) == 0 {
        return fmt.Errorf("Aqua GL window was not key when clicked")
    }

    return nil
}
