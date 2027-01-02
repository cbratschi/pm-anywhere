package desktop

import (
    "fmt"
    "os"
    "slices"

    "pmanywhere/internal/vp"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// topLevel identifies the owning Tk window without inspecting the guest.
func (s *nativeSession) topLevel() string {
    if s.terminal != nil {
        return ".terminal"
    }

    return "."
}

// openPrompt runs the trusted interpreter on the selected process's live
// volume. The host keeps its existing profile lock and checkpoint owner.
func (g *sessionGroup) openPrompt(source *nativeSession) error {
    executable, err := os.Executable()

    if err != nil {
        return err
    }

    return g.promptFrom(source, program.DataRoot(executable))
}

// promptFrom loads only the packaged Pascal distribution, independently
// of the current guest directory or an imported file with the same name.
func (g *sessionGroup) promptFrom(source *nativeSession, root string) error {
    if len(g.sessions) >= pm.MaxSessions {
        return fmt.Errorf("close another window before opening a command prompt")
    }

    image, err := vp.LocalCommandProcessor(root)

    if err != nil {
        return err
    }

    owner := source.window.guest.ActiveTerminal()
    shell, err := owner.Drive.StartCommandPrompt(image)

    if err != nil {
        return err
    }

    opened := false

    defer func() {
        if !opened {
            shell.Close()
        }
    }()

    if err := shell.SetProcessors(owner.Processors()); err != nil {
        return err
    }

    shell.SystemLanguage = source.window.Language

    shell.EnableInteractiveScheduling()

    if err := shell.Run(); err != nil {
        return err
    }

    interp, err := newWindowInterpreter()

    if err != nil {
        return err
    }

    selectInterpreter(interp)

    opts := source.window.Options

    if !opts.LiveDesktop {
        opts.SessionEnded = nil
    }

    if err := g.openTerminal(shell, opts, true); err != nil {
        deleteInterpreter(interp)

        return err
    }

    opened = true

    if source.owned && !source.holdDrive && source.caller == nil && owner.DesktopDrive() == nil {
        //a temporary independent guest can close before its attached prompt
        source.holdDrive = true
        g.held = append(g.held, owner.Drive)
    }

    return nil
}

// startCommand presents a PM command in its own interpreter. The shell
// remains the owner of the CPU until DosExecPgm receives the exit status.
func (g *sessionGroup) startCommand(shell *nativeSession, child *pm.Machine) (bool, error) {
    if len(g.sessions) >= pm.MaxSessions {
        return false, fmt.Errorf("close another window before starting this program")
    }

    opts := shell.window.Options

    InitializeMixer(child)

    child.StandardDialogs = opts.Theme != "native"
    child.SystemLanguage = opts.Language

    child.SetControlTheme(opts.Theme)

    visible, err := child.RunStartup()

    if err != nil || visible.Stopped() {
        return false, err
    }

    interp, err := newWindowInterpreter()

    if err != nil {
        return false, err
    }

    selectInterpreter(interp)

    if err := g.open(visible, opts, true); err != nil {
        return false, err
    }

    g.sessions[len(g.sessions) - 1].caller = shell
    shell.terminal.waiting = true

    selectInterpreter(shell.interp)
    cancelWorkerWake()
    call("wm", "withdraw", ".terminal")

    return true, nil
}

// presentCommand displays the next foreground program, including successive
// commands in a guest batch file. A load failure returns to the prompt.
func (g *sessionGroup) presentCommand(shell *nativeSession, resume bool) (bool, error) {
    m := shell.window.guest

    for child := m.ForegroundProgram(); child != nil; child = m.ForegroundProgram() {
        opened, err := g.startCommand(shell, child)

        if opened {
            return false, nil
        }

        selectInterpreter(shell.interp)

        if err != nil {
            call("tk_messageBox", "-parent", ".terminal", "-icon", "error", "-message", err.Error())
        }

        if err := m.FinishForeground(err != nil); err != nil {
            return true, err
        }

        resume = true
    }

    if resume && !m.Stopped() {
        return false, shell.displayTerminal("paint", 0, 0)
    }

    return m.Stopped(), nil
}

// finishSession removes a window before resuming its caller. Ending an
// interpreter from the Workplace also releases its suspended child window.
func (g *sessionGroup) finishSession(s *nativeSession, interrupted bool) error {
    if s.terminal != nil && s.terminal.waiting {
        for index, child := range g.sessions {
            if child.caller == s {
                g.sessions = slices.Delete(g.sessions, index, index + 1)

                child.close()

                break
            }
        }
    }

    index := slices.Index(g.sessions, s)
    g.sessions = slices.Delete(g.sessions, index, index + 1)

    s.close()

    if shell := s.caller; shell != nil {
        selectInterpreter(shell.interp)

        shell.terminal.waiting = false

        if err := shell.window.guest.FinishForeground(interrupted); err != nil {
            return err
        }

        done, err := g.presentCommand(shell, true)

        if err != nil {
            return err
        }

        if done {
            return g.finishSession(shell, false)
        }
    }

    return nil
}
