package desktop

import (
    _ "embed"
    "encoding/hex"
    "fmt"
    "image"
    "strings"

    "pmanywhere/internal/vio"
    pm "pmanywhere/runtime"
)

// terminalScript displays one fixed-width VIO screen. Insert guest characters
// only as literal Tcl arguments, never as script or bindings.
//
//go:embed vio.tcl
var terminalScript string

// terminalBarImage is private to the single interactive VIO toplevel.
const terminalBarImage = "pmTerminalBar"

// paintTerminal displays the selected VIO rows and flushes pending drawing
// before a synchronous compiler call. Scrolling never runs guest code.
func paintTerminal(m *pm.Machine, cache *rasterCache, action string, x, y int) error {
    if m.WindowedTerminal() {
        height := number(call("winfo", "height", ".terminal.scroll"))
        dpi := rasterDPIFor(".terminal", logicalDPI)
        bar, delay := m.TerminalBar(height, dpi, action, x, y)

        if bar != nil {
            size := image.Pt(pm.ChoiceBarWidth, height)

            if !cache.upload(terminalBarImage, bar, size) {
                frame := resample(bar, size.X, size.Y)

                call("image", "create", "photo", terminalBarImage, "-data", photo(frame), "-format", "png")
            }

            call("vioShowBar", terminalBarImage, num(delay))
        }

        call("vioCaption", m.ActiveTerminal().HostTitle())
    }

    cells, cursor, err := m.TerminalViewport()

    if err != nil {
        return err
    }

    call(".terminal.vio", "configure", "-state", "normal")
    call(".terminal.vio", "delete", "1.0", "end")

    for _, r := range vio.Render(cells, cursor) {
        call("vioSpan", r.Fore, r.Back, r.Text)
    }

    call(".terminal.vio", "configure", "-state", "disabled")
    call("update", "idletasks")

    return nil
}

// runTerminalImage runs the IDE output on a fresh drive with the IDE processor count.
// Console output appears in a message box. PM programs use the native host.
func runTerminalImage(image []byte, processors int) error {
    child, err := pm.New("MAIN.EXE", image, "")

    if err != nil {
        return err
    }

    defer child.Drive.Close()
    defer child.Close()

    if err := child.SetProcessors(processors); err != nil {
        return err
    }

    if err := child.Run(); err != nil {
        return err
    }

    if child.Stopped() {
        call("tk_messageBox", "-parent", ".terminal", "-message", child.Console())

        return nil
    }

    return runTerminalWindow(child)
}

// runTerminalWindow reuses the PM root while preserving the VIO toplevel
// and its keyboard queue until the child window has closed.
func runTerminalWindow(child *pm.Machine) error {
    call("wm", "withdraw", ".terminal")

    defer call("wm", "deiconify", ".terminal")

    return Run(child, Options{Theme: "warp4", Language: "en"})
}

// runTerminalHelp opens the guest's book in the ordinary PM help viewer.
func runTerminalHelp(book *pm.TerminalHelp) error {
    reader, err := pm.NewHelpViewerAt(book.Name, book.Data, book.Keyword)

    book.Close()

    if err != nil {
        return err
    }

    defer reader.Close()

    return runTerminalWindow(reader)
}

// pollTerminal processes native window events while the terminal waits for
// an authorized compiler. The IDE remains suspended until the child exits.
func pollTerminal() {
    call("vioPoll")
}

// RunTerminal sends keyboard and mouse events to a guest with an enabled VIO screen.
// The caller retains the drive and can explicitly export a file after close.
func RunTerminal(m *pm.Machine) (err error) {
    return RunTerminalWithOptions(m, Options{})
}

// RunTerminalWithOptions handles the VIO window in the same event loop as
// other processes using its drive. The caller retains the initial machine.
func RunTerminalWithOptions(m *pm.Machine, opts Options) (err error) {
    defer func() {
        if v := recover(); v != nil {
            err = fmt.Errorf("VIO: %v", v)
        }
    }()

    if err := initialize(); err != nil {
        return err
    }

    if m.Stopped() {
        return nil
    }

    group := sessionGroup{nextID: firstNativeSessionID}

    defer group.closeAll(activeInterpreter())

    if err := group.openTerminal(m, opts, false); err != nil {
        return err
    }

    if opts.Workspace != nil && len(opts.Workspace.MountWarnings) != 0 {
        Alert(strings.Join(opts.Workspace.MountWarnings, "\n"))
    }

    return group.run()
}

// terminalWindow holds the compiler callbacks temporarily replaced by the
// native host. Each interpreter owns its own keyboard queue and raster cache.
type terminalWindow struct {
    refresh func()
    poll    func()
    waiting bool // The shell is suspended in EXEC_SYNC until its PM child closes.
}

