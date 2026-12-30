package desktop

import (
    "fmt"
    "image"
    "strings"
    "time"

    pm "pmanywhere/runtime"
)

// dragProbe sends the motion and release to the press widget, including
// points beyond its parent. The PM owner decides whether the press commits.
func (w *window) dragProbe(widget string, from, to image.Point) error {
    for _, step := range []struct {
        event string
        pt    image.Point
    }{{
        event: "<ButtonPress-1>",
        pt:    from,
    }, {
        event: "<B1-Motion>",
        pt:    to,
    }, {
        event: "<ButtonRelease-1>",
        pt:    to,
    }} {
        x := pixels(step.pt.X, w.dpi)
        y := pixels(step.pt.Y, w.dpi)

        call("event", "generate", widget, step.event, "-x", num(x), "-y", num(y))
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }
    }

    return nil
}

// checkBandWindow compares both PMBAND rows through their actual Tk windows.
func (w *window) checkBandWindow() error {
    client, strip, _ := w.frameContent()

    if client == nil || strip == nil {
        return fmt.Errorf("PMBAND did not show both rows")
    }

    if err := w.checkBandRow(".tools", ".tools.background", "Upper frame", "upper", strip); err != nil {
        return err
    }

    if err := w.checkBandRow(".paper.view", ".paper.view", "Client", "client", client); err != nil {
        return err
    }

    return w.checkBandCovers()
}

// checkBandRow tests the same WC_BUTTON, spin, slider, list and edit
// behavior through each parent. PMBAND reports the values on demand.
func (w *window) checkBandRow(parent, widget, title, initial string, view *pm.ClientView) error {
    const (
        start = "0" // First Tk character.
        draft = "plans"
        rows  = ".pmChoices.rows"
    )

    //the points are inside the faces defined in PMBAND.PAS, in top-left pels
    check := image.Pt(191, 22)
    radio := image.Pt(399, 22)
    up := image.Pt(227, 75)
    down := image.Pt(236, 84)
    arm := image.Pt(320, 130)
    beyond := image.Pt(450, 158)
    arrow := image.Pt(133, 74)
    earth := image.Pt(466, 101)
    button := image.Pt(550, 22)

    read := func(first, values string) error {
        if err := w.clickVisiblePoint(parent, button); err != nil {
            return err
        }

        return w.checkProbeLabels(title + " Read " + first, values)
    }

    if err := w.dragProbe(widget, check, radio); err != nil {
        return err
    }

    if err := w.dragProbe(widget, up, down); err != nil {
        return err
    }

    if err := read("1 Check 0 A 1 B 0 Choice Red List Mercury", "Spin 5 Slider 5 Entry [" + initial + "]"); err != nil {
        return err
    }

    for _, point := range []image.Point{check, radio, up} {
        if err := w.clickVisiblePoint(parent, point); err != nil {
            return err
        }
    }

    if err := w.dragProbe(widget, arm, beyond); err != nil {
        return err
    }

    if err := read("2 Check 1 A 0 B 1 Choice Red List Mercury", "Spin 6 Slider 10 Entry [" + initial + "]"); err != nil {
        return err
    }

    if err := w.clickVisiblePoint(parent, arrow); err != nil {
        return err
    }

    if call("winfo", "exists", rows) != "1" {
        return fmt.Errorf("%s drop-down did not open", title)
    }

    call("event", "generate", rows, "<KeyPress-Down>")
    call("event", "generate", rows, "<KeyPress-Return>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if err := w.clickVisiblePoint(parent, earth); err != nil {
        return err
    }

    if err := read("3 Check 1 A 0 B 1 Choice Green List Earth", "Spin 6 Slider 10 Entry [" + initial + "] Focus List"); err != nil {
        return err
    }

    var entry pm.FieldView

    for _, field := range view.Fields {
        if field.Text == initial {
            entry = field
        }
    }

    if entry.Text != initial {
        return fmt.Errorf("missing %s entry", title)
    }

    pt := image.Pt(entry.X + entry.W / 2, entry.Y + entry.H / 2)

    if err := w.clickVisiblePoint(parent, pt); err != nil {
        return err
    }

    path := parent + ".f" + num(entry.Handle)

    call("pmEditor::select", path, start, num(len(initial)))

    for _, key := range draft {
        call("event", "generate", path, "<KeyPress-" + string(key) + ">")
        call("update")
    }

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if err := read("4 Check 1 A 0 B 1 Choice Green List Earth", "Spin 6 Slider 10 Entry [plans] Focus Entry"); err != nil {
        return err
    }

    if call("focus") != path {
        return fmt.Errorf("%s lost keyboard focus to %s after Read", title, call("focus"))
    }

    call("event", "generate", path, "<Shift-KeyPress-Left>")
    call("event", "generate", path, "<KeyPress-t>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if err := read("5 Check 1 A 0 B 1 Choice Green List Earth", "Spin 6 Slider 10 Entry [plant] Focus Entry"); err != nil {
        return err
    }

    if err := w.clickVisiblePoint(parent, radio); err != nil {
        return err
    }

    return read("6 Check 1 A 0 B 1 Choice Green List Earth", "Spin 6 Slider 10 Entry [plant] Focus B")
}

