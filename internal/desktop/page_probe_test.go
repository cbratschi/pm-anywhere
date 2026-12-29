package desktop

import "image"

// checkPageWindow follows PMPAGE's two dialogs. A click exactly on the
// half-open edge must miss. The manual page stays narrow until fitted.
func (w *window) checkPageWindow() error {
    //PMPAGE places Target at (317,131) in host client pels with size 96 by 28
    target := image.Rect(317, 131, 413, 159)
    middle := target.Min.Add(target.Size().Div(2))

    for _, action := range []string{"Target", "Edge"} {
        if err := w.clickGuestLabel(action); err != nil {
            return err
        }
    }

    if err := w.checkProbeLabels("Order [NA]"); err != nil {
        return err
    }

    if err := w.clickVisibleClient(middle); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Read"); err != nil {
        return err
    }

    if err := w.checkProbeLabels("WM_SIZE 2 Hits 1"); err != nil {
        return err
    }

    for _, action := range []string{"Target", "Narrow"} {
        if err := w.clickGuestLabel(action); err != nil {
            return err
        }
    }

    if err := w.clickVisibleClient(middle); err != nil {
        return err
    }

    for _, action := range []string{"Read", "Manual", "Fit manual", "Wide"} {
        if err := w.clickGuestLabel(action); err != nil {
            return err
        }
    }

    if err := w.checkProbeLabels("Top Manual", "Order [NA]", "WM_SIZE 4 Hits 2", "WM_SIZE 2 Hits 0"); err != nil {
        return err
    }

    if err := w.clickVisibleClient(middle); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Fit manual"); err != nil {
        return err
    }

    if err := w.checkProbeLabels("Order [M]", "WM_SIZE 3 Hits 0"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Target"); err != nil {
        return err
    }

    return w.checkProbeLabels("WM_SIZE 3 Hits 1")
}
