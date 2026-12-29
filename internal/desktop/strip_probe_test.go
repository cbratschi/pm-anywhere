package desktop

import (
    "fmt"
    "image"

    pm "pmanywhere/runtime"
)

// editStripEntry types into a visible field in either PM parent. Read keeps
// the selection active and must already see the current text on the first click.
func (w *window) editStripEntry(parent string, field pm.FieldView, row, value string) error {
    const start = "0" // First character in a Tk selection.

    pt := image.Pt(field.X + field.W / 2, field.Y + field.H / 2)

    if err := w.clickVisiblePoint(parent, pt); err != nil {
        return err
    }

    path := parent + ".f" + num(field.Handle)

    if call("focus") != path {
        return fmt.Errorf("click in %s focused %s", path, call("focus"))
    }

    call("pmEditor::select", path, start, num(len(field.Text)))

    for _, key := range value {
        call("event", "generate", path, "<KeyPress-" + string(key) + ">")
        call("update")
    }

    call("pmEditor::select", path, num(len(value)), start)

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Read"); err != nil {
        return err
    }

    if call("focus") != path || call("pmEditor::draftRange", path) != num(len(value)) + " " + start {
        return fmt.Errorf("Read changed focus or selection in %s", path)
    }

    return w.checkProbeLabels(row + " " + value)
}

// checkStripWindow tests the first frame, all four WC_ENTRYFIELDs and
// PMSTRIP's reparenting sequence through the native event bindings.
func (w *window) checkStripWindow() error {
    const (
        pair     = 2   // The probe starts with two entries in each parent.
        inside   = 370 // PMSTRIP's requested interior height in PM pels.
        movement = 52  // Distance between the nested group's two positions.
    )

    client, strip, _ := w.frameContent()

    if client == nil || strip == nil || len(client.Fields) != pair || len(strip.Fields) != pair ||
        client.Height + strip.Height != inside ||
        call(".tools.background", "find", "withtag", "controls") == "" {
        return fmt.Errorf("missing upper strip or wrong starting geometry")
    }

    if err := w.editStripEntry(".tools", strip.Fields[0], "A", "first"); err != nil {
        return err
    }

    nested := strip.Fields[1]

    if err := w.editStripEntry(".tools", nested, "B", "second"); err != nil {
        return err
    }

    if err := w.editStripEntry(".paper.view", client.Fields[0], "C", "third"); err != nil {
        return err
    }

    if err := w.editStripEntry(".paper.view", client.Fields[1], "D", "fourth"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Move B"); err != nil {
        return err
    }

    handle := num(nested.Handle)
    top := ".tools.f" + handle

    if call("editorText", top) != "second" ||
        number(call("winfo", "x", top)) < pixels(nested.X + movement, w.dpi) {
        return fmt.Errorf("PMSTRIP failed to move B with its text")
    }

    for _, label := range []string{"Move B", "Parent B", "Top", "Left"} {
        if err := w.clickGuestLabel(label); err != nil {
            return err
        }
    }

    client, strip, _ = w.frameContent()

    if client == nil || strip != nil || client.Height != inside || call("winfo", "exists", top) == "1" {
        return fmt.Errorf("old parent or field still present after hiding the strip")
    }

    found := false

    for _, field := range client.Fields {
        if field.Handle == nested.Handle {
            if err := w.editStripEntry(".paper.view", field, "B", "moved"); err != nil {
                return err
            }

            found = true
        }
    }

    if !found {
        return fmt.Errorf("missing reparented B")
    }

    for _, label := range []string{"Left", "Top", "Parent B", "Read"} {
        if err := w.clickGuestLabel(label); err != nil {
            return err
        }
    }

    if call("fieldPath", handle) != top || call("editorText", top) != "moved" {
        return fmt.Errorf("reparenting lost the latest edit in B")
    }

    return w.checkProbeLabels("A first", "B moved", "C third", "D fourth")
}
