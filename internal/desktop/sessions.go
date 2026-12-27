package desktop

import (
    "fmt"
    "slices"
    "strings"

    pm "pmanywhere/runtime"
)

// nativeSession owns the interpreter and the active PM frame of one process.
// A modal dialog may temporarily replace the interpreter of the main frame.
type nativeSession struct {
    window       *window
    interp       uintptr
    owned        bool // The initial interpreter and machine belong to Run's caller.
    disconnect   func()
    pendingTheme string // Apply a group change after a running CPU slice yields.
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
// session also transfers responsibility for its machine and interpreter.
func (g *sessionGroup) open(m *pm.Machine, opts Options, owned bool) {
    w := &window{Options: opts, guest: m}
    s := &nativeSession{
        window: w,
        interp: activeInterpreter(),
        owned:  owned,
    }

    g.sessions = append(g.sessions, s)

    defer s.remember()

    w.updateScale()

    m.Choose, m.ChooseSave = w.choose, w.chooseSave

    call("buildWindow")
    w.controls()
    w.refresh()

    if w.dialogHost() == nil {
        showApplication()
    }

    if m.InBrowser() {
        s.disconnect = installMouseNavigation()
    }
}

// remember tracks interpreter changes made by modal dialog transitions.
func (s *nativeSession) remember() {
    s.interp = activeInterpreter()
}

// close unwinds the active dialogs before releasing the original frame.
// The initial Tcl interpreter remains available for the next Run or VP2.
func (s *nativeSession) close() {
    selectInterpreter(s.interp)

    w := s.window
    m := w.guest

    if s.disconnect != nil {
        s.disconnect()
    }

    m.Choose, m.ChooseSave = nil, nil

    w.closeOwners(0)
    w.surface.layer.close()
    call("wm", "withdraw", ".")

    if s.owned {
        deleteInterpreter(activeInterpreter())
        m.Close()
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

// next returns a queued event with its interpreter selected. The single
// session path keeps the blocking Tcl wait. With multiple windows, process a
// native event only after checking every queue, without polling a timer.
func (g *sessionGroup) next() (int, []string) {
    count := len(g.sessions)

    if count == 1 {
        selectInterpreter(g.sessions[0].interp)

        return 0, strings.Fields(call("nextEvent"))
    }

    for {
        for range count {
            index := g.cursor % count
            g.cursor = index + 1

            selectInterpreter(g.sessions[index].interp)

            if event := call("nextEvent", "0"); event != "" {
                return index, strings.Fields(event)
            }
        }

        waitTkEvent()
    }
}

// step dispatches one event to its own process and refreshes only its active
// window. A close request may finish this session while others keep running.
func (s *nativeSession) step(event []string, id int) (*pm.SessionStart, bool, error) {
    defer s.remember()

    w := s.window
    m := w.guest

    if m.Busy() && event[0] == "theme" {
        theme, err := w.requestedTheme(event)

        if err != nil {
            return nil, false, err
        }

        s.pendingTheme = theme

        return nil, false, nil
    }

    if m.Busy() && event[0] != "resume" {
        if event[0] == "size" {
            //Tk has already coalesced the event and will not repeat the final size
            w.pendingSize = true
        }

        if event[0] == "drag" && number(event[3]) != 0 {
            return nil, false, w.dispatch(event)
        }

        return nil, event[0] == "close", nil
    }

    if event[0] == "move" {
        prior := m.ResizeCursor()
        hidden := m.PointerHidden()

        changed, err := m.MovePointer(number(event[1]), number(event[2]))

        switch {
            case err != nil:
                return nil, false, err

            case m.Stopped():
                return nil, true, nil

            case changed && m.InBrowser():
                w.renderClient()

            case changed:
                w.refresh()

            case prior != m.ResizeCursor() || hidden != m.PointerHidden():
                w.updateClientPointer()
        }

        return nil, false, nil
    }

    var request *pm.SessionStart
    var err error

    if event[0] == "command" {
        request, err = m.SessionCommand(number(event[1]), id)
    } else {
        err = w.dispatch(event)
    }

    if err != nil {
        return nil, false, err
    }

    // A guest waiting for unavailable workers can refuse WM_CLOSE forever.
    // An explicit host close still releases that limited session.
    if event[0] == "close" && m.DeniedThreads > 0 && w.frameID == m.FrameHandle() {
        return nil, true, nil
    }

    if m.ExitCode < 0 {
        if s.pendingTheme != "" && !m.Busy() {
            if err := w.selectTheme([]string{"theme", s.pendingTheme}); err != nil {
                return nil, false, err
            }

            s.pendingTheme = ""
        }

        w.refresh()
    }

    return request, m.ExitCode >= 0, nil
}

// start opens an independently authorized guest without spawning a host
// process. Loading failures release the new machine and leave its caller live.
func (g *sessionGroup) start(request *pm.SessionStart, opts Options) error {
    m, err := request.Open()

    if err != nil {
        return err
    }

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
    g.open(m, opts, true)

    return nil
}

// dispatch shares a theme choice across windows opened by the same guest
// program. Each Run owns its own group, including any DosStartSession
// children. Resolve a keyboard cycle once in the requesting window.
func (g *sessionGroup) dispatch(index int, event []string, id int) (*pm.SessionStart, bool, error) {
    source := g.sessions[index]

    if event[0] != "theme" {
        return source.step(event, id)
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

        _, _, err := other.step(change, 0)

        selectInterpreter(source.interp)

        if err != nil {
            return nil, false, err
        }
    }

    return source.step(change, id)
}

// run delivers events until the last session closes. The eight-session
// limit matches the browser desktop and applies before the guest request.
func (g *sessionGroup) run() error {
    for len(g.sessions) > 0 {
        index, event := g.next()
        s := g.sessions[index]
        id := g.nextID

        if len(g.sessions) >= 8 {
            id = 0
        }

        request, closing, err := g.dispatch(index, event, id)

        if err != nil {
            if !s.owned && len(g.sessions) == 1 {
                return err
            }

            call("tk_messageBox", "-parent", ".", "-icon", "error", "-message", err.Error())

            closing = true
        }

        if request != nil {
            g.nextID++

            if err := g.start(request, s.window.Options); err != nil {
                call("tk_messageBox", "-parent", ".", "-icon", "error", "-message", err.Error())
            }
        }

        if closing {
            g.sessions = slices.Delete(g.sessions, index, index+1)

            s.close()
        }
    }

    return nil
}
