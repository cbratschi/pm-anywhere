package desktop

import (
    "fmt"
    "os"
    "strings"
)

// requestPMViewWindow opens the File menu and follows its New cascade by
// pointer hover. Activating the guest item must post the original command.
func requestPMViewWindow() ([]string, error) {
    const menu = `
set ::pending {}
event generate .bar.b0 <ButtonPress-1> -x 8 -y 8
event generate .bar.b0 <ButtonRelease-1> -x 8 -y 8
update
set menu $::pmMenu::source(0)
set entry [$menu index "New"]
set y [expr {[lindex $::pmMenu::bounds(0) $entry]+6}]
event generate .pmMenu0.rows <Motion> -x 24 -y $y
after 230 {set ::endHover 1}
vwait ::endHover
update
if {$::pmMenu::count != 2 || ![winfo ismapped .pmMenu1]} {error "New did not expand"}
set menu $::pmMenu::source(1)
set index [$menu index "PMView Window"]
pmMenu::highlight 1 $index 0
pmMenu::invoke 1 0
update
`

    if _, err := evalScript(menu); err != nil {
        return nil, err
    }

    for {
        event := strings.Fields(call("nextEvent", "0"))

        if len(event) == 0 {
            return nil, fmt.Errorf("New PMView Window did not post a command")
        }

        if event[0] == "command" {
            return event, nil
        }
    }
}

// checkIndependentSession uses the original PMView menu command, dismisses
// both startup dialogs and loads a document in a different Tcl interpreter.
// The first guest and its frame must survive every child transition.
func (w *window) checkIndependentSession() error {
    original := activeInterpreter()
    title := w.guest.Title()
    geometry := call("wm", "geometry", ".")
    first := &nativeSession{
        documentWindow: documentWindow{
            window: w,
            interp: original,
        },
    }

    group := sessionGroup{
        sessions: []*nativeSession{first},
        nextID:   16,
    }

    defer func() {
        group.sessions = group.sessions[1:]

        group.closeAll(original)
    }()

    image, err := os.ReadFile("../../apps/JULIA.BMP")

    if err != nil {
        return err
    }

    if _, err := w.guest.Drive.Put("JULIA.BMP", image); err != nil {
        return err
    }

    command, err := requestPMViewWindow()

    if err != nil {
        return err
    }

    requests, closing, err := group.dispatch(0, command, group.nextID)

    if err != nil || closing || len(requests) != 1 {
        return fmt.Errorf("New PMView Window did not request another session (%v)", err)
    }

    if err := group.start(requests[0], w.Options); err != nil {
        return err
    }

    second := group.sessions[1]
    child := second.window.guest

    if second.interp == original || !child.Modal() || child.Title() != "About PMView" {
        return fmt.Errorf("independent startup dialog missing, got %q", child.Title())
    }

    //a theme cycle in the new process must also repaint the original frame
    for _, theme := range []string{"warp3", "warp4"} {
        event := []string{"theme", theme}

        if theme == "warp3" {
            event = []string{"theme"}
        }

        if _, _, err := group.dispatch(1, event, 0); err != nil {
            return err
        }

        if activeInterpreter() != second.interp || first.window.Theme != theme ||
            second.window.Theme != theme || call("set", "::theme") != theme {
            return fmt.Errorf("new PMView window did not share %s", theme)
        }

        selectInterpreter(original)

        actual := call("set", "::theme")

        selectInterpreter(second.interp)

        if actual != theme {
            return fmt.Errorf("original PMView window kept %s", actual)
        }
    }

    if err := second.clickSessionLabel("OK"); err != nil {
        return err
    }

    if child.Title() != "Tip of the Day" {
        return fmt.Errorf("unexpected startup tip %q", child.Title())
    }

    if err := second.clickSessionLabel("Close"); err != nil {
        return err
    }

    if child.Modal() || strings.Contains(child.Title(), ".BMP") {
        return fmt.Errorf("unexpected initial document %q", child.Title())
    }

    call("update")

    for _, axis := range []string{"width", "height"} {
        available := number(call("winfo", "screen" + axis, "."))
        requested := number(call("winfo", "req" + axis, "."))
        actual := number(call("winfo", axis, "."))

        if available >= requested && actual < requested {
            return fmt.Errorf(
                "startup dialog constrained the document %s to %d, want at least %d",
                axis,
                actual,
                requested,
            )
        }
    }

    if _, _, err := second.step([]string{"command", "1003"}, noSession, noSessionSlots); err != nil {
        return err
    }

    for _, label := range []string{"JULIA.BMP", "Open"} {
        if err := second.clickSessionLabel(label); err != nil {
            return err
        }
    }

    if child.Modal() || !strings.Contains(child.Title(), "JULIA.BMP") {
        return fmt.Errorf("the second process could not open the copied image")
    }

    for _, bounds := range []string{"820x580+153+164", "1040x812+143+128", "898x654+232+156"} {
        if err := second.checkSessionResize(bounds); err != nil {
            return err
        }
    }

    call("update")
    call("set", "::pending", "")
    call("after", "5", "post close")
    selectInterpreter(original)
    call("set", "::pending", "")

    for range 40 {
        index, event := group.next()

        if event[0] != "close" {
            continue
        }

        if index != 1 || activeInterpreter() != second.interp {
            return fmt.Errorf("close event reached the other process")
        }

        _, closed, err := second.step(event, noSession, noSessionSlots)

        if err != nil || !closed {
            return fmt.Errorf("independent session did not close (%v)", err)
        }

        selectInterpreter(original)

        if w.guest.Stopped() || w.guest.Modal() || w.guest.Title() != title ||
            call("wm", "geometry", ".") != geometry || call("winfo", "ismapped", ".") != "1" {
            return fmt.Errorf("second window changed the first document or its frame")
        }

        return nil
    }

    return fmt.Errorf("independent window did not receive the close event")
}

// checkSessionResize lets the normal Tk configure timer deliver the new
// client size. Image coordinates must be centered in guest units after the
// resize. Ignore synthetic pointer notifications sent by the test display.
func (s *nativeSession) checkSessionResize(bounds string) error {
    call("set", "::pending", "")
    call("wm", "geometry", ".", bounds)
    call("update")
    call("after", "60", "set ::sizeChecked 1")
    call("vwait", "::sizeChecked")

    resized := false

    for {
        event := strings.Fields(call("nextEvent", "0"))

        if len(event) == 0 {
            break
        }

        if event[0] == "size" {
            if _, _, err := s.step(event, noSession, noSessionSlots); err != nil {
                return err
            }

            resized = true
        }
    }

    w := s.window
    d := w.guest.Drawing

    if !resized || d == nil {
        return fmt.Errorf("missing image after resizing the second frame")
    }

    width := (number(call("winfo", "width", ".paper.view")) * 96 + w.dpi / 2) / w.dpi
    height := (number(call("winfo", "height", ".paper.view")) * 96 + w.dpi / 2) / w.dpi
    dx := width - d.W - 2 * d.X
    dy := height - d.H - 2 * d.Y

    if dx < -1 || dx > 1 || dy < -1 || dy > 1 {
        return fmt.Errorf("image off center in second frame (%d, %d)", dx, dy)
    }

    return nil
}

// clickSessionLabel keeps the selected interpreter synchronized with the
// active dialog after a synthetic press and release at the current DPI.
func (s *nativeSession) clickSessionLabel(label string) error {
    defer s.remember()

    call("update")

    return s.window.clickGuestLabel(label)
}
