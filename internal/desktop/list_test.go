package desktop

import (
    "fmt"
    "image"
    "slices"
    "strings"

    pm "pmanywhere/runtime"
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

// checkListTouchpadWindow delivers simulated Tk gestures through the session
// dispatcher. Check the stock list, the simple combo and the owner-drawn list.
func (w *window) checkListTouchpadWindow() error {
    const expectedLists = 3 // The three permanent lists in PMLIST.PAS.

    //give both LS_HORZSCROLL lists a range via LM_SETITEMWIDTH
    if err := w.clickGuestLabel("Width"); err != nil {
        return err
    }

    client, _, _ := w.frameContent()
    tested := 0

    for _, field := range client.Fields {
        if !field.List || field.ListAreas == nil {
            continue
        }

        for _, area := range []pm.ControlBox{field.ListAreas.Rows, field.ListAreas.Bar} {
            pt := image.Pt(area.X + area.W / 2, area.Y + area.H / 2)

            if err := w.checkListWheel(field, pt); err != nil {
                return fmt.Errorf("list %d at %v: %w", field.Handle, pt, err)
            }
        }

        tested++
    }

    if tested != expectedLists {
        return fmt.Errorf("checked %d lists, want %d", tested, expectedLists)
    }

    //both horizontal and diagonal round trips over rows and bar send
    //LN_SCROLL once per direction, with no notification for CBS_SIMPLE
    return w.checkListReadback("101 top 0 sel 0", "102 top 0 sel 0", "103 top 0 sel 0", "Scroll 8 0 8")
}

// checkListWheel checks that only vertical input changes the top row.
// A reverse gesture must undo one step even within a single flick.
func (w *window) checkListWheel(field pm.FieldView, pt image.Point) error {
    const (
        canvas      = ".paper.view"
        downDelta   = 0xffff  // Tk packs dx=0 and signed dy=-1 in the low word.
        upDelta     = 1       // Packed dy=+1.
        leftDelta   = 1 << 16 // Tk packs signed dx=+1 in the high word.
        wheelDetent = 120     // Tk's standard MouseWheel increment.
        oneRow      = 1       // The first precise motion and one detent each move a single PM row.
    )

    type motion struct {
        event string
        delta int
        top   int
    }

    motions := []motion{
        {"<TouchpadScroll>", -leftDelta, field.ListTop},
        {"<TouchpadScroll>", leftDelta, field.ListTop},
        {"<TouchpadScroll>", downDelta, field.ListTop + oneRow},
        {"<TouchpadScroll>", upDelta, field.ListTop},
        {"<TouchpadScroll>", -leftDelta | downDelta, field.ListTop + oneRow},
        {"<TouchpadScroll>", leftDelta | upDelta, field.ListTop},
        {"<MouseWheel>", -wheelDetent, field.ListTop + oneRow},
        {"<MouseWheel>", wheelDetent, field.ListTop},
    }

    for _, step := range motions {
        x := number(call("winfo", "rootx", canvas)) + pixels(pt.X, w.dpi)
        y := number(call("winfo", "rooty", canvas)) + pixels(pt.Y, w.dpi)
        widget := call("winfo", "containing", num(x), num(y))

        if !strings.HasPrefix(widget, canvas + ".") {
            return fmt.Errorf("no visible list widget at %v, got %q", pt, widget)
        }

        call("event", "generate", widget, step.event, "-delta", num(step.delta))

        if err := w.dispatchListGesture(); err != nil {
            return err
        }

        current, _, _ := w.frameContent()
        index := slices.IndexFunc(current.Fields, func(f pm.FieldView) bool { return f.Handle == field.Handle })

        if index < 0 {
            return fmt.Errorf("control disappeared after %s", step.event)
        }

        got := current.Fields[index]

        if got.ListTop != step.top || got.Selected != field.Selected {
            return fmt.Errorf("%s delta %d moved top/selection to %d/%d, want %d/%d",
                step.event, step.delta, got.ListTop, got.Selected, step.top, field.Selected)
        }
    }

    return nil
}

// dispatchListGesture drains pending layout, wheel and repaint events through
// the normal native session, including the guest busy check and error path.
func (w *window) dispatchListGesture() error {
    const eventLimit = 128 // Bound a feedback loop between native yview and the PM viewport.

    session := &nativeSession{documentWindow: documentWindow{window: w}}
    group := sessionGroup{sessions: []*nativeSession{session}}

    session.remember()

    for range eventLimit {
        call("update")

        if call("llength", call("set", "::pending")) == "0" {
            return nil
        }

        index, event := group.next()
        requests, closing, err := group.dispatch(index, event, noSession)

        if err != nil {
            return err
        }

        if closing || len(requests) != 0 {
            return fmt.Errorf("unexpected session change during %s", event[0])
        }
    }

    return fmt.Errorf("list input did not settle after %d events", eventLimit)
}
