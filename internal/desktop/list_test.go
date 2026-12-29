package desktop

import (
    "fmt"
    "image"
    "strings"
)

// checkListWindow sends pointer events to the PMLIST.PAS client. The
// guest reads the selected handle, redraw count and two scroll axes back
// from the PM controls. Coordinates are in unscaled top-left client pels.
func (w *window) checkListWindow() error {
    baker := image.Pt(490, 67)  // Second measured owner-drawn row.
    down := image.Pt(624, 159)  // Vertical arrow of the owner-drawn list.
    right := image.Pt(189, 175) // Horizontal arrow of the plain list.

    if err := w.clickVisibleClient(baker); err != nil {
        return err
    }

    if err := w.checkListReadback("103 top 0 sel 1 tag 702 Baker", "WM_DRAWITEM 8 changes 2"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Top 5"); err != nil {
        return err
    }

    for _, pt := range []image.Point{down, right} {
        if err := w.clickVisibleClient(pt); err != nil {
            return err
        }
    }

    return w.checkListReadback("101 top 5 sel 0", "102 top 5 sel 0", "103 top 6 sel 1", "Scroll 1 0 0")
}

// checkListReadback invokes the sample's Read button and checks its visible
// labels after normalizing the spaces between the reported numbers.
func (w *window) checkListReadback(labels ...string) error {
    if err := w.clickGuestLabel("Read"); err != nil {
        return err
    }

    return w.checkProbeLabels(labels...)
}

// checkProbeLabels checks the visible report of a PMApp probe, ignoring
// differences in the amount of padding around numeric values.
func (w *window) checkProbeLabels(labels ...string) error {
    var lines []string

    client, _, _ := w.frameContent()

    for _, run := range client.Runs {
        lines = append(lines, strings.Join(strings.Fields(run.Text), " "))
    }

    text := strings.Join(lines, "\n")

    for _, label := range labels {
        if !strings.Contains(text, label) {
            return fmt.Errorf("probe did not report %q in %s", label, text)
        }
    }

    return nil
}

// checkListTouchpadWindow delivers a real Tk precise-scroll event to the
// visible list overlay and reads back the original guest's top and selection.
func (w *window) checkListTouchpadWindow() error {
    const downDelta = 0xffff // Tk packed dx=0, signed low word dy=-1.
    const upDelta = 1        // Tk packed dx=0, dy=+1.

    client, _, _ := w.frameContent()

    var target int
    var pt image.Point

    found := false

    for _, field := range client.Fields {
        if field.List && len(field.Choices) > 4 && (!found || field.X < pt.X) {
            target = field.Handle
            pt = image.Pt(field.ListAreas.Rows.X + field.ListAreas.Rows.W / 2, field.ListAreas.Rows.Y + field.RowHeight / 2)
            found = true
        }
    }

    if !found {
        return fmt.Errorf("no scrollable PMLIST")
    }

    current := func() (int, int, error) {
        c, _, _ := w.frameContent()

        for _, field := range c.Fields {
            if field.Handle == target {
                return field.ListTop, field.Selected, nil
            }
        }

        return 0, 0, fmt.Errorf("PMLIST control disappeared")
    }
    first, selected, err := current()

    if err != nil {
        return err
    }

    send := func(delta int) error {
        const canvas = ".paper.view"

        x := number(call("winfo", "rootx", canvas)) + pixels(pt.X, w.dpi)
        y := number(call("winfo", "rooty", canvas)) + pixels(pt.Y, w.dpi)
        widget := call("winfo", "containing", num(x), num(y))

        if !strings.HasPrefix(widget, canvas + ".") {
            return fmt.Errorf("not a visible list widget: %q", widget)
        }

        call("event", "generate", widget, "<TouchpadScroll>", "-delta", num(delta))
        call("update")

        return w.dispatchClientInput()
    }

    if err = send(downDelta); err != nil {
        return err
    }

    top, row, err := current()

    if err != nil || top != first + 1 || row != selected {
        return fmt.Errorf("trackpad down: top=%d selected=%d want %d/%d, %v", top, row, first + 1, selected, err)
    }

    if err = send(upDelta); err != nil {
        return err
    }

    top, row, err = current()

    if err != nil || top != first || row != selected {
        return fmt.Errorf("trackpad up: top=%d selected=%d want %d/%d, %v", top, row, first, selected, err)
    }

    fmt.Println("Original PMLIST: precise trackpad down/up changes guest top row, selection unchanged")

    return nil
}
