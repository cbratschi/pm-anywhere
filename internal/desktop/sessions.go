package desktop

import (
    "fmt"
    "os"
    "slices"
    "strings"
    "time"

    pm "pmanywhere/runtime"
)

// noSession disables independent starts for this event. noSessionSlots
// is the available capacity when the event cannot spawn another process.
const (
    noSession      = 0
    noSessionSlots = 0
)

// nativeSession keeps one guest process and its open document windows together.
// Only the active document receives guest events, including modal dialog input.
type nativeSession struct {
    documentWindow
    input        busyInput        // PM actions received during a yielded guest job.
    audio        audioOutput      // Shared by all frames of the same guest.
    others       []documentWindow // Other live frames in this same PM process.
    listed       []pm.FrameInfo   // Last document captions and handles shown in the menus.
    cursor       int              // Next document queue to check for input.
    owned        bool             // Run's caller retains the initial machine.
    pendingTheme string           // Apply a group change after a running CPU slice yields.
}

// sessionGroup multiplexes independent guests on the startup OS thread.
// The cursor rotates after each event so a busy guest cannot monopolize input.
type sessionGroup struct {
    sessions []*nativeSession
    cursor   int
    nextID   int
}

// showApplication maps the first prepared document as a taskbar window.
// The owner of a startup dialog follows the same activation path.
func showApplication() {
    call("update", "idletasks")
    prepareTaskbar()
    call("showWindow")
    activateWindow()
}

// open displays the first frame in the current Tcl interpreter. An owned
// session also transfers responsibility for its machine and interpreter,
// even when preparing the initial image returns an error.
func (g *sessionGroup) open(m *pm.Machine, opts Options, owned bool) error {
    s := &nativeSession{owned: owned}

    m.EnableInteractiveScheduling()

    g.sessions = append(g.sessions, s)

    return s.openDocument(m, opts, owned, "")
}

// remember tracks interpreter changes made by modal dialog transitions.
func (s *nativeSession) remember() {
    s.interp = activeInterpreter()
}

// close releases all document windows before closing a guest owned by this group.
func (s *nativeSession) close() {
    m := s.window.guest

    m.Choose, m.ChooseSave = nil, nil

    s.audio.close()
    s.closeDocument()

    for _, other := range s.others {
        other.closeDocument()
    }

    if s.owned {
        m.Close()

        if m.Drive != nil {
            m.Drive.Close()
        }
    }
}

// closeAll releases any remaining sessions after an error and restores the
// caller's interpreter even when the first guest closed before its siblings.
func (g *sessionGroup) closeAll(original uintptr) {
    defer selectInterpreter(original)

    for _, s := range g.sessions {
        s.close()
    }
}

// next returns a queued event with its interpreter selected. A single
// session with one document can block in Tcl. With multiple windows, wait
// for a native event only after checking every queue, without polling a timer.
func (g *sessionGroup) next() (int, []string) {
    count := len(g.sessions)

    if count == 1 && len(g.sessions[0].others) == 0 {
        if event := g.sessions[0].nextInput(); event != nil {
            return 0, event
        }

        selectInterpreter(g.sessions[0].interp)

        return 0, strings.Fields(call("nextEvent"))
    }

    for {
        for range count {
            index := g.cursor % count
            g.cursor = index + 1

            if event := g.sessions[index].nextInput(); event != nil {
                return index, event
            }

            if event := g.sessions[index].nextDocumentEvent(); event != "" {
                return index, strings.Fields(event)
            }
        }

        waitTkEvent()
    }
}

