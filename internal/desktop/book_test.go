package desktop

import "fmt"

// checkBookWindow exercises tab capture, keyboard selection, creation and
// reuse of the deferred page through PMBOOK's visible reports.
func (w *window) checkBookWindow() error {
    const (
        first   = "Top 1 HWND" // PMBOOK inserts three pages in this order.
        second  = "Top 2 HWND"
        pending = "WM_INITDLG Now 1 Later 0"
        loaded  = "WM_INITDLG Now 1 Later 1"
    )

    if err := w.clickGuestLabel("Now"); err != nil {
        return err
    }

    for _, step := range []struct {
        event string
        tab   string
    }{{
        event: "<ButtonPress-1>",
        tab:   "Later",
    }, {
        event: "<ButtonRelease-1>",
        tab:   "Shared",
    }} {
        x, y, ok := w.samplePoint(step.tab)

        if !ok {
            return fmt.Errorf("missing notebook tab %q", step.tab)
        }

        call(
            "event", "generate", ".paper.view", step.event,
            "-x", num(pixels(x, w.dpi)),
            "-y", num(pixels(y, w.dpi)),
        )
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }
    }

    if err := w.checkProbeLabels(first, pending, "Immediate dialog"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Now"); err != nil {
        return err
    }

    for _, key := range []string{"Right", "Return"} {
        if err := w.checkProbeLabels(first, pending); err != nil {
            return err
        }

        call("event", "generate", call("focus"), "<KeyPress-" + key + ">")
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }
    }

    if err := w.checkProbeLabels(second, loaded, "Pending 2 Init 2 Selected 2", "Deferred dialog"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Now"); err != nil {
        return err
    }

    if err := w.requireControlText("Immediate dialog"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Later"); err != nil {
        return err
    }

    return w.checkProbeLabels(second, loaded, "Pending 2 Selected 2", "Deferred dialog")
}
