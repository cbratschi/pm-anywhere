package desktop

import "fmt"

// checkTemplateWindow types into the field chosen by WM_INITDLG before
// the first pointer gesture and verifies a second, independent dialog.
func (w *window) checkTemplateWindow() error {
    const (
        entryCount  = 8 // PMDLG packs four pairs of entry fields.
        focusIndex  = 3 // Its iItemFocus points to the fourth child.
        original    = "projects.xls"
        typed       = "z"
    )

    for _, button := range []string{"OK", "Cancel"} {
        if err := w.clickGuestLabel("Open"); err != nil {
            return err
        }

        client, _, _ := w.frameContent()

        if !w.guest.Modal() || len(client.Fields) != entryCount ||
            client.Focus != client.Fields[focusIndex].Handle {
            return fmt.Errorf("invalid PMDLG controls or focus %d", client.Focus)
        }

        field := call("fieldPath", num(client.Focus))

        if call("focus") != field || call("editorText", field) != original {
            return fmt.Errorf("initial focus %q, want %q with %q", call("focus"), field, original)
        }

        //the field is already at the text limit
        for _, key := range []string{"<KeyPress-Home>", "<Shift-KeyPress-End>", "<KeyPress-z>"} {
            call("event", "generate", field, key)
            call("update")

            if err := w.dispatchClientInput(); err != nil {
                return err
            }
        }

        if current := call("editorText", field); current != typed {
            return fmt.Errorf("first keystroke lost, editor shows %q", current)
        }

        if err := w.clickGuestLabel(button); err != nil {
            return err
        }

        if w.guest.Modal() {
            return fmt.Errorf("PMDLG still open after %s", button)
        }

        if err := w.checkProbeLabels("Init 1 Focus 104", "After cleanup Live 0"); err != nil {
            return err
        }
    }

    trials := []struct {
        action  string
        resumed string
    }{{
        action:  "Reuse",
        resumed: "first.xls",
    }, {
        action:  "Edit hidden",
        resumed: "hidden.xls",
    }}

    for _, trial := range trials {
        if err := w.clickGuestLabel(trial.action); err != nil {
            return err
        }

        client, _, _ := w.frameContent()

        if !w.guest.Modal() || len(client.Fields) != entryCount {
            return fmt.Errorf("missing dialog for %s", trial.action)
        }

        handle := client.Fields[focusIndex].Handle
        field := call("fieldPath", num(handle))

        if err := w.replaceTemplateText(field, "first.xls", "OK"); err != nil {
            return err
        }

        client, _, _ = w.frameContent()

        if !w.guest.Modal() || len(client.Fields) != entryCount ||
            client.Fields[focusIndex].Handle != handle || call("editorText", field) != trial.resumed {
            return fmt.Errorf("%s did not restore the original entry with %q", trial.action, trial.resumed)
        }

        if err := w.replaceTemplateText(field, "last.xls", "Cancel"); err != nil {
            return err
        }

        if err := w.checkProbeLabels(
            "Same dialog 1 Same field 1",
            "After clear Live 1 Visible 0 Dismissed 0 Result 1 [" + trial.resumed + "]",
            "[first.xls]",
            "[last.xls]",
            "After cleanup Live 0",
        ); err != nil {
            return err
        }
    }

    return nil
}

// replaceTemplateText edits the live Tk widget and clicks the named
// guest button. The focus change must commit the entry before dismissal.
func (w *window) replaceTemplateText(field, text, button string) error {
    call("focus", field)
    call("update")
    call(field, "delete", "0", "end")
    call(field, "insert", "end", text)
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    return w.clickGuestLabel(button)
}