// step dispatches one event to its own process. Host preferences apply to
// all documents. A close request may leave another document running.
// It reserves up to slots independent starts from id and returns the requests,
// whether the session closed and any guest or window error.
func (s *nativeSession) step(event []string, id, slots int) ([]*pm.SessionStart, bool, error) {
    defer s.remember()

    w := s.window
    m := w.guest

    // A press on a plain GL document is explicit user intent to activate it.
    // Do not change focus for timer wakes or for any other application.
    if w.glFrame != nil && (event[0] == "click" || event[0] == "beginDrag" || event[0] == "doubleClick") {
        w.focusNativeGLWindow()
    }

    if w.glFrame != nil && event[0] == "key" && os.Getenv("PMANYWHERE_GL_INPUT_TRACE") != "" {
        started := time.Now()
        prior := w.glFrame
        calls := m.Calls

        defer func() {
            stats := m.OpenGLRasterStats()

            fmt.Fprintf(os.Stderr, "GL key completed: %v calls=%d changed=%t metal=%d batches=%d\n",
                time.Since(started), m.Calls - calls, w.glFrame != prior, stats.MetalSubmissions, stats.NativeBatches)
        }()
    }

    s.audio.mixer.sync(m)

    if m.Busy() && event[0] == "theme" {
        theme, err := w.requestedTheme(event)

        if err != nil {
            return nil, false, err
        }

        s.pendingTheme = theme

        return nil, false, nil
    }

    if m.Busy() && event[0] != "resume" {
        if event[0] == "close" {
            s.discardInput()

            return nil, true, nil
        }

        if s.deferInput(event) {
            return nil, false, nil
        }

        releaseDraft(event)

        if event[0] == "size" {
            //Tk has already coalesced the event and will not repeat the final size
            w.pendingSize = true
        }

        //the runtime retains only the release of an accepted gesture
        if event[0] == "click" || event[0] == "doubleClick" ||
            cancelPress(event) ||
            event[0] == "drag" && number(event[3]) != 0 ||
            event[0] == "videoButton" && event[5] == "up" ||
            event[0] == "keyUp" || event[0] == "releaseKeys" {
            return nil, false, w.dispatch(event)
        }

        return nil, false, nil
    }

    if event[0] == "choiceBar" || event[0] == "editor" {
        return nil, false, w.dispatch(event)
    }

    if event[0] == "move" || event[0] == "toolPointer" {
        const phase = 3 // An optional leave follows the two client coordinates.

        prior := m.PointerHandle()
        hidden := m.PointerHidden()
        tool := event[0] == "toolPointer"

        var changed bool
        var err error

        if tool {
            changed, err = m.MoveToolPointer(number(event[1]), number(event[2]), number(event[3]), event[4] == "leave")
        } else if len(event) > phase && event[phase] == "leave" {
            changed, err = m.LeavePointer(number(event[1]), number(event[2]))
        } else {
            changed, err = m.MovePointer(number(event[1]), number(event[2]))
        }

        s.checkInput()

        switch {
            case err != nil:
                return nil, false, err

            case m.Stopped():
                return nil, true, nil

            case changed && !tool && m.InBrowser() && !m.Busy():
                w.renderClient()
                w.updateClientPointer()
                call("wakeAfter", num(m.WakeDelay()))

            case changed:
                w.refresh()

            case prior != m.PointerHandle() || hidden != m.PointerHidden() || tool && event[4] == "enter":
                w.updateClientPointer()
        }

        return nil, false, nil
    }

    var requests []*pm.SessionStart
    var err error

    switch event[0] {
        case "workerWake":
            var changed bool

            changed, err = m.WakeWorker()

            if err == nil && !changed {
                //a sound refill must not rebuild the modal editor or consume dialog input
                s.audio.play(m.TakeAudio())
                call("wakeAfter", num(m.WakeDelay()))

                return nil, false, nil
            }

        case "entryKey":
            requests, err = w.dispatchEntryKey(event, id, slots)

        case "key":
            requests, err = m.KeyStarts(
                rune(number(event[1])),
                number(event[2]),
                number(event[3]),
                id,
                slots,
            )

        case "popupClickAt":
            requests, err = m.PopupClickStarts(
                number(event[1]),
                number(event[2]),
                number(event[3]),
                id,
                slots,
            )

        case "toolbarPointer":
            phase := event[2]

            if phase == "down" {
                if err := w.commitMultiline(); err != nil {
                    return nil, false, err
                }
            }

            requests, err = m.ToolbarPointerStarts(
                number(event[1]),
                phase,
                number(event[3]),
                number(event[4]),
                id,
                slots,
            )

        case "command", "toolbarButton", "toolbarKey":
            if err := w.commitMultiline(); err != nil {
                return nil, false, err
            }

            if event[0] == "command" {
                requests, err = m.SessionStarts(number(event[1]), id, slots)
            } else {
                requests, err = m.ToolbarStarts(number(event[1]), event[0] == "toolbarButton", id, slots)
            }

        default:
            err = w.dispatch(event)
    }

    delivered := false

    if len(requests) != 0 {
        //a redraw or preference failure can discard an already reserved launch
        defer func() {
            if !delivered {
                for _, request := range requests {
                    request.Close()
                }
            }
        }()
    }

    if err != nil {
        return nil, false, err
    }

    // A guest waiting for unavailable workers can refuse WM_CLOSE forever.
    // An explicit host close still releases that limited session.
    if event[0] == "close" && m.DeniedThreads > 0 && w.frameID == m.FrameHandle() {
        return nil, true, nil
    }

    s.checkInput()

    if m.ExitCode < 0 {
        setting := event[0]

        if s.pendingTheme != "" && !m.Busy() {
            if err := w.selectTheme([]string{"theme", s.pendingTheme}); err != nil {
                return nil, false, err
            }

            s.pendingTheme = ""
            setting = "theme"
        }

        if err := s.shareDocumentOptions(setting); err != nil {
            return nil, false, err
        }

        if err := s.refreshDocument(); err != nil {
            return nil, false, err
        }
    }

    delivered = true

    return requests, m.ExitCode >= 0, nil
}

