package desktop

import (
    "fmt"
    "strings"

    "pmanywhere/internal/vio"
    pm "pmanywhere/runtime"
)

// The Tk text widget displays one fixed-width VIO screen. Insert guest
// characters only as literal Tcl arguments, never as script or bindings.
const terminalScript = `
wm withdraw .
toplevel .terminal
wm withdraw .terminal
wm title .terminal {PM Anywhere - OS/2 VIO}
font create vioFace -family [font actual TkFixedFont -family] -size 12
text .terminal.vio -font vioFace -width 80 -height 25 -wrap none -padx 0 -pady 0 -bd 0 -highlightthickness 0 -state disabled -cursor arrow
pack .terminal.vio
wm resizable .terminal 0 0
wm protocol .terminal WM_DELETE_WINDOW {set ::vioKey close}
proc vioMouse {x y buttons} {
    focus .terminal.vio
    lassign [split [.terminal.vio index @$x,$y] .] row col
    set ::vioKey "mouse [expr {min(79,$col)}] [expr {min(24,$row-1)}] $buttons"
}

foreach {button mask} {1 1 3 2 2 4} {
    bind .terminal.vio <Button-$button> "vioMouse %x %y $mask; break"
    bind .terminal.vio <B$button-Motion> "vioMouse %x %y $mask; break"
    bind .terminal.vio <ButtonRelease-$button> {vioMouse %x %y 0; break}
}

bind .terminal.vio <KeyPress> {
    set key [regsub {^KP_(Left|Right|Up|Down)$} %K {\1}]
    set ch %A
    # Windows Tk reports Alt as 0x20000 and X11 uses Mod1.
    set mods [expr {(%s & 5) | (%s & 0x20008 ? 8 : 0)}]
    switch -- $key {
        Return - KP_Enter {set key Enter}
        BackSpace {set key Backspace}
        Prior {set key PageUp}
        Next {set key PageDown}
        Left - Right - Up - Down {set key Arrow$key}
        default {
            if {[string length $ch] == 1 && [scan $ch %%c] >= 32 && !($mods & 12)} {
                set key $ch
            }
        }
    }
    set ::vioKey "$mods $key"
    break
}
proc vioSpan {fore back value} {
    set tag $fore$back
    .terminal.vio tag configure $tag -foreground $fore -background $back
    .terminal.vio insert end $value $tag
}
proc vioWait {} {
    .terminal.vio configure -state disabled
    if {[wm state .terminal] eq "withdrawn"} {
        update idletasks
        wm deiconify .terminal
        raise .terminal
        focus -force .terminal.vio
    } else {
        focus .terminal.vio
    }
    tkwait variable ::vioKey
    return $::vioKey
}
`

// paintTerminal displays the current VIO runs and flushes pending drawing
// before the synchronous compiler call. It returns any screen read error.
func paintTerminal(m *pm.Machine) error {
    cells, cursor, err := m.TerminalScreen()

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

// runTerminalImage runs the IDE output on a fresh virtual drive and CPU.
// Console output appears in a message box. PM programs use the native host.
func runTerminalImage(image []byte) error {
    child, err := pm.New("MAIN.EXE", image, "")

    if err != nil {
        return err
    }

    defer child.Close()

    if err := child.Run(); err != nil {
        return err
    }

    if child.Stopped() {
        call("tk_messageBox", "-parent", ".terminal", "-message", child.Console())

        return nil
    }

    //reuse the Tk root for each PM program while the IDE retains its own toplevel
    call("wm", "withdraw", ".terminal")

    defer call("wm", "deiconify", ".terminal")

    return Run(child, Options{Theme: "warp4", Language: "en"})
}

// RunTerminal sends keyboard and mouse events to a guest with an enabled VIO screen.
// The caller retains the drive and can explicitly export a file after close.
func RunTerminal(m *pm.Machine) (err error) {
    defer func() {
        if v := recover(); v != nil {
            err = fmt.Errorf("VIO: %v", v)
        }
    }()

    if err := initialize(); err != nil {
        return err
    }

    if _, err := evalScript(terminalScript); err != nil {
        return err
    }

    defer call("destroy", ".terminal")

    m.TerminalRefresh = func() {
        _ = paintTerminal(m)
    }

    defer func() {
        m.TerminalRefresh = nil
    }()

    for !m.Stopped() {
        if err := paintTerminal(m); err != nil {
            return err
        }

        for {
            mods, name, ok := strings.Cut(call("vioWait"), " ")

            if !ok {
                return nil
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

        if image := m.TakeTerminalLaunch(); image != nil {
            if err := runTerminalImage(image); err != nil {
                call(
                    "tk_messageBox",
                    "-parent", ".terminal",
                    "-icon", "error",
                    "-message", err.Error(),
                )
            }
        }
    }

    return nil
}
