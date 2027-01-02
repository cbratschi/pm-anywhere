package desktop

import (
    "fmt"
    "time"

    pm "pmanywhere/runtime"
)

// DesktopMember tracks a single guest even if several share the same host.
// EndRequested is a confirmed Workplace action for this launch alone.
type DesktopMember interface {
    Close()
    EndRequested() bool
}

// DesktopHost accepts registered program keys from one Workplace pipe.
// The host retains its own drive lock until the last window is gone.
type DesktopHost struct {
    Programs  <-chan string
    Track     func(string) DesktopMember
    nextCheck time.Time
}

// nextManaged checks the Workplace between guest turns. Only a live
// desktop needs a host timer to wake an otherwise idle Tk event loop.
func (g *sessionGroup) nextManaged() (int, []string) {
    const interval = 200 * time.Millisecond // Bound host polling to five checks per second while idle.

    first := g.sessions[0]
    control := first.window.Desktop

    if control == nil {
        return g.next()
    }

    for {
        now := time.Now()

        if !now.Before(control.nextCheck) {
            control.nextCheck = now.Add(interval)

            for index, session := range g.sessions {
                if session.member != nil && session.member.EndRequested() {
                    selectInterpreter(session.interp)

                    return index, []string{"endSession"}
                }
            }
        }

        select {
        case key, ok := <-control.Programs:
            if ok {
                selectInterpreter(first.interp)

                return 0, []string{"startInstalled", key}
            }

            control.Programs = nil

        default:
        }

        //a document change can replace the session's current interpreter
        owner := first.interp

        selectInterpreter(owner)

        timer := call("after", num(int(interval.Milliseconds())), "post desktopTick")
        index, event := g.next()
        active := activeInterpreter()

        selectInterpreter(owner)
        call("after", "cancel", timer)
        selectInterpreter(active)

        if event[0] != "desktopTick" {
            return index, event
        }
    }
}

// openInstalled revalidates a program on the active system. No pipe
// request can enable commands or grant host directory or network access.
func (g *sessionGroup) openInstalled(source *window, key string) error {
    d := source.guest.DesktopDrive()

    if d == nil || len(g.sessions) >= pm.MaxSessions {
        return fmt.Errorf("no free slot on the live desktop")
    }

    child, row, err := d.StartDesktopProgram(key, "")

    if err != nil {
        return err
    }

    if row.Terminal {
        child.Close()

        return fmt.Errorf("the live desktop requires a graphical PM program")
    }

    return g.startMachine(child, source.Options)
}

// activateDesktop delivers a PM switch request after the sending guest
// yields. Select the existing document, or its active modal dialog, without
// re-centering the window or resetting the receiving editor's selection.
func (g *sessionGroup) activateDesktop(volume *pm.Drive) error {
    target, hwnd := volume.TakeDesktopSwitch()

    if target == nil {
        return nil
    }

    for _, s := range g.sessions {
        if s.window.guest != target {
            continue
        }

        selectInterpreter(s.interp)

        if !target.Modal() && target.FrameHandle() != hwnd {
            if !target.ActivateFrame(hwnd) {
                return nil
            }

            if err := s.refreshDocument(); err != nil {
                return err
            }
        }

        call("wm", "deiconify", ".")
        call("raise", ".")
        activateWindow()

        focus := call("focus", "-lastfor", ".")

        if focus == "" || call("winfo", "viewable", focus) != "1" {
            focus = "."
        }

        call("focus", "-force", focus)
        target.RaiseOnDesktop()

        break
    }

    return nil
}
