package desktop

// checkBoundsWindow presses each PMBOUND command through the host view.
// A real move and an identical request must give different callback counts.
func (w *window) checkBoundsWindow() error {
    if err := w.checkDrivePicker(); err != nil {
        return err
    }

    //PMBOUND reports the first fixed entry in lower-left coordinates
    const (
        fixed = "128,419 100x16 A0 C0"
        moved = "134,419 106x16 A1 C1 F3 R0 old 128,419 100x16"
    )

    if err := w.checkProbeLabels("Initial 1 Errors 0", fixed); err != nil {
        return err
    }

    steps := []struct {
        button string
        status string
        report string
    }{
        {"Read", "Read 2", fixed},
        {"Text", "Text 3", fixed},
        {"No adjust", "No adjust 4", fixed},
        {"Place", "Place 5", moved},
        {"Same", "Same 6", moved},
        {"Reuse +1", "Reuse 7", "135,419 107x16 A2 C2 F3 R0 old 134,419 106x16"},
        {"No adjust", "No adjust 8", "128,419 100x16 A2 C3 F3 R0 old 135,419 107x16"},
    }

    for _, step := range steps {
        if err := w.clickGuestLabel(step.button); err != nil {
            return err
        }

        if err := w.checkProbeLabels(step.status + " Errors 0", step.report); err != nil {
            return err
        }
    }

    return nil
}
