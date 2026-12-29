package desktop

import (
    "fmt"
    "image"
    "strings"
)

// clickVisibleClient dispatches a click to the native widget covering a PM
// client point. Going directly to the client would bypass input clipping.
func (w *window) clickVisibleClient(pt image.Point) error {
    return w.clickVisiblePoint(".paper.view", pt)
}

// clickVisiblePoint uses the actual native child under a PM point within
// the supplied parent, including field editors and their visible fragments.
func (w *window) clickVisiblePoint(client string, pt image.Point) error {

    for _, event := range []string{"<ButtonPress-1>", "<ButtonRelease-1>"} {
        x := number(call("winfo", "rootx", client)) + pixels(pt.X, w.dpi)
        y := number(call("winfo", "rooty", client)) + pixels(pt.Y, w.dpi)
        widget := call("winfo", "containing", num(x), num(y))

        if widget != client && !strings.HasPrefix(widget, client + ".") {
            return fmt.Errorf("unexpected window %q at client point %v", widget, pt)
        }

        x -= number(call("winfo", "rootx", widget))
        y -= number(call("winfo", "rooty", widget))

        call("event", "generate", widget, event, "-x", num(x), "-y", num(y))
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }
    }

    return nil
}

// checkClipWindow tests the PMCLIP.PAS overlaps at the exposed editor
// fragments and the covered list. BS_NOPOINTERFOCUS leaves both the PM
// focus HWND and the native insertion point with the current control.
func (w *window) checkClipWindow() error {
    const (
        start = "0" // First Tk character position.
        draft = "done"
        keep  = "do" // Keep the first half of the draft and replace the rest.
    )

    //the sample gives the hit points in top-left client pels
    targets := []struct {
        point image.Point
        text  string
    }{{
        point: image.Pt(30, 52),
        text:  "A left",
    }, {
        point: image.Pt(22, 115),
        text:  "Line 1",
    }, {
        point: image.Pt(465, 51),
        text:  "B second",
    }}

    for _, target := range targets {
        if err := w.clickVisibleClient(target.point); err != nil {
            return err
        }

        field := call("focus")

        if field != ".paper.view.f" + num(w.guest.Canvas().Focus) {
            return fmt.Errorf("native editor %s and PM focus differ at %v", field, target.point)
        }

        call("pmEditor::select", field, start, start)

        for _, key := range draft {
            call("event", "generate", field, "<KeyPress-" + string(key) + ">")
            call("update")
        }

        call("pmEditor::select", field, num(len(draft)), num(len(keep)))

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if err := w.clickGuestLabel("Read"); err != nil {
            return err
        }

        selection := num(len(draft)) + " " + num(len(keep))

        if field != call("focus") || field != ".paper.view.f" + num(w.guest.Canvas().Focus) ||
            call("pmEditor::draftRange", field) != selection {
            return fmt.Errorf("Read lost focus or the backward selection in %s", field)
        }

        call("event", "generate", field, "<KeyPress-z>")
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if !strings.HasPrefix(call("editorText", field), keep + "z" + target.text) {
            return fmt.Errorf("key after Read missed the selection in %s", field)
        }
    }

    //moving from the last pending edit into the third list row commits the old draft
    third := image.Pt(425, 140)

    if err := w.clickVisibleClient(third); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Read"); err != nil {
        return err
    }

    list := call("focus")

    if list != ".paper.view.f" + num(w.guest.Canvas().Focus) || call("winfo", "class", list) != "Listbox" {
        return fmt.Errorf("Read lost list focus after the last draft, focused %s", list)
    }

    call("event", "generate", list, "<KeyPress-Down>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    const fourth = "3" // Zero-based row of Item 4.

    if call(list, "curselection") != fourth {
        return fmt.Errorf("the focused list ignored Down after Read")
    }

    return nil
}
