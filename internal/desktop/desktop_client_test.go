package desktop

import (
    "fmt"
    "image"
    "os"
    "strings"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkFBCenterWindow opens the original desktop window in its virtual directory.
func checkFBCenterWindow() error {
    const (
        archive = "../../apps/fbrowser.zip"
        member  = "FBCENTER.EXE"
    )

    packed, err := program.ReadFile(archive)

    if os.IsNotExist(err) {
        return nil
    }

    if err != nil {
        return err
    }

    name, data, err := program.Decode(archive, packed, member)

    if err != nil {
        return err
    }

    inputs, err := program.ArchiveInputs(packed, member)

    if err != nil {
        return err
    }

    m, err := pm.NewWithDirectory(name, data, "", inputs.Libraries, inputs.Directory)

    if err != nil {
        return err
    }

    defer m.Close()

    m.SetSessionPrograms(inputs.SessionImages)
    inputs.Times.Apply(m.Drive)

    return checkPMWindow(m, (*window).checkDesktopEdge)
}

// checkDesktopEdge moves the guest bar with its Settings dialog. A popup
// can be taller than the owner or to its left. Returning from Settings
// must leave the same window, entry and original size on the new edge.
func (w *window) checkDesktopEdge() error {
    for i, edge := range []string{"Bottom", "Top", "Right", "Left", "Bottom"} {
        if i != 0 {
            if err := w.moveDesktopBar(edge); err != nil {
                return err
            }
        }

        if err := w.checkDesktopPopup(edge); err != nil {
            return err
        }
    }

    if err := w.checkPopupReopen(); err != nil {
        return err
    }

    return w.checkCompanionProgram()
}

// checkDesktopPopup checks the unframed root and its separate guest-drawn menu.
func (w *window) checkDesktopPopup(edge string) error {
    const (
        mapped  = "1" // Tk result for a mapped widget.
        pane    = ".paper.view"
        menu    = ".pmPopupHost.view"
        noPoint = 0 // An Escape key carries no pointer coordinates.
    )

    p := w.placement
    work := strings.Fields(call("monitorArea"))
    area := image.Rect(0, 0, number(work[2]), number(work[3])).Add(image.Pt(number(work[0]), number(work[1])))
    rect := func(widget string) image.Rectangle {
        origin := image.Pt(number(call("winfo", "rootx", widget)), number(call("winfo", "rooty", widget)))
        size := image.Pt(number(call("winfo", "width", widget)), number(call("winfo", "height", widget)))

        return image.Rectangle{Min: origin, Max: origin.Add(size)}
    }

    bar := rect(pane)
    sides := map[string]bool{
        "Bottom": bar.Max.Y == area.Max.Y,
        "Top":    bar.Min.Y == area.Min.Y,
        "Right":  bar.Max.X == area.Max.X,
        "Left":   bar.Min.X == area.Min.X,
    }

    if !p.Visible || !bar.In(area) || !sides[edge] ||
        bar.Dx() != pixels(p.Width, w.dpi) || bar.Dy() != pixels(p.Height, w.dpi) ||
        call("winfo", "ismapped", ".caption") == mapped || call("winfo", "ismapped", ".edgew") == mapped {
        return fmt.Errorf("bar %v at %s does not fit work area %v with placement %+v", bar, edge, area, p)
    }

    if err := w.clickGuestLabel("Start"); err != nil {
        return err
    }

    client, _, popup := w.frameContent()

    if client == nil || popup == nil || call("winfo", "exists", menu) != mapped || call("winfo", "ismapped", menu) != mapped {
        return fmt.Errorf("missing %s desktop popup", edge)
    }

    bounds := rect(menu)
    dpi := rasterDPI(w.dpi)
    backing := w.rasters.backingSize("popupRaster" + menu)
    want := image.Pt(pixels(popup.W, dpi), pixels(popup.H, dpi))

    if dpi > w.dpi && backing != want {
        return fmt.Errorf("popup backing at %s has %v pixels, want %v", edge, backing, want)
    }

    if !bounds.In(area) || bounds.In(bar) ||
        bounds.Dx() != pixels(popup.W, w.dpi) || bounds.Dy() != pixels(popup.H, w.dpi) {
        return fmt.Errorf("desktop popup at %s clipped to %v with owner at %v", edge, bounds, bar)
    }

    if err := w.gesture(pane, "<KeyPress-Escape>", noPoint, noPoint, "key"); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if call("winfo", "ismapped", menu) == mapped || w.guest.Canvas().Popup != nil {
        return fmt.Errorf("Escape retained a popup on %s", edge)
    }

    return nil
}

// moveDesktopBar selects the next guest position from the context menu.
func (w *window) moveDesktopBar(edge string) error {
    const (
        pane       = ".paper.view"
        rows       = ".pmChoices.rows"
        startInset = 5   // Inside FBCenter's Start caption.
        oneField   = 1   // The Position drop-down in Settings.
        homeRow    = "0" // Tk index of the first option.
        arrowInset = 7   // Inside the arrow's 17-pel face.
    )

    view := w.guest.Canvas()

    var at image.Point

    for _, run := range view.Runs {
        if run.Text == "Start" {
            at = image.Pt(run.Left() + startInset, run.Y + startInset)

            break
        }
    }

    if at == (image.Point{}) {
        return fmt.Errorf("missing Start label before %s", edge)
    }

    if err := w.gesture(pane, "<Button-3>", at.X, at.Y, "context"); err != nil {
        return err
    }

    w.showNotifications()
    call("update")
    call("set", "::pending", "")
    call("pmMenu::key", "Down")
    call("pmMenu::key", "Return")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    dialog := w.guest.Canvas()

    if w.guest.Title() != "Settings" || dialog == nil || len(dialog.Fields) != oneField {
        return fmt.Errorf("missing Settings before %s", edge)
    }

    position := dialog.Fields[0]
    arrow := image.Pt(position.X + position.W - arrowInset, position.Y + position.H / 2)

    if err := w.clickVisibleClient(arrow); err != nil {
        return err
    }

    if call("winfo", "exists", rows) != "1" {
        return fmt.Errorf("Position drop-down failed at %s", edge)
    }

    //cancel the selection before checking that the next opening can commit
    call("event", "generate", rows, "<KeyPress-Home>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if call(rows, "curselection") != homeRow {
        return fmt.Errorf("Home did not reach the first row at %s", edge)
    }

    call("event", "generate", rows, "<KeyPress-Escape>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if w.guest.Canvas().Fields[0].Text != position.Text {
        return fmt.Errorf("Escape committed the temporary choice at %s", edge)
    }

    if err := w.clickVisibleClient(arrow); err != nil {
        return err
    }

    key := "<KeyPress-Down>"

    if edge == "Bottom" {
        key = "<KeyPress-Home>"
    }

    call("event", "generate", rows, key)
    call("event", "generate", rows, "<KeyPress-Return>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if selected := w.guest.Canvas().Fields[0].Text; selected != edge {
        return fmt.Errorf("Position displayed %s, wanted %s", selected, edge)
    }

    return w.clickGuestLabel("Ok")
}

// checkPopupReopen dismisses a desktop popup with one outside press, then
// immediately clicks the same point. Only the latter belongs to the client.
func (w *window) checkPopupReopen() error {
    const (
        pane    = ".paper.view"
        first   = 1000 // Synthetic Tk timestamps in milliseconds.
        dismiss = 2000 // A separate press beyond the double-click interval.
        reopen  = 2100 // Within that interval at exactly the same position.
        held    = 20   // Time from button down to release, in milliseconds.
    )

    for _, run := range w.guest.Canvas().Runs {
        if run.Text != "Start" {
            continue
        }

        x := num(pixels(run.Left() + run.Width() / 2, w.dpi))
        y := num(pixels(run.Y + run.Font.Metrics().Height() / 2, w.dpi))

        for _, stamp := range []int{first, dismiss, reopen} {
            call("set", "::pending", "")
            call("event", "generate", pane, "<ButtonPress-1>", "-time", num(stamp), "-x", x, "-y", y)
            call("event", "generate", pane, "<ButtonRelease-1>", "-time", num(stamp + held), "-x", x, "-y", y)
            call("update")

            pending := call("set", "::pending")

            if stamp == dismiss && !strings.Contains(pending, "dismissPopup") {
                return fmt.Errorf("outside press did not dismiss popup: %q", pending)
            }

            if err := w.dispatchClientInput(); err != nil {
                return err
            }

            if (w.guest.Canvas().Popup != nil) != (stamp != dismiss) {
                return fmt.Errorf("popup state after %d ms: %q", stamp, pending)
            }
        }

        if err := w.guest.DismissPopup(); err != nil {
            return err
        }

        w.refresh()
        call("update")

        return nil
    }

    return fmt.Errorf("missing Start label")
}
