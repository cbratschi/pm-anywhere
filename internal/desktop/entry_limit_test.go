package desktop

import (
    "fmt"
    "strings"
)

// checkEntryLimits exercises Tk's actual class bindings against the three
// PMLIMIT fields. The owner logs the pre-edit value and any accepted retry.
func (w *window) checkEntryLimits() error {
    const (
        filename     = "projects.xls"
        alphabet     = "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"
        reducedLimit = 4  // PMLIMIT lowers the limit after loading the filename.
        raisedLimit  = 64 // Both one-shot replies set EM_SETTEXTLIMIT to this value.
        selectStart  = 1  // Select highlights "roj" in the filename.
        selectEnd    = 4
        afterPaste   = 5 // ABCD replaces the three selected characters.
        burstEnd     = len(alphabet) + len("xz")
    )

    for _, label := range []string{"Clear log", "Select"} {
        if err := w.clickGuestLabel(label); err != nil {
            return err
        }
    }

    //the rejected replacement must preserve even a backward selection
    field := call("focus")

    call("pmEditor::select", field, num(selectEnd), num(selectStart))

    if err := pasteLimitText(); err != nil {
        return err
    }

    if err := w.checkLimitResult(
        filename, len(filename), selectEnd, selectStart,
        "102 EN_OVERFLOW HWND 1 Length 12 Sel 1..4 [projects.xls]",
    ); err != nil {
        return err
    }

    for _, label := range []string{"Clear log", "Retry", "Select"} {
        if err := w.clickGuestLabel(label); err != nil {
            return err
        }
    }

    if err := pasteLimitText(); err != nil {
        return err
    }

    if err := w.checkLimitResult(
        "pABCDects.xls", raisedLimit, afterPaste, afterPaste,
        "102 EN_OVERFLOW HWND 1 Length 12 Sel 1..4 [projects.xls]",
        "102 SetTextLimit 64 rc 1 Overflow reply 1",
        "102 EN_CHANGE HWND 1 Length 13 Sel 5..5 [pABCDects.xls]",
    ); err != nil {
        return err
    }

    //a raised limit with a false reply still refuses the replacement
    if err := w.focusLimitField("Raise only", reducedLimit); err != nil {
        return err
    }

    field = call("focus")

    call("pmEditor::select", field, num(selectEnd), num(selectEnd + 1))
    call("event", "generate", field, "<KeyPress-x>")

    if err := w.checkLimitResult(
        filename, raisedLimit, selectEnd, selectEnd + 1,
        "103 EN_OVERFLOW HWND 1 Length 12 Sel 4..5 [projects.xls]",
        "103 SetTextLimit 64 rc 1 Overflow reply 0",
    ); err != nil {
        return err
    }

    //a second key can arrive before the first owner reply
    if err := w.focusLimitField("Retry", len(alphabet)); err != nil {
        return err
    }

    field = call("focus")

    call("pmEditor::select", field, num(len(alphabet)), num(len(alphabet)))
    call("event", "generate", field, "<KeyPress-x>")
    call("event", "generate", field, "<KeyPress-z>")

    return w.checkLimitResult(
        alphabet + "xz", raisedLimit, burstEnd, burstEnd,
        "101 EN_OVERFLOW HWND 1 Length 32 Sel 32..32",
        "101 SetTextLimit 64 rc 1 Overflow reply 1",
        "101 EN_CHANGE HWND 1 Length 33 Sel 33..33",
        "101 EN_CHANGE HWND 1 Length 34 Sel 34..34",
    )
}

// pasteLimitText uses Tk's paste binding with a private selection provider.
// Restore the binding even if the synthetic event fails.
func pasteLimitText() error {
    _, err := evalScript(`rename ::tk::GetSelection ::tk::savedLimitSelection
try {
    proc ::tk::GetSelection {args} {return ABCD}
    event generate [focus] <<Paste>>
} finally {
    rename ::tk::GetSelection {}
    rename ::tk::savedLimitSelection ::tk::GetSelection
}`)

    return err
}

// focusLimitField chooses one reply and focuses the remaining PMLIMIT
// field with the given initial capacity.
func (w *window) focusLimitField(reply string, capacity int) error {
    for _, label := range []string{"Clear log", reply} {
        if err := w.clickGuestLabel(label); err != nil {
            return err
        }
    }

    client, _, _ := w.frameContent()

    for _, field := range client.Fields {
        if field.Limit == capacity {
            call("focus", "-force", call("fieldPath", num(field.Handle)))
            call("update")

            return w.dispatchClientInput()
        }
    }

    return fmt.Errorf("missing PMLIMIT field with limit %d", capacity)
}

// checkLimitResult compares the native draft, ordered PM selection and
// owner notifications after delivering all pending input in order.
func (w *window) checkLimitResult(text string, limit, anchor, cursor int, notes ...string) error {
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    client, _, _ := w.frameContent()

    var log []string

    for _, run := range client.Runs {
        if strings.Contains(run.Text, "EN_") || strings.Contains(run.Text, "Overflow reply") {
            log = append(log, strings.Join(strings.Fields(run.Text), " "))
        }
    }

    if len(log) != len(notes) {
        return fmt.Errorf("PMLIMIT messages %q, want %q", log, notes)
    }

    for i, note := range notes {
        if !strings.Contains(log[i], note) {
            return fmt.Errorf("PMLIMIT message %q, want %q", log[i], note)
        }
    }

    for _, field := range client.Fields {
        if field.Handle != client.Focus {
            continue
        }

        path := call("fieldPath", num(field.Handle))
        draft := call(path, "get")
        bounds := call("pmEditor::draftRange", path)

        if call("focus") != path || draft != text || bounds != num(anchor) + " " + num(cursor) ||
            field.Text != text || field.Limit != limit ||
            field.Anchor != min(anchor, cursor) || field.Cursor != max(anchor, cursor) {
            return fmt.Errorf("PMLIMIT native %q %s, guest %+v, want %q %d..%d limit %d",
                draft, bounds, field, text, anchor, cursor, limit)
        }

        return nil
    }

    return fmt.Errorf("PMLIMIT lost focus after %q", notes)
}
