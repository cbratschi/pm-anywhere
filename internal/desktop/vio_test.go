package desktop

import (
    "fmt"
    "os"

    "pmanywhere/internal/vp"
)

// checkTerminal drives VP2 resizing, the menu, compiler and Alt+X through Tk.
// It cancels the save prompt, saves the file and checks a clean guest exit.
func checkTerminal() error {
    pack, err := os.ReadFile("../../apps/vp21-local.zip")

    if os.IsNotExist(err) {
        return nil
    }

    if err != nil {
        return err
    }

    m, err := vp.OpenIDE(pack, "program Hello;\nbegin WriteLn('Hello World!'); end.\n")

    if err != nil {
        if !vp.IncludesIDE(pack) {
            return nil
        }

        return err
    }

    defer m.Close()

    if _, err = evalScript(`
set ::vioMenu 0
set ::vioPrompt 0
set ::vioFit 0
set ::vioBuild 0

# Probe the editor while its compiler runs, without driving a second guest call.
proc checkVioBusy {args} {
    if {$::vioBusy} {
        after idle {
            if {$::vioBusy && [string match {*Compiling...*} [.terminal.vio get 1.0 end]]} {
                set ::vioBuild 1
                event generate .terminal.vio <KeyPress-Escape>
            }
        }
    }
}

# Wait for each guest screen before sending the next event. A slow font
# cache or a busy machine must not collapse the mouse and keyboard events.
proc checkVioStep {step} {
    if {![winfo exists .terminal.vio]} {return}
    set screen [.terminal.vio get 1.0 end]
    set next $step

    switch $step {
        open {
            if {[winfo exists .terminal.scroll]} {error "full-screen IDE has a host scrollbar"}
            if {[winfo ismapped .terminal.vio] && [llength [.terminal.vio bbox 1.8]]} {
                set ::vioOriginal [wm geometry .terminal]
                set ::vioHeight [winfo height .terminal.vio]
                wm geometry .terminal [expr {3*[winfo width .terminal]/4}]x[expr {3*$::vioHeight/4}]
                set next smaller
            }
        }
        smaller {
            if {[winfo height .terminal.vio] < $::vioHeight &&
                [llength [.terminal.vio bbox 25.79]] == 4} {
                wm geometry .terminal $::vioOriginal
                set next restored
            }
        }
        restored {
            if {[winfo height .terminal.vio] == $::vioHeight &&
                [llength [.terminal.vio bbox 25.79]] == 4} {
                set ::vioFit 1
                trace add variable ::vioBusy write checkVioBusy
                focus -force .terminal.vio
                lassign [.terminal.vio bbox 1.8] x y
                event generate .terminal.vio <ButtonPress-1> -x $x -y $y
                set next release
            }
        }
        release {
            lassign [.terminal.vio bbox 1.8] x y
            event generate .terminal.vio <ButtonRelease-1> -x $x -y $y
            set next edit
        }
        edit {
            if {[string match {*Undo previous editor operation*} $screen]} {
                event generate .terminal.vio <KeyPress-Right> -when tail
                set next search
            }
        }
        search {
            if {[string match {*Search for text*} $screen]} {
                set ::vioMenu 1
                event generate .terminal.vio <KeyPress-Escape> -when tail
                set next compile
            }
        }
        compile {
            if {[string match {*F9-Make*} $screen]} {
                event generate .terminal.vio <KeyPress-F9> -when tail
                set next finish
            }
        }
        finish {
            if {[string match {*Success.*} $screen]} {
                event generate .terminal.vio <KeyPress-Escape> -when tail
                set next modify
            }
        }
        modify {
            event generate .terminal.vio <KeyPress-space> -when tail
            set next exit
        }
        exit - retry {
            set alt [expr {[tk windowingsystem] eq "win32" ? 0x20000 : 8}]
            event generate .terminal.vio <KeyPress-x> -state $alt -when tail
            if {$step eq "retry"} {return}
            set next prompt
        }
        prompt {
            if {[string match {*modified. Save?*} $screen]} {
                set ::vioPrompt 1
                event generate .terminal.vio <KeyPress-Escape> -when tail
                set next save
            }
        }
        save {
            if {![string match {*modified. Save?*} $screen]} {
                event generate .terminal.vio <KeyPress-F2> -when tail
                set next retry
            }
        }
    }

    after 50 [list checkVioStep $next]
}

after 50 {checkVioStep open}
set ::vioTimeout [after 25000 {set ::vioKey close}]
 `); err != nil {
        return err
    }

    defer call("after", "cancel", call("set", "::vioTimeout"))

    if err = RunTerminal(m); err != nil {
        return err
    }

    call("trace", "remove", "variable", "::vioBusy", "write", "checkVioBusy")

    const (
        altEuro     = "8 €" // VIO Alt modifier with translated text.
        altShortcut = "8 e" // Alt with only a physical letter key.
    )

    alt := call("set", "::pmInput::altMask")

    if call("vioInput", "e", "€", alt) != altEuro || call("vioInput", "e", "", alt) != altShortcut {
        return fmt.Errorf("VIO lost translated Option text or the Alt+E shortcut")
    }

    if call("set", "::vioFit") != "1" {
        return fmt.Errorf("VP2 lost the last cell after resizing")
    }

    if call("set", "::vioBuild") != "1" || call("set", "::vioBusy") != "0" {
        return fmt.Errorf("VP2 did not repaint and resume during Make")
    }

    if call("set", "::vioMenu") != "1" {
        return fmt.Errorf("VP2 did not navigate from Edit to Search")
    }

    if call("set", "::vioPrompt") != "1" || !m.Stopped() || m.ExitCode != 0 {
        return fmt.Errorf("VP2 Alt+X did not prompt, cancel and exit after saving")
    }

    _, err = m.Drive.CopyFile("MAIN.EXE")

    return err
}
