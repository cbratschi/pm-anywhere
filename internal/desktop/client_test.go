package desktop

import (
    "fmt"
    "os"
    "strings"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkClientWindow exercises the actual Tk drawing and input bindings on
// the same root used for frame transitions. Fixtures are local and optional.
func checkClientWindow(archive, member string) (err error) {
    path := "../../apps/" + archive

    if _, err := os.Stat(path); os.IsNotExist(err) {
        return nil
    }

    defer func() {
        if x := recover(); x != nil {
            err = fmt.Errorf("%s widget check: %v", member, x)
        }
    }()

    name, data, err := program.Read(path, member)

    if err != nil {
        return err
    }

    m, err := pm.New(name, data, "")

    if err != nil {
        return err
    }

    defer m.Close()

    if member == "mdiedit.exe" {
        return checkPMWindow(m, (*window).checkMDIEditor)
    }

    if err = m.Run(); err != nil {
        return err
    }

    if dialogs := m.TakeDialogs(); len(dialogs) != 0 {
        return fmt.Errorf("unexpected startup message %v", dialogs)
    }

    w := window{Options: Options{Theme: "warp4", Language: "en"}, guest: m, dpi: 96}

    defer w.closeSurfaces()
    defer w.closeOwners(0)
    defer call("wm", "withdraw", ".")

    call("setDensity", "96")
    w.controls()
    w.refresh()
    call("showWindow")
    call("update")
    call("set", "::pending", "")

    if member == "MIXOMAT.EXE" {
        if !m.Modal() || len(m.Canvas().Fields) != 1 {
            return fmt.Errorf("missing mixer port selector")
        }

        for _, theme := range themes {
            if err := w.selectTheme([]string{"theme", theme}); err != nil {
                return err
            }

            w.refresh()

            if err := w.checkFixedClient(); err != nil {
                return err
            }

            if !m.Modal() || len(m.Canvas().Fields) != 1 {
                return fmt.Errorf("lost the Mixomat notebook under %s", theme)
            }

            if checkWindowRoles != nil {
                if err := checkWindowRoles(&w); err != nil {
                    return err
                }
            }
        }

        if err := w.selectTheme([]string{"theme", "warp4"}); err != nil {
            return err
        }

        if err := m.Command(1); err != nil {
            return err
        }

        w.refresh()
        call("update")
        call("set", "::pending", "")

        if call(".caption.icon", "cget", "-image") != "smallIcon" ||
            call("image", "width", "appIcon") != "40" {
            return fmt.Errorf("missing Mixomat application icon")
        }
    }

    if member == "EDITOR.EXE" {
        if err := w.checkToolbarMinimum(); err != nil {
            return err
        }

        //X11 may clear keyboard focus as the toolbar resize replaces the frame
        if call("tk", "windowingsystem") == "x11" && call("focus") == "" {
            call("focus", "-force", ".")
            call("update")
        }

        call("event", "generate", ".", "<KeyPress-a>")
    } else {
        call("event", "generate", ".paper.view", "<ButtonPress-1>", "-x", "210", "-y", "12")
        call("event", "generate", ".paper.view", "<ButtonRelease-1>", "-x", "210", "-y", "12")
    }

    if call("set", "::pending") == "" {
        return fmt.Errorf("no %s input from Tk", name)
    }

    fields := strings.Fields(call("nextEvent"))

    if err = w.dispatch(fields); err != nil {
        return err
    }

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    w.refresh()
    call("update", "idletasks")

    v := m.Canvas()

    if member == "EDITOR.EXE" && (len(v.Runs) != 1 || v.Runs[0].Text != "a") {
        return fmt.Errorf("key %v produced %v", fields, v.Runs)
    }

    if member == "EDITOR.EXE" {
        if err := w.checkEditorDialogs(); err != nil {
            return err
        }
    }

    if member == "MIXOMAT.EXE" {
        layer := call(".paper.view", "itemcget", "controls", "-image")

        if layer != "controlLayer" ||
            call("image", "width", layer) != num(pixels(v.Width, w.dpi)) ||
            call("image", "height", layer) != num(pixels(v.Height, w.dpi)) ||
            call(".paper.view", "find", "withtag", "text") == "" {
            return fmt.Errorf("missing or incorrectly scaled Mixomat controls or labels")
        }

        if err := w.checkFixedClient(); err != nil {
            return err
        }

        bounds := call("wm", "geometry", ".")

        //the mixer opens Settings on a button click
        const (
            settingsX = 426
            settingsY = 318
        )

        if err := m.Click(settingsX, settingsY); err != nil {
            return err
        }

        w.refresh()

        if !m.Modal() {
            return fmt.Errorf("the mixer did not reopen Settings")
        }

        if err := w.checkFixedClient(); err != nil {
            return err
        }

        if err := m.Command(1); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        if call("wm", "geometry", ".") != bounds {
            return fmt.Errorf("Settings changed the mixer bounds from %s", bounds)
        }

        if call("tk", "windowingsystem") == "win32" {
            return w.checkMixerRestore(bounds)
        }

        return w.checkFixedClient()
    }

    return nil
}

// checkMixerRestore checks the real mixer and title art across a Windows
// minimize cycle. Changing the caption height must preserve the PM client.
func (w *window) checkMixerRestore(bounds string) error {
    for _, theme := range []string{"warp4", "ecs", "warp4"} {
        call("minimize")
        call("update")

        if theme != w.Theme {
            if err := w.selectTheme([]string{"theme", theme}); err != nil {
                return err
            }

            w.refresh()
        }

        call("wm", "deiconify", ".")
        call("update")

        if err := w.checkFixedClient(); err != nil {
            return err
        }
    }

    if actual := call("wm", "geometry", "."); actual != bounds {
        return fmt.Errorf("minimize and restore changed %s to %s", bounds, actual)
    }

    return nil
}

// checkEditorDialogs verifies the Tk controls follow modeless and modal
// transitions. It checks that About suspends the live owner's caret and
// that closing each dialog restores the editor's document.
func (w *window) checkEditorDialogs() error {
    call("wm", "geometry", ".", "845x610+60+40")
    call("update")

    original := call("wm", "geometry", ".")

    for _, id := range []int{601, 701, 999} {
        if err := w.guest.Command(id); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        if w.ownerGeometry(1) == "" ||
            call("wm", "resizable", ".") != "0 0" ||
            call("winfo", "ismapped", ".edgee") != "0" {
            return fmt.Errorf("dialog %d lost its parent or permits resizing", id)
        }

        if host := w.dialogHost(); id == 999 && host != nil {
            var suspended bool

            host.withParent(func() {
                suspended = call(".paper.view", "itemcget", "caret", "-state") == "hidden" &&
                    call("info", "exists", "::caretTimer") == "0"
            })

            if !suspended {
                return fmt.Errorf("editor caret still active behind About")
            }
        }

        if id == 701 {
            fields := w.guest.Canvas().Fields

            if len(fields) == 0 || call("winfo", "exists", ".paper.view.f" + num(fields[0].Handle)) != "1" {
                return fmt.Errorf("missing notebook field")
            }
        }

        if err := w.guest.Quit(); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        if call("wm", "geometry", ".") != original ||
            call("wm", "resizable", ".") != "1 1" {
            return fmt.Errorf("dialog %d changed the editor bounds", id)
        }

        if w.guest.Canvas().Dialog || w.guest.HasPreviousFrame() {
            return fmt.Errorf("editor did not resume after dialog %d", id)
        }

        if id == 999 && call("set", "::active") == "1" &&
            call("info", "exists", "::caretTimer") != "1" {
            return fmt.Errorf("editor caret did not resume after About")
        }
    }

    if call("tk", "windowingsystem") == "win32" {
        return w.checkEditorZoom(original)
    }

    return nil
}

// checkEditorZoom changes the frame around a maximized document and its
// About dialog. The document must retain the user's normal bounds.
func (w *window) checkEditorZoom(original string) error {
    const aboutCommand = 999

    call("maximizeWindow")
    call("update")

    if err := w.selectTheme([]string{"theme", "native"}); err != nil {
        return err
    }

    call("update")

    if call("wm", "state", ".") != "zoomed" {
        return fmt.Errorf("switching to the host title bar restored the maximized editor")
    }

    x := number(call("winfo", "x", ".")) + number(call("winfo", "width", ".")) / 2
    y := number(call("winfo", "y", ".")) + number(call("winfo", "height", ".")) / 2

    if err := w.guest.Command(aboutCommand); err != nil {
        return err
    }

    w.refresh()
    call("update")

    dx := number(call("winfo", "x", ".")) + number(call("winfo", "width", ".")) / 2 - x
    dy := number(call("winfo", "y", ".")) + number(call("winfo", "height", ".")) / 2 - y

    if dx < -1 || dx > 1 || dy < -1 || dy > 1 {
        return fmt.Errorf("About missed the visible editor center by %d,%d pixels", dx, dy)
    }

    if err := w.selectTheme([]string{"theme", "warp4"}); err != nil {
        return err
    }

    if err := w.guest.Quit(); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if err := checkMonitorBounds(false); err != nil {
        return err
    }

    call("restoreWindow")
    call("update")

    if actual := call("wm", "geometry", "."); actual != original {
        return fmt.Errorf("restoring after About changed %s to %s", original, actual)
    }

    return w.checkHiddenZoom(original)
}

// checkHiddenZoom checks a maximized document across title bar changes
// while minimized. Only a real restore can consume the normal bounds.
func (w *window) checkHiddenZoom(original string) error {
    for _, theme := range []string{"native", "warp4"} {
        call("maximizeWindow")
        call("update")
        call("minimize")
        call("update")

        if err := w.selectTheme([]string{"theme", theme}); err != nil {
            return err
        }

        call("update")

        if call("wm", "state", ".") != "iconic" {
            return fmt.Errorf("switching to %s revealed the minimized editor", theme)
        }

        call("wm", "deiconify", ".")
        call("update")

        if call("frameMaximized") != "1" {
            return fmt.Errorf("the editor lost maximization after switching to %s", theme)
        }

        call("restoreWindow")
        call("update")

        if actual := call("wm", "geometry", "."); actual != original {
            return fmt.Errorf("restoring %s changed %s to %s", theme, original, actual)
        }
    }

    return nil
}

// checkToolbarMinimum shrinks a real document to its allowed width and
// checks the far edge of each PM button before restoring the original frame.
func (w *window) checkToolbarMinimum() error {
    original := call("wm", "geometry", ".")
    height := call("winfo", "height", ".")

    call("wm", "geometry", ".", "1x" + height)
    call("update")

    width := number(call("winfo", "width", ".tools"))
    extent := 0

    for _, button := range w.guest.Buttons {
        path := ".tools.b" + num(button.Handle)
        x := number(call("winfo", "x", path))
        size := number(call("winfo", "width", path))

        extent = max(extent, x + size)
    }

    call("wm", "geometry", ".", original)
    call("update")

    if extent == 0 || extent > width {
        return fmt.Errorf(
            "%s at %d dpi has a %d px toolbar for %d px of buttons",
            w.Theme,
            w.dpi,
            width,
            extent,
        )
    }

    return nil
}

// checkFixedClient verifies both axes of the actual Tk surface against the
// guest template and rejects a visible or enabled host resize grip.
func (w *window) checkFixedClient() error {
    //Tk delivers the new client bounds through the native Configure event
    call("update")

    view := w.guest.Canvas()
    width := number(call("winfo", "width", ".paper.view"))
    height := number(call("winfo", "height", ".paper.view"))

    if view == nil || !view.Dialog ||
        call("wm", "resizable", ".") != "0 0" ||
        call("winfo", "ismapped", ".edgese") != "0" {
        return fmt.Errorf("%s lost the fixed dialog frame", w.Theme)
    }

    if width != pixels(view.Width, w.dpi) || height != pixels(view.Height, w.dpi) {
        return fmt.Errorf(
            "%s client %dx%d does not match %dx%d PM pixels at %d dpi",
            w.Theme,
            width,
            height,
            view.Width,
            view.Height,
            w.dpi,
        )
    }

    return nil
}
