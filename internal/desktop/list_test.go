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
    baker := image.Pt(490, 67) // Second measured owner-drawn row.
    down := image.Pt(624, 159) // Vertical arrow of the owner-drawn list.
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