// start opens an independently authorized guest without spawning a host
// process. Loading failures release the new machine and leave its caller live.
func (g *sessionGroup) start(request *pm.SessionStart, opts Options) error {
    defer request.Close()

    m, err := request.Open()

    if err != nil {
        return err
    }

    transferred := false

    defer func() {
        if !transferred && m.Drive != nil {
            m.Drive.Close()
        }
    }()

    InitializeMixer(m)

    m.StandardDialogs = opts.Theme != "native"
    m.SystemLanguage = opts.Language

    m.SetControlTheme(opts.Theme)

    if err := m.Run(); err != nil {
        m.Close()

        return err
    }

    if m.Stopped() {
        m.Close()

        return fmt.Errorf("%s exited during startup with status %d", m.Name, m.ExitCode)
    }

    interp, err := newWindowInterpreter()

    if err != nil {
        m.Close()

        return err
    }

    selectInterpreter(interp)

    opts.Workspace = nil // Independent guest sessions have their own transient drive.

    transferred = true

    return g.open(m, opts, true)
}

// dispatch shares a theme choice across windows opened by the same guest
// program. Each Run owns its own group, including any DosStartSession
// children. Resolve a keyboard cycle once in the requesting window.
// It returns any starts reserved from id within the group's remaining capacity,
// whether the source closed and any input or preference error.
func (g *sessionGroup) dispatch(index int, event []string, id int) ([]*pm.SessionStart, bool, error) {
    source := g.sessions[index]

    if event[0] != "theme" {
        return source.step(event, id, pm.MaxSessions - len(g.sessions))
    }

    theme, err := source.window.requestedTheme(event)

    if err != nil {
        return nil, false, err
    }

    change := []string{"theme", theme}

    for _, other := range g.sessions {
        if other == source {
            continue
        }

        selectInterpreter(other.interp)

        _, _, err := other.step(change, noSession, noSessionSlots)

        selectInterpreter(source.interp)

        if err != nil {
            return nil, false, err
        }
    }

    return source.step(change, id, noSessionSlots)
}

// run delivers events until the last session closes. The eight-session
// limit matches the browser desktop and applies before the guest request.
func (g *sessionGroup) run() error {
    for len(g.sessions) > 0 {
        index, event := g.next()
        s := g.sessions[index]

        requests, closing, err := g.dispatch(index, event, g.nextID)

        if err != nil {
            if !s.owned && len(g.sessions) == 1 {
                return err
            }

            call("tk_messageBox", "-parent", ".", "-icon", "error", "-message", err.Error())

            closing = true
        }

        for _, request := range requests {
            g.nextID++

            if err := g.start(request, s.window.Options); err != nil {
                call("tk_messageBox", "-parent", ".", "-icon", "error", "-message", err.Error())
            }
        }

        if closing {
            g.sessions = slices.Delete(g.sessions, index, index + 1)

            s.close()
        }
    }

    return nil
}
