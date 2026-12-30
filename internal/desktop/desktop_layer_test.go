package desktop

import (
    "fmt"
    "image"
)

// checkDeskWindow drives PMDESK through the ordinary client bindings.
// The overlap swaps between a focused desktop window and its owner.
// The independent transparent window must pass a click through to PM.
func (w *window) checkDeskWindow() error {
    const (
        overlapX   = 170 // PMDESK's overlapping desktop rectangles.
        throughX   = 372 // Inside the independent HT_TRANSPARENT badge.
        sampleY    = 145 // Common horizontal scan line in PM client pels.
        keyboard   = ".pmPopup"
        front      = ".pmParent1"
        mapped     = "1" // Tk's true value from winfo ismapped.
        unused     = 0   // Keyboard events carry no pointer sample.
        windowName = ".paper.view"
    )

    client, _, _ := w.frameContent()
    overlap := image.Pt(overlapX, client.Height - 1 - sampleY)
    badge := image.Pt(throughX, overlap.Y)

    if err := w.clickGuestLabel("Show layers"); err != nil {
        return err
    }

    if err := w.clickVisibleClient(overlap); err != nil {
        return err
    }

    if err := w.checkProbeLabels("Press on Right", "Hit and flags Down 912/0 Up 912/0 Click 912/0"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Swap order"); err != nil {
        return err
    }

    if err := w.clickVisibleClient(overlap); err != nil {
        return err
    }

    if err := w.checkProbeLabels("Press on Left", "Hit and flags Down 701/0 Up 701/0 Click 701/0"); err != nil {
        return err
    }

    if err := w.clickVisibleClient(badge); err != nil {
        return err
    }

    if err := w.checkProbeLabels("Press on client"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Hide layers"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Cascade"); err != nil {
        return err
    }

    check := func(label string) error {
        x := number(call("winfo", "rootx", windowName)) + pixels(overlap.X, w.dpi)
        y := number(call("winfo", "rooty", windowName)) + pixels(overlap.Y, w.dpi)
        widget := call("winfo", "containing", num(x), num(y))
        _, _, active := w.frameContent()

        if call("focus") != keyboard || call("winfo", "ismapped", front) != mapped ||
            widget != front || active == nil || active.Text != "Right" {
            return fmt.Errorf("overlap %s, focus %s, expected %s", widget, call("focus"), label)
        }

        layer := active.Layers()[len(active.Parents)]

        if layer.Text != label || call("set", "::level(" + front + ")") != num(layer.Handle) ||
            call(front, "find", "all") == "" {
            return fmt.Errorf("wrong top desktop child, expected %s", label)
        }

        return nil
    }

    if err := check("Right"); err != nil {
        return err
    }

    key := func(event string) error {
        if err := w.gesture(keyboard, event, unused, unused, "key"); err != nil {
            return err
        }

        w.refresh()
        call("update")

        return nil
    }

    if err := key("<KeyPress-F6>"); err != nil {
        return err
    }

    if err := check("Left"); err != nil {
        return err
    }

    if err := key("<KeyPress-Escape>"); err != nil {
        return err
    }

    if call("focus") != keyboard || call("winfo", "ismapped", front) == mapped {
        return fmt.Errorf("Escape did not return focus to the owner")
    }

    if err := key("<KeyPress-Escape>"); err != nil {
        return err
    }

    if call("focus") == keyboard || call("winfo", "ismapped", keyboard) == mapped {
        return fmt.Errorf("Escape did not dismiss both layers")
    }

    return w.checkProbeLabels("Layers closed")
}
