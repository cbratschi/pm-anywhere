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

    if err = m.Run(); err != nil {
        return err
    }

    if dialogs := m.TakeDialogs(); len(dialogs) != 0 {
        return fmt.Errorf("unexpected startup message %v", dialogs)
    }

    w := window{Options: Options{Theme: "warp4", Language: "en"}, guest: m, dpi: 96}

    defer w.surface.layer.close()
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
            call("update", "idletasks")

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

        if call("wm", "resizable", ".") != "0 0" {
            return fmt.Errorf("fixed-size mixer permits resizing")
        }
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

            if len(fields) == 0 || call("winfo", "exists", ".paper.view.f"+num(fields[0].Handle)) != "1" {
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

    return nil
}