// checkBandCovers follows two visible parts of one button before hiding
// the entire face while the host is delivering the original press.
func (w *window) checkBandCovers() error {
    const (
        detached = ".tools.background"
        button   = "Read upper"
        cover    = "Cover"
        delay    = "After 2s"
        timeout  = 5 * time.Second       // Allow PMBAND's 2-second timer and one redraw.
        cycle    = 20 * time.Millisecond // Service the Tk and PM queues during capture.
    )

    //both buttons occupy logical x=500..599. The middle cover spans 532..567.
    center := image.Pt(550, 22)
    left := image.Pt(515, center.Y)
    right := image.Pt(590, center.Y)

    if err := w.clickGuestLabel(cover); err != nil {
        return err
    }

    for _, parent := range []string{".tools", ".paper.view"} {
        for _, pt := range []image.Point{center, left, right} {
            if err := w.clickVisiblePoint(parent, pt); err != nil {
                return err
            }
        }
    }

    const (
        top  = "Upper frame Read 8 "
        body = "Client Read 8 "
    )

    if err := w.checkProbeLabels(top, body); err != nil {
        return err
    }

    if err := w.clickGuestLabel(delay); err != nil {
        return err
    }

    x := number(call("winfo", "rootx", ".tools")) + pixels(right.X, w.dpi)
    y := number(call("winfo", "rooty", ".tools")) + pixels(right.Y, w.dpi)
    held := call("winfo", "containing", num(x), num(y))

    if held == detached || !strings.HasPrefix(held, ".tools.") {
        return fmt.Errorf("missing clipped toolbar button at %v", right)
    }

    event := func(name string) error {
        localX := x - number(call("winfo", "rootx", held))
        localY := y - number(call("winfo", "rooty", held))

        call("event", "generate", held, name, "-x", num(localX), "-y", num(localY))
        call("update")

        return w.dispatchClientInput()
    }

    if err := event("<ButtonPress-1>"); err != nil {
        return err
    }

    deadline := time.Now().Add(timeout)

    for call("winfo", "containing", num(x), num(y)) != detached {
        if time.Now().After(deadline) {
            return fmt.Errorf("%s remained exposed during a press", button)
        }

        time.Sleep(cycle)

        if _, err := w.guest.WakeWorker(); err != nil {
            return err
        }

        w.refresh()
        call("update")
    }

    if call("winfo", "exists", held) != "1" {
        return fmt.Errorf("lost %s before release", held)
    }

    if err := event("<ButtonRelease-1>"); err != nil {
        return err
    }

    if err := w.checkProbeLabels(top, body); err != nil {
        return err
    }

    if err := w.clickGuestLabel(cover); err != nil {
        return err
    }

    if err := w.clickVisiblePoint(".tools", center); err != nil {
        return err
    }

    return w.checkProbeLabels("Upper frame Read 9 ", body)
}