// openTerminal builds the window in the active interpreter. On failure
// the caller still owns both the interpreter and the machine.
func (g *sessionGroup) openTerminal(m *pm.Machine, opts Options, owned bool) error {
    call("set", "::vioBarWidth", "0")

    if m.WindowedTerminal() {
        m.EnableInteractiveScheduling()

        call("set", "::vioBarWidth", num(pm.ChoiceBarWidth))
    }

    if _, err := evalScript(terminalScript); err != nil {
        return err
    }

    opts.installSessionMenu(".terminal")

    w := &window{guest: m, Options: opts}
    terminal := &terminalWindow{refresh: m.TerminalRefresh}
    s := &nativeSession{
        documentWindow: documentWindow{
            window:    w,
            interp:    activeInterpreter(),
            temporary: owned,
        },
        owned:    owned,
        terminal: terminal,
    }

    m.TerminalRefresh = func() {
        _ = paintTerminal(m, &w.rasters, "paint", 0, 0)

        call("vioStartBuild")
    }

    if tool := m.Child; tool != nil {
        terminal.poll = tool.Poll
        tool.Poll = pollTerminal
    }

    if err := s.displayTerminal("open", 0, 0); err != nil {
        s.releaseTerminal()

        return err
    }

    if opts.Desktop != nil && opts.Desktop.Track != nil {
        s.member = opts.Desktop.Track(m.HostTitle())
    }

    g.sessions = append(g.sessions, s)

    return nil
}

// cancelWorkerWake removes the current interpreter's scheduled worker turn.
// Tk's wakeAfter uses a zero delay to cancel without rearming the timer.
func cancelWorkerWake() {
    const cancel = "0"

    call("wakeAfter", cancel)
}

// releaseTerminal stops VIO timers and restores callbacks before destroying
// the widget hierarchy. The initial interpreter can be used again.
func (s *nativeSession) releaseTerminal() {
    w := s.window
    m := w.guest
    m.TerminalRefresh = s.terminal.refresh

    if m.Child != nil {
        m.Child.Poll = s.terminal.poll
    }

    cancelWorkerWake()
    call("trace", "remove", "variable", "::vioKey", "write", "vioPost")

    if m.WindowedTerminal() {
        call("vioReleaseBar", terminalBarImage)
    }

    w.rasters.close()
    call("destroy", ".terminal")
    call("font", "delete", "vioFace", "vioMeasure")
}

// displayTerminal refreshes one VIO window without taking focus from
// another guest. A single timer wakes its CPU when input is not required.
func (s *nativeSession) displayTerminal(action string, x, y int) error {
    m := s.window.guest

    if err := paintTerminal(m, &s.window.rasters, action, x, y); err != nil {
        return err
    }

    call("vioShow")
    call("wakeAfter", num(m.TerminalWakeDelay()))

    return nil
}

// terminalStep dispatches one native input or timer turn. A timer must not
// consume a key meant for another terminal or run a suspended interpreter.
func (s *nativeSession) terminalStep(event []string) (bool, error) {
    const noKey = 0 // Resume the current OS/2 poll without injecting input.

    m := s.window.guest

    if s.terminal.waiting {
        return false, nil
    }

    action := "paint"

    var x, y int
    var err error

    switch event[0] {
        case "workerWake":
            err = m.TerminalKey(noKey)

        case "vioInput":
            data, decodeErr := hex.DecodeString(event[1])

            if decodeErr != nil {
                return false, decodeErr
            }

            mods, name, ok := strings.Cut(string(data), " ")

            if !ok {
                if call("set", "::vioSessionEnded") == "1" {
                    if s.window.SessionEnded != nil {
                        *s.window.SessionEnded = true
                    }
                } else {
                    m.CloseCommandPrompt()
                }

                return true, nil
            }

            switch mods {
                case "scroll":
                    fields := strings.Fields(name)
                    action, x, y = fields[0], number(fields[1]), number(fields[2])

                case "mouse":
                    fields := strings.Fields(name)
                    err = m.TerminalMouse(number(fields[0]), number(fields[1]), number(fields[2]))

                default:
                    key := vio.Key(name, number(mods))

                    if key == noKey {
                        return false, nil
                    }

                    err = m.TerminalKey(key)
            }

        default:
            return false, nil
    }

    if err != nil || m.Stopped() {
        return true, err
    }

    if call("vioEndBuild") == "1" {
        if s.window.SessionEnded != nil && call("set", "::vioSessionEnded") == "1" {
            *s.window.SessionEnded = true
        }

        return true, nil
    }

    if m.ForegroundProgram() != nil {
        return false, nil
    }

    if book := m.TakeTerminalHelp(); book != nil {
        err = runTerminalHelp(book)
    } else if image := m.TakeTerminalLaunch(); image != nil {
        err = runTerminalImage(image, m.Processors())
    }

    if err != nil {
        call("tk_messageBox", "-parent", ".terminal", "-icon", "error", "-message", err.Error())
    }

    return false, s.displayTerminal(action, x, y)
}
