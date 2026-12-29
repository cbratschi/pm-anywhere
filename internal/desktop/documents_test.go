package desktop

import (
    "fmt"
    "strings"
)

// checkBrowserDocuments exercises both closing orders with a fresh guest
// and two real Tk windows. Reusing the main interpreter must also work.
func checkBrowserDocuments() error {
    for _, closeFirst := range []bool{false, true} {
        if err := checkDocumentPair(closeFirst); err != nil {
            return fmt.Errorf("File Browser documents (close original %t): %w", closeFirst, err)
        }
    }

    return nil
}

// checkDocumentPair drives the original New Window command through the
// same queue as a user click. Each address belongs to its own PM frame.
func checkDocumentPair(closeFirst bool) error {
    const (
        sessionIndex  = 0       // Two frames, one LX process.
        firstPosition = "0"     // First character of a Tk entry.
        siblingEntry  = "2   *" // The previous frame follows the active one.
        documents     = 2       // The original plus the newly opened document.
        root          = "C:\\"
        notes         = root + "NOTES.TXT"
    )

    m, err := benchmarkPrograms["fileBrowser"].load()

    if err != nil {
        return err
    }

    defer m.Close()

    if err := m.Run(); err != nil {
        return err
    }

    m.AsyncWorkers = true

    group := sessionGroup{}

    defer group.closeAll(activeInterpreter())

    if err := group.open(m, Options{Theme: "warp4", Language: "en"}, false); err != nil {
        return err
    }

    call("update")

    session := group.sessions[sessionIndex]
    original := session.documentWindow
    originalID := m.FrameHandle()
    geometry := call("mappedFrameBounds")
    scale := call("set", "::pmPercent")

    if err := original.window.requestBrowserDocument(); err != nil {
        return err
    }

    if err := group.checkDocumentEvent("command"); err != nil {
        return err
    }

    call("update")

    second := session.documentWindow

    if len(m.Frames()) != documents || original.interp == second.interp ||
        m.FrameHandle() == originalID || second.window.guest != original.window.guest ||
        call("winfo", "ismapped", ".") != "1" || call("set", "::pmPercent") != scale {
        return fmt.Errorf("a second mapped document was not created")
    }

    call("set", "::pending", "")
    call("focus", "-force", testToolbarEntry())
    call("update")
    call(testToolbarEntry(), "delete", firstPosition, "end")
    call(testToolbarEntry(), "insert", firstPosition, notes)
    call("event", "generate", testToolbarEntry(), "<KeyPress-Return>")

    if err := group.checkDocumentEvent("entryKey"); err != nil {
        return err
    }

    if m.Browser().Address != notes {
        return fmt.Errorf("second window did not open %s", notes)
    }

    call("set", "::pending", "")
    selectInterpreter(original.interp)

    if call("winfo", "ismapped", ".") != "1" || call("mappedFrameBounds") != geometry ||
        call(testToolbarEntry(), "get") != root {
        return fmt.Errorf("second window replaced or moved the original")
    }

    if err := group.checkSharedOptions(session, original, second); err != nil {
        return err
    }

    //both menus must switch to an existing frame, never paint over the caller
    for _, target := range []documentWindow{original, second} {
        selectInterpreter(session.interp)
        call("set", "::pending", "")
        call(".system", "invoke", siblingEntry)

        if err := group.checkDocumentEvent("activateFrame"); err != nil {
            return err
        }

        if session.interp != target.interp || m.FrameHandle() != target.window.frameID {
            return fmt.Errorf("system menu did not select the other document")
        }
    }

    want, survivor := root, original

    if closeFirst {
        want, survivor = notes, second

        selectInterpreter(original.interp)
    } else {
        selectInterpreter(second.interp)
    }

    call("set", "::pending", "")
    call("post", "close")

    if err := group.checkDocumentEvent("close"); err != nil {
        return err
    }

    if activeInterpreter() != survivor.interp || session.window != survivor.window ||
        len(session.others) != 0 || m.HasPreviousFrame() || m.Stopped() ||
        m.Browser().Address != want || call(testToolbarEntry(), "get") != want ||
        call("winfo", "ismapped", ".") != "1" || call("info", "exists", "::frameListStart") != "0" {
        return fmt.Errorf("closing one frame lost the document at %s", want)
    }

    return m.Quit()
}

