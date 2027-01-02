package desktop

import (
    "fmt"
    "strings"
)

// checkCompanionProgram sends Return through the live Tk editor. The
// original desktop bar must survive in its interpreter while the companion
// becomes a separate, mapped frame. Exercise both private and shared drives.
func (w *window) checkCompanionProgram() error {
    const (
        parent   = 0  // Session containing the current Tk editor.
        child    = 1  // First independent program.
        firstID  = 16 // First free PM PID in this test group.
        oneEntry = 1  // The desktop bar's address editor.
        location = "about:settings(directory)"
        begin    = "0" // First character in the Tk entry.
    )

    canvas := w.guest.Canvas()

    if canvas == nil || len(canvas.Fields) != oneEntry {
        return fmt.Errorf("missing desktop address editor")
    }

    originalIcons := len(canvas.Icons)
    original := activeInterpreter()
    first := &nativeSession{documentWindow: documentWindow{window: w, interp: original}}
    group := sessionGroup{sessions: []*nativeSession{first}, nextID: firstID}

    defer func() {
        group.sessions = group.sessions[child:]

        group.closeAll(original)
    }()

    field := canvas.Fields[0]
    entry := call("fieldPath", num(field.Handle))

    call("set", "::pending", "")
    call("focus", "-force", entry)
    call("update")
    call(entry, "delete", begin, "end")
    call(entry, "insert", begin, location)
    call("event", "generate", entry, "<KeyPress-Return>")

    for {
        event := strings.Fields(first.nextDocumentEvent())

        if len(event) == 0 {
            return fmt.Errorf("desktop entry did not deliver Return with focus %q", call("focus"))
        }

        starts, closed, err := group.dispatch(parent, event, group.nextID)

        if err != nil || closed {
            return fmt.Errorf("desktop bar received %v, closed=%t, error=%v", event, closed, err)
        }

        if len(starts) == 0 && event[0] != "entryKey" {
            continue
        }

        const oneRequest = 1 // One Return must consume exactly one reservation.

        if event[0] != "entryKey" || len(starts) != oneRequest || starts[0].Arguments() != location {
            return fmt.Errorf("desktop entry sent %v, got %d launch requests for %q", event, len(starts), call("editorText", entry))
        }

        if err := group.start(starts[0], w.Options); err != nil {
            return err
        }

        break
    }

    second := group.sessions[child]
    guest := second.window.guest

    call("update")

    if second.interp == original || !guest.InBrowser() || guest.Drive == w.guest.Drive ||
        w.guest.Stopped() || call("winfo", "ismapped", ".") != "1" {
        return fmt.Errorf("desktop entry did not open an independent window for %s", guest.Name)
    }

    if volume := w.guest.DesktopDrive(); volume != nil {
        return group.checkTaskSwitch(volume, originalIcons)
    }

    return nil
}
