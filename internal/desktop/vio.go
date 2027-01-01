package desktop

import (
    _ "embed"
    "fmt"
    "image"
    "strconv"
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

        call("vioCaption", m.HostTitle())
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
    const noKey = 0 // A timer resumes the guest without injecting a keystroke.

    defer func() {
        if v := recover(); v != nil {
            err = fmt.Errorf("VIO: %v", v)
        }
    }()

    if err := initialize(); err != nil {
        return err
    }

    var cache rasterCache

    defer cache.close()

    call("set", "::vioBarWidth", "0")

    if m.WindowedTerminal() {
        m.EnableInteractiveScheduling()

        call("set", "::vioBarWidth", num(pm.ChoiceBarWidth))

        defer call("vioReleaseBar", terminalBarImage)
    }

    if _, err := evalScript(terminalScript); err != nil {
        return err
    }

    defer call("font", "delete", "vioFace", "vioMeasure")
    defer call("destroy", ".terminal")

    previous := m.TerminalRefresh

    m.TerminalRefresh = func() {
        _ = paintTerminal(m, &cache, "paint", 0, 0)

        call("vioStartBuild")
    }

    defer func() {
        m.TerminalRefresh = previous
    }()

    if tool := m.Child; tool != nil {
        original := tool.Poll

        tool.Poll = pollTerminal

        defer func() {
            tool.Poll = original
        }()
    }

    action := "open"

    var x, y int

    for !m.Stopped() {
        if err := paintTerminal(m, &cache, action, x, y); err != nil {
            return err
        }

        action = "paint"

        for {
            mods, name, ok := strings.Cut(call("vioWait", strconv.Itoa(m.TerminalWakeDelay())), " ")

            if !ok {
                return nil
            }

            if mods == "scroll" {
                fields := strings.Fields(name)
                action, x, y = fields[0], number(fields[1]), number(fields[2])

                break
            }

            if mods == "timer" {
                if err := m.TerminalKey(noKey); err != nil {
                    return err
                }

                break
            }

            if mods == "mouse" {
                fields := strings.Fields(name)

                if err := m.TerminalMouse(
                    number(fields[0]),
                    number(fields[1]),
                    number(fields[2]),
                ); err != nil {
                    return err
                }

                break
            }

            if k := vio.Key(name, number(mods)); k != 0 {
                if err := m.TerminalKey(k); err != nil {
                    return err
                }

                break
            }
        }

        if call("vioEndBuild") == "1" {
            return nil
        }

        var childErr error

        if book := m.TakeTerminalHelp(); book != nil {
            childErr = runTerminalHelp(book)
        } else if image := m.TakeTerminalLaunch(); image != nil {
            childErr = runTerminalImage(image, m.Processors())
        }

        if childErr != nil {
            call(
                "tk_messageBox",
                "-parent", ".terminal",
                "-icon", "error",
                "-message", childErr.Error(),
            )
        }
    }

    return nil
}