// checkSharedOptions changes host preferences through the second window's
// menus. Both interpreters must update while keeping different documents.
func (g *sessionGroup) checkSharedOptions(s *nativeSession, first, second documentWindow) error {
    const (
        percent     = "125"              // An Aqua scale distinct from the launch default.
        expectedDPI = logicalDPI * 5 / 4 // 125 percent of PM's baseline pixel density.
    )

    mac := call("tk", "windowingsystem") == "aqua"
    steps := []struct {
        event, caption string
    }{
        {"theme", "OS/2 Warp 3"},
        {"language", "Deutsch"},
        {"scale", percent + " %"},
    }

    documents := []documentWindow{first, second}
    addresses := make([]string, len(documents))

    for i, document := range documents {
        selectInterpreter(document.interp)

        addresses[i] = call(testToolbarEntry(), "get")
    }

    for _, step := range steps {
        if step.event == "scale" && !mac {
            continue
        }

        selectInterpreter(first.interp)
        call("set", "::pending", "")
        selectInterpreter(second.interp)
        call("set", "::pending", "")

        menu := call("set", "::hostMenu")

        if step.event == "scale" {
            menu += ".scale"
        }

        call(menu, "invoke", step.caption)

        if err := g.checkDocumentEvent(step.event); err != nil {
            return err
        }

        if s.window != second.window || activeInterpreter() != second.interp ||
            s.window.guest.FrameHandle() != second.window.frameID {
            return fmt.Errorf("%s switched documents", step.event)
        }
    }

    for i, document := range documents {
        selectInterpreter(document.interp)

        if call("set", "::theme") != "warp3" || call("set", "::language") != "de" ||
            mac && (call("set", "::pmPercent") != percent || document.window.dpi != expectedDPI) {
            return fmt.Errorf("document %d has stale host settings", document.window.frameID)
        }

        if call(testToolbarEntry(), "get") != addresses[i] {
            return fmt.Errorf("changing host settings replaced a document address")
        }
    }

    return nil
}

// requestBrowserDocument chooses File Browser's New Window menu entry
// over the notes file using the guest's actual menu order.
func (w *window) requestBrowserDocument() error {
    const (
        newWindow = 100 // File Browser 1.01 New Window command.
        menuRoot  = "0" // Top level of the context menu.
        caption   = "0" // Select the command body without opening a cascade.
    )

    view := w.guest.Browser()

    for _, line := range view.Runs {
        if line.Text != "NOTES.TXT" || line.X < view.TreeWidth + view.Split {
            continue
        }

        x := line.X + line.Width() / 2
        y := line.Y + line.Font.Metrics().Height() / 2

        if err := w.gesture(".paper.view", "<Button-3>", x, y, "context"); err != nil {
            return err
        }

        if w.guest.Context == nil {
            return fmt.Errorf("no context menu on the selected document")
        }

        w.showNotifications()
        call("update", "idletasks")
        call("set", "::pending", "")

        for index, item := range w.guest.Context.Items {
            if item.ID == newWindow {
                call("pmMenu::highlight", menuRoot, num(index), caption)
                call("pmMenu::invoke", menuRoot, caption)

                return nil
            }
        }
    }

    return fmt.Errorf("missing New Window command")
}

// checkDocumentEvent drains nonblocking Tk notifications through the expected
// input and fails if the guest exits or asks for an independent process.
func (g *sessionGroup) checkDocumentEvent(want string) error {
    const source = 0 // The only process in this test.

    for {
        event := strings.Fields(g.sessions[source].nextDocumentEvent())

        if len(event) == 0 {
            return fmt.Errorf("no queued %s event", want)
        }

        request, closing, err := g.dispatch(source, event, noSession)

        if err != nil {
            return err
        }

        if request != nil || closing {
            return fmt.Errorf("unexpected process transition for %v", event)
        }

        if event[0] == want {
            return nil
        }
    }
}
