package desktop

import "fmt"

// checkEntryWindow verifies that the guest's WinSetFocus finds a live
// single-line Tk entry, without a separate pointer click in the field.
func (w *window) checkEntryWindow() error {
    if err := w.clickGuestLabel("Focus 101"); err != nil {
        return err
    }

    client, _, _ := w.frameContent()

    if client == nil || len(client.Fields) == 0 || client.Focus != client.Fields[0].Handle {
        return fmt.Errorf("Focus 101 did not select the first PM entry")
    }

    field := call("fieldPath", num(client.Focus))

    if focus := call("focus"); focus != field {
        return fmt.Errorf("Focus 101 put Tk focus on %q, want %q", focus, field)
    }

    return nil
}
