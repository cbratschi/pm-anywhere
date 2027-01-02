package main

import (
    "syscall/js"

    "pmanywhere/internal/vp"
    pm "pmanywhere/runtime"
)

// commandWindow binds a host-selected interpreter or a synchronous PM
// child to its actual caller. Every iframe has separate presentation state.
type commandWindow struct {
    browserProcess
    owner      *pm.Machine
    foreground bool
}

// commandWindows contains only borrowed sessions inside this Wasm instance.
// Do not recycle an identifier while an old iframe can still send input.
var (
    commandWindows = make(map[int]*commandWindow)
    lastCommandID  int
)

// browserCommandProcessor accepts only the bounded, verified distribution
// and the project's own embedded Pascal source.
func browserCommandProcessor(archive js.Value) ([]byte, error) {
    data, err := transferBytes(archive, vp.DistributionSize)

    if err != nil {
        return nil, err
    }

    return vp.CommandProcessor(data)
}

// startBrowserPrompt loads CMD.EXE without writing the executable into C:.
func startBrowserPrompt(drive *pm.Drive, archive js.Value) (*pm.Machine, error) {
    image, err := browserCommandProcessor(archive)

    if err != nil {
        return nil, err
    }

    return drive.StartCommandPrompt(image)
}

// addCommandWindow reserves a prompt or adopts the selected interpreter's
// existing child. No guest path, machine state or permissions cross frames.
func addCommandWindow(foreground bool, archive js.Value) any {
    const rootProcess = 1 // The owning application occupies the first desktop slot.

    if guest == nil || guest.Stopped() || guest.Drive == nil ||
        len(commandWindows) >= pm.MaxSessions - rootProcess {
        return "no active workspace or free command window"
    }

    var child *pm.Machine

    if foreground {
        child = guest.ForegroundProgram()

        if child == nil {
            return "no pending PM command"
        }

        for _, window := range commandWindows {
            if window.owner == guest && window.foreground {
                return "command already running"
            }
        }
    } else {
        shell, err := startBrowserPrompt(guest.ActiveTerminal().Drive, archive)

        if err != nil {
            return err.Error()
        }

        if err := shell.SetProcessors(guest.Processors()); err != nil {
            shell.Close()

            return err.Error()
        }

        child = shell
    }

    lastCommandID++

    commandWindows[lastCommandID] = &commandWindow{
        browserProcess: browserProcess{m: child},
        owner:          guest,
        foreground:     foreground,
    }

    return lastCommandID
}

// closeCommandWindows drops abandoned descendants before releasing the
// owning guest. Cleanup never executes another command or saves a drive.
func closeCommandWindows(owner *pm.Machine) {
    for id, window := range commandWindows {
        if window.owner == owner {
            delete(commandWindows, id)
            closeCommandWindows(window.m)
            window.m.Close()
        }
    }
}

// commandRequest routes one synchronous adapter call to an attached
// window. Only the owning program may operate on a returned window ID.
func commandRequest(args []js.Value) any {
    const (
        operation = 0 // The host operation precedes a window ID or a VP distribution.
        identity  = 1
        payload   = 2 // First process action or the normal-completion flag.
    )

    action := args[operation].String()

    switch action {
        case "prompt":
            return addCommandWindow(false, args[identity])

        case "foreground":
            return addCommandWindow(true, js.Undefined())

        case "interrupt":
            for _, window := range commandWindows {
                if window.owner == guest && window.foreground {
                    return "command already running"
                }
            }

            return resumePrompt(true)

        case "detach":
            //the last owner window closed while a borrowed prompt remains
            guest.LeaveDesktop()

            return nil

        case "quit":
            return guest.CloseCommandPrompt()
    }

    id := args[identity].Int()
    window := commandWindows[id]

    if window == nil || window.owner != guest {
        return map[string]any{"closed": true}
    }

    switch action {
        case "call":
            window.swap()

            defer window.swap()

            return window.invoke(args[payload:])

        case "close", "abandon":
            delete(commandWindows, id)
            closeCommandWindows(window.m)

            if window.foreground && action == "close" {
                return resumePrompt(!args[payload].Bool())
            }

            window.m.Close()

            return nil
    }

    return "unknown command operation"
}

// resumePrompt returns the terminal screen after the synchronous guest
// import completes. A batch may already have submitted another PM command.
func resumePrompt(interrupted bool) any {
    if err := guest.FinishForeground(interrupted); err != nil {
        return err.Error()
    }

    result, err := terminalView()

    if err != nil {
        return err.Error()
    }

    return result
}
