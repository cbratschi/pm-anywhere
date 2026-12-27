package desktop

import (
    "fmt"
    "os"
    "path/filepath"
    "runtime"
    "strings"

    "pmanywhere/internal/pmfont"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkSideButtons exercises both Windows mouse message formats when available.
var checkSideButtons func(*window) error

// checkBrowserWindow runs on the Tk startup thread after the frame test.
// Reuse its withdrawn root, exercising the real guest and both frame modes.
func checkBrowserWindow() (err error) {
    path := os.Getenv("PMANYWHERE_TEST_FONT")

    if custom := os.Getenv("PMANYWHERE_TEST_FACE"); custom != "" {
        path = custom
    }

    if path != "" {
        data, err := os.ReadFile(path)
        if err != nil {
            return err
        }

        if err := pmfont.Install(data); err != nil {
            return err
        }

        defer pmfont.Install(nil)
    }

    const archive = "../../apps/fbrowser.zip"

    if _, err := os.Stat(archive); os.IsNotExist(err) {
        return nil
    }

    if runtime.GOOS == "windows" && os.Getenv("PMANYWHERE_UNICORN") == "" {
        dll, err := filepath.Abs("../../release/unicorn.dll")
        if err != nil {
            return err
        }

        if err := os.Setenv("PMANYWHERE_UNICORN", dll); err != nil {
            return err
        }

        defer os.Unsetenv("PMANYWHERE_UNICORN")
    }

    defer func() {
        if fault := recover(); fault != nil {
            err = fmt.Errorf("File Browser widget check: %v", fault)
        }
    }()

    name, data, err := program.Read(archive, "FBROWSER.EXE")
    if err != nil {
        return err
    }

    m, err := pm.New(name, data, "C:\\")
    if err != nil {
        return err
    }
    defer m.Close()

    if _, err = m.Drive.Put("NOTES.TXT", []byte("Hello")); err != nil {
        return err
    }

    if err = m.Run(); err != nil {
        return err
    }

    w := window{Options: Options{Language: "en", Theme: "warp4"}, guest: m}

    defer w.surface.layer.close()
    defer w.closeOwners(0)
    defer call("wm", "withdraw", ".")

    for _, dpi := range []int{96, 144} {
        w.dpi = dpi

        call("setDensity", num(dpi))

        for _, theme := range []string{"native", "warp4"} {
            w.Theme = theme

            w.controls()
            w.refresh()
            call("showWindow")
            call("update")

            if err := w.checkToolbarMinimum(); err != nil {
                return err
            }

            v := m.Browser()
            label := v.ToolText[0]

            if theme == "warp4" &&
                call("image", "width", "warpCaption") != num(pixels(pmfont.Caption.Metrics().Width(m.Title()), dpi)) {
                return fmt.Errorf("wrong Warp 4 title at %d dpi", dpi)
            }

            if call("image", "width", "pmText0") != num(pixels(label.Font.Metrics().Width(label.Text), dpi)) {
                return fmt.Errorf("wrong caption width at %d dpi", dpi)
            }

            if err = m.EnterAddress("C:\\NOTES.TXT"); err != nil {
                return err
            }

            w.refresh()
            // Changing directories rebuilds the drive buttons and toolbar.
            call("update", "idletasks")
            // Exercise the Tk arrow binding at the device position of the
            // guest-painted SBMP_COMBODOWN glyph.
            call("set", "::pending", "")

            sendPointer(
                ".tools.gpi",
                "<ButtonRelease-1>",
                v.Field.X + v.Field.W - 8,
                m.ToolbarHeight() / 2,
                dpi,
            )

            if call("set", "::pending") != "history" {
                return fmt.Errorf(
                    "toolbar pointer at %d dpi, %s, pending %q area %q mapped %s geom %s",
                    dpi,
                    theme,
                    call("set", "::pending"),
                    call("set", "::dropRegion"),
                    call("winfo", "ismapped", ".tools.gpi"),
                    call("winfo", "geometry", ".tools.gpi"),
                )
            }

            if err = w.dispatch([]string{call("nextEvent")}); err != nil {
                return err
            }

            w.refresh()
            call("update", "idletasks")

            if call("winfo", "ismapped", ".pmPopup") != "1" ||
                call("winfo", "width", ".pmPopup") != num(pixels(v.Field.W, dpi)) {
                return fmt.Errorf("popup geometry at %d dpi, %s", dpi, theme)
            }

            for _, vk := range []string{"22", "30"} {
                if err = w.dispatch([]string{"popupKey", vk}); err != nil {
                    return err
                }

                w.refresh()
            }

            if call(".tools.address", "get") != "C:\\" || call("winfo", "manager", ".pmPopup") != "" {
                return fmt.Errorf("history navigation at %d dpi, %s", dpi, theme)
            }
        }
    }

    if checkSideButtons != nil {
        if err := checkSideButtons(&w); err != nil {
            return err
        }
    }

    if err := w.checkBrowserMouse(); err != nil {
        return err
    }

    return m.Quit()
}

// sendPointer delivers a Tk event at logical guest coordinates. Pair a
// button release with its press so it represents a complete click.
func sendPointer(path, kind string, x, y, dpi int) {
    left, top := num(pixels(x, dpi)), num(pixels(y, dpi))

    if kind == "<ButtonRelease-1>" {
        call("event", "generate", path, "<ButtonPress-1>", "-x", left, "-y", top)
    }

    call("event", "generate", path, kind, "-x", left, "-y", top)
}

// gesture sends an event at guest coordinates and dispatches the expected PM
// action. It returns an error if the event is missing, unexpected or fails.
func (w *window) gesture(path, kind string, x, y int, name string) error {
    //let Tk process queued X11 grab changes before the next synthetic click
    call("update")
    call("set", "::pending", "")

    sendPointer(path, kind, x, y, w.dpi)

    if call("set", "::pending") == "" {
        return fmt.Errorf("no %s event from %s", name, path)
    }

    event := strings.Fields(call("nextEvent"))

    if event[0] != name {
        return fmt.Errorf("wanted %s, got %v", name, event)
    }

    return w.dispatch(event)
}

// checkBookmarkContext sends a real Tk secondary click with no preceding
// motion. Both guest layers must be painted until Escape restores the owner.
func (w *window) checkBookmarkContext(root *pm.PopupView) error {
    for _, row := range root.Runs {
        if row.Text != "My Homepage" {
            continue
        }

        x := row.X + 1
        y := row.Y + row.Font.Metrics().Height() / 2

        if err := w.gesture(".pmPopup", "<ButtonPress-3>", x, y, "popupContextAt"); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        menu := w.guest.Browser().Popup

        if menu == nil ||
            len(menu.Parents) != 1 ||
            menu.Parents[0].Handle != root.Handle ||
            call("winfo", "ismapped", ".pmParent1") != "1" ||
            call(".pmParent1", "find", "all") == "" {
            return fmt.Errorf("the bookmark context menu did not paint above its owner")
        }

        if err := w.gesture(".pmPopup", "<KeyPress-Escape>", x, y, "popupKey"); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        if parent := w.guest.Browser().Popup; parent == nil || parent.Handle != root.Handle {
            return fmt.Errorf("Escape did not restore the bookmark menu")
        }

        return nil
    }

    return fmt.Errorf("no editable link in the bookmark fixture")
}

// checkBookmarkCascade tracks a real PMApp timer and ensures the original
// bookmark canvas stays mapped while the pointer moves into its submenu.
func (w *window) checkBookmarkCascade(root *pm.PopupView) error {
    item := call(".pmPopup", "find", "all")

    call("set", "::popupUnmaps", "0")
    call("bind", ".pmPopup", "<Unmap>", "incr ::popupUnmaps")

    defer call("bind", ".pmPopup", "<Unmap>", "")

    for _, row := range root.Runs {
        if err := w.guest.PopupMove(root.Handle, row.X + 1, row.Y + 3); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        p := w.guest.Browser().Popup

        if p == nil {
            return fmt.Errorf("bookmark dismissed over %q", row.Text)
        }

        if p.Serial == 0 {
            continue
        }

        if err := w.guest.PopupTimeout(p.Handle, p.Serial); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        child := w.guest.Browser().Popup

        if child == nil || len(child.Parents) != 1 || len(child.Runs) == 0 {
            return fmt.Errorf("missing submenu for %q", row.Text)
        }

        first := child.Runs[0]

        for offset := 0; offset < 4; offset++ {
            if err := w.guest.PopupMove(child.Handle, first.X + offset, first.Y + 3); err != nil {
                return err
            }

            w.refresh()
            call("update", "idletasks")

            if call("winfo", "ismapped", ".pmParent1") != "1" ||
                call(".pmPopup", "find", "all") != item ||
                call("set", "::popupUnmaps") != "0" {
                return fmt.Errorf("bookmark canvas replaced over %q", row.Text)
            }
        }

        for _, key := range []string{"<KeyPress-Right>", "<KeyPress-space>"} {
            if err := w.checkBookmarkKey("<KeyPress-Left>", root.Handle); err != nil {
                return err
            }

            if err := w.checkBookmarkKey(key, child.Handle); err != nil {
                return err
            }
        }

        return w.checkBookmarkKey("<KeyPress-Left>", root.Handle)
    }

    return fmt.Errorf("no bookmark started a cascade timer")
}

// checkBookmarkKey sends a key to the popup canvas that owns keyboard focus.
// It reports an error if Tk fails to deliver it or the guest selects another menu.
func (w *window) checkBookmarkKey(key string, want int) error {
    //keyboard events go to the focused window and ignore pointer coordinates
    const unusedPosition = 0

    if err := w.gesture(".pmPopup", key, unusedPosition, unusedPosition, "popupKey"); err != nil {
        return err
    }

    w.refresh()
    call("update", "idletasks")

    popup := w.guest.Browser().Popup

    if popup == nil || popup.Handle != want || len(popup.Marks) == 0 {
        return fmt.Errorf("bookmark key %s did not activate menu %d", key, want)
    }

    return nil
}

// checkTreeContext opens the resource menu twice. Escape must release the
// pointer and Return must deliver Rescan before the delayed dismissal.
func (w *window) checkTreeContext() error {
    for _, key := range []string{"Escape", "Return"} {
        if err := w.gesture(".paper.view", "<Button-3>", 26, 32, "context"); err != nil {
            return err
        }

        if w.guest.Context == nil {
            return fmt.Errorf("missing tree menu")
        }

        w.showNotifications()
        call("update", "idletasks")

        if call("winfo", "ismapped", ".pmMenu0") != "1" ||
            call(".pmMenu0.rows", "find", "withtag", "row0") == "" ||
            call(".pmContext", "entrycget", "0", "-label") != "Rescan" {
            return fmt.Errorf("tree menu did not paint Rescan")
        }

        call("set", "::pending", "")
        call("pmMenu::key", "Down")
        call("pmMenu::key", key)
        call("update", "idletasks")

        executed := false

        for call("set", "::pending") != "" {
            event := strings.Fields(call("nextEvent"))

            if event[0] == "command" {
                if executed || w.guest.Context == nil ||
                    event[1] != num(w.guest.Context.Items[0].ID) {
                    return fmt.Errorf("unexpected tree command %v", event)
                }

                executed = true
            }

            if err := w.dispatch(event); err != nil {
                return err
            }
        }

        if executed != (key == "Return") || w.guest.Context != nil ||
            call("winfo", "ismapped", ".pmMenu0") != "0" || call("grab", "current", ".") != "" {
            return fmt.Errorf("tree menu failed to finish on %s", key)
        }
    }

    return nil
}

// checkBrowserMouse checks that popup and toolbar changes preserve the frame.
func (w *window) checkBrowserMouse() error {
    addr := call("winfo", "id", ".tools.address")

    if err := w.checkTreeContext(); err != nil {
        return err
    }

    if err := w.gesture(".tools.gpi", "<ButtonRelease-1>", 14, 12, "bookmarks"); err != nil {
        return err
    }

    p := w.guest.Browser().Popup

    if p == nil || len(p.Runs) < 2 || len(p.Marks) == 0 {
        return fmt.Errorf("missing first bookmark paint")
    }

    w.refresh()
    call("update", "idletasks")

    if call("winfo", "ismapped", ".pmPopup") != "1" || call(".pmPopup", "find", "all") == "" {
        return fmt.Errorf("blank bookmark canvas")
    }

    if err := w.checkBookmarkContext(p); err != nil {
        return err
    }

    if err := w.checkBookmarkCascade(p); err != nil {
        return err
    }

    if err := w.guest.DismissPopup(); err != nil {
        return err
    }

    if err := w.guest.EnterAddress("about:settings(general)"); err != nil {
        return err
    }

    w.refresh()
    call("update", "idletasks")

    fields := w.guest.Browser().Fields

    if len(fields) < 2 || call("winfo", "ismapped", ".paper.view.f" + num(fields[0].Handle)) != "1" {
        return fmt.Errorf("settings fields missing")
    }

    if err := w.guest.EnterAddress("about:settings(replacelist)"); err != nil {
        return err
    }

    w.refresh()
    call("update", "idletasks")

    fields = w.guest.Browser().Fields

    if len(fields) == 0 || !fields[0].List ||
        call(".paper.view.f" + num(fields[0].Handle), "get", "0") != "localhost" {
        return fmt.Errorf("replace list is empty")
    }

    if addr != call("winfo", "id", ".tools.address") {
        return fmt.Errorf("address widget replaced during toolbar update")
    }

    if err := w.guest.EnterAddress("C:\\"); err != nil {
        return err
    }

    if err := w.checkBookmarkEdit(); err != nil {
        return err
    }

    return w.checkBrowserFrames()
}

// bookmarkGesture dispatches a button to a visible label using the original
// guest font metrics. It exercises Tk's bindings without moving the desktop pointer.
func (w *window) bookmarkGesture(caption, button, action string) error {
    browser := w.guest.Browser()

    if browser == nil || browser.Popup == nil {
        return fmt.Errorf("missing bookmark menu for %q", caption)
    }

    for _, run := range browser.Popup.Runs {
        if run.Text != caption {
            continue
        }

        x := run.X + run.Font.Metrics().Width(caption) / 2
        y := run.Y + run.Font.Metrics().Height() / 2

        //Tk keeps the root canvas mapped and raises a new layer for each submenu
        layer := ".pmPopup"

        if depth := len(browser.Popup.Parents); depth > 0 {
            layer = ".pmParent" + num(depth)
        }

        if err := w.gesture(layer, button, x, y, action); err != nil {
            return err
        }

        w.refresh()

        //process the new top-level window's Map event before sending the next click
        call("update")

        return nil
    }

    return fmt.Errorf("missing bookmark command %q", caption)
}

// checkBookmarkEdit opens the reused popup before any motion and tests both
// dialog buttons. Only the isolated virtual session receives the rename.
func (w *window) checkBookmarkEdit() error {
    const (
        original      = "My Homepage"
        renamed       = "Local Bookmark"
        firstPosition = "0" // Tk entry indexes start at the first character.
    )

    w.refresh()

    if err := w.guest.Bookmarks(); err != nil {
        return err
    }

    w.refresh()

    for _, command := range []string{"Cancel", "Ok"} {
        if err := w.bookmarkGesture(original, "<ButtonPress-3>", "popupContextAt"); err != nil {
            return err
        }

        if err := w.bookmarkGesture("Edit...", "<ButtonRelease-1>", "popupClickAt"); err != nil {
            return err
        }

        canvas := w.guest.Canvas()

        if !w.guest.Modal() || canvas == nil || len(canvas.Fields) == 0 {
            return fmt.Errorf("missing bookmark editor")
        }

        field := canvas.Fields[0]
        editor := ".paper.view.f" + num(field.Handle)

        if call(editor, "get") != "My ~Homepage" {
            return fmt.Errorf("unexpected bookmark name after reopening the editor")
        }

        if err := w.clickClient(field.X + field.W / 2, field.Y + field.H / 2); err != nil {
            return err
        }

        if call("focus") != editor {
            return fmt.Errorf("the bookmark name entry did not receive focus")
        }

        call(editor, "delete", firstPosition, "end")
        call(editor, "insert", firstPosition, renamed)

        if err := w.clickGuestLabel(command); err != nil {
            return err
        }

        if w.guest.Modal() || !w.guest.InBrowser() || len(w.owners) != 0 {
            return fmt.Errorf("%s did not return focus to File Browser", command)
        }
    }

    if err := w.bookmarkGesture(renamed, "<ButtonPress-3>", "popupContextAt"); err != nil {
        return err
    }

    return w.guest.DismissPopup()
}

// checkBrowserFrames switches between guest frames using the host's system
// menu and closes the original frame before the second one.
func (w *window) checkBrowserFrames() error {
    m := w.guest
    first := m.FrameHandle()

    for _, row := range m.Browser().Runs {
        if row.Text != "NOTES.TXT" {
            continue
        }

        if err := m.ContextAt(row.X + 3, row.Y + 4); err != nil {
            return err
        }

        if err := m.Command(100); err != nil {
            return err
        }

        break
    }

    w.refresh()
    call("update", "idletasks")

    second := m.FrameHandle()

    if second == first || !m.HasPreviousFrame() {
        return fmt.Errorf("new window did not create a frame")
    }

    call("set", "::pending", "")
    call(".system", "invoke", "1   *")

    if err := w.dispatch(strings.Fields(call("nextEvent"))); err != nil {
        return err
    }

    w.refresh()

    if m.FrameHandle() != second {
        return fmt.Errorf("unexpected active frame")
    }

    call("set", "::pending", "")
    call(".system", "invoke", "2   *")

    if err := w.dispatch(strings.Fields(call("nextEvent"))); err != nil {
        return err
    }

    w.refresh()

    if m.FrameHandle() != first {
        return fmt.Errorf("failed to reactivate original frame")
    }

    if err := w.dispatch([]string{"close"}); err != nil {
        return err
    }

    w.refresh()

    if m.FrameHandle() != second || m.ExitCode >= 0 {
        return fmt.Errorf("closing one frame ended the process")
    }

    return nil
}
