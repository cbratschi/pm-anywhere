package main

import (
    "image"
    "syscall/js"

    pm "pmanywhere/runtime"
)

// browserDesktop owns the single boot volume of an opt-in desktop. Only
// the initial launch imports files. Additional programs resolve a saved
// Workplace object or adopt a child already created by DosStartSession.
type browserDesktop struct {
    drive       *pm.Drive
    processes   map[int]*browserProcess
    interrupted bool
}

// browserProcess keeps the adapter caches that describe one guest's
// rendered surfaces and editor state. The CPU and PM queues belong to m.
type browserProcess struct {
    m                *pm.Machine
    started          bool
    preview          *pm.Drawing
    bitmap           image.Image
    editor           pm.EditorLayout
    buttons          []pm.Button
    dpi, icon, frame int
    menu             menuSnapshot
}

// mountedDesktop is private to this Wasm instance. Ordinary archive
// launches use other instances and never acquire this drive.
var mountedDesktop browserDesktop

// swap exchanges the active adapter state for one synchronous guest call.
// Restore the previous state on every exit, including a failed callback.
func (p *browserProcess) swap() {
    guest, p.m = p.m, guest
    lastBitmap, p.bitmap = p.bitmap, lastBitmap
    lastPreview, p.preview = p.preview, lastPreview
    editorLayout, p.editor = p.editor, editorLayout
    paintedButtons, p.buttons = p.buttons, paintedButtons
    paintedButtonDPI, p.dpi = p.dpi, paintedButtonDPI
    paintedIcon, p.icon = p.icon, paintedIcon
    paintedFrame, p.frame = p.frame, paintedFrame
    menuBar, p.menu = p.menu, menuBar
}

// desktopRequest routes only an explicit live request. No command launch,
// replacement image or second drive import is permitted inside a member.
func desktopRequest(args []js.Value) any {
    const (
        operation = 0
        identity  = 1 // An object selection for open, otherwise a guest PID.
        payload   = 2 // Member action and arguments, or the completion flag.
    )

    desk := &mountedDesktop

    if guest != nil {
        return "a browser guest is already active"
    }

    switch args[operation].String() {
        case "open":
            return desk.open(args[identity])

        case "events":
            return desk.events()

        case "finish":
            return desk.finish(args[identity].Bool())

        case "close":
            desk.close(args[identity].Int(), args[payload].Bool())

            return nil

        case "call":
            member := desk.processes[args[identity].Int()]

            if member == nil {
                return map[string]any{"closed": true}
            }

            member.swap()

            defer member.swap()

            return member.invoke(args[payload:])
    }

    return "unknown desktop operation"
}

// invoke starts an authorized child once, then uses the same PM action
// dispatcher as a standalone window. No guest enters another's CPU turn.
func (p *browserProcess) invoke(args []js.Value) any {
    switch args[0].String() {
        case "begin":
            if p.started {
                return "program already started"
            }

            p.started = true

            configureMedia(guest)
            readMixer()

            if guest.WindowedTerminal() {
                guest.EnableInteractiveScheduling()

                return advanceTerminal()
            }

            return startPresentation()

        case "raise":
            guest.RaiseOnDesktop()

            return nil

        case "liveDesktop", "release", "workplace", "saveWorkplace", "saveSystem",
            "load", "loadInstalled", "loadFind", "loadSession", "ide", "vio", "compile", "prepare-vp":
            return "a live program cannot replace the desktop"
    }

    if !p.started {
        return "start the selected program first"
    }

    return action(js.Undefined(), args)
}

// open validates a registered graphical program against the current C:
// tree. Reject stale, terminal and command-enabled selections before use.
func (d *browserDesktop) open(selection js.Value) any {
    key := launchOption(selection, "key")
    commands := selection.Get("commands")

    if key == "" || commands.Truthy() {
        return "select an installed PM program without command access"
    }

    drive := d.drive
    snapshot := selection.Get("system")

    if drive == nil {
        initial, err := pm.NewSystemDrive()

        if err != nil {
            return err.Error()
        }

        drive = initial

        defer func() {
            if d.drive == nil {
                drive.Close()
            }
        }()

        if err := populateSystem(drive, snapshot, nil); err != nil {
            return err.Error()
        }
    } else if !snapshot.IsUndefined() {
        return "the desktop already owns its system volume"
    }

    m, row, err := drive.StartDesktopProgram(key, launchOption(selection, "document"))

    if err != nil {
        return err.Error()
    }

    if row.Terminal {
        m.Close()

        return "the live desktop requires a graphical PM program"
    }

    if d.drive == nil {
        d.drive = drive
        d.processes = make(map[int]*browserProcess)
    }

    d.processes[m.DesktopPID()] = &browserProcess{m: m}

    return m.DesktopPID()
}

// desktopChild transfers a reserved guest to the same desktop. Send only
// its virtual ID and display name across the iframe boundary.
func desktopChild(request *pm.SessionStart) map[string]any {
    child, err := request.Open()

    if err != nil {
        return map[string]any{"error": err.Error()}
    }

    if child.DesktopDrive() != mountedDesktop.drive || mountedDesktop.drive == nil {
        child.Close()

        return map[string]any{"error": "the requested program belongs to another system"}
    }

    id := child.DesktopPID()
    mountedDesktop.processes[id] = &browserProcess{m: child}

    return map[string]any{"member": id, "name": request.Name}
}

// events drains a pending PM switch and lists idle recipients of new
// notifications. No host timer polls a desktop without incoming work.
func (d *browserDesktop) events() any {
    if d.drive == nil {
        return nil
    }

    var wakes []any

    for id, process := range d.processes {
        if process.started && process.m.DesktopWakePending() {
            wakes = append(wakes, id)
        }
    }

    target, hwnd := d.drive.TakeDesktopSwitch()

    if target == nil && len(wakes) == 0 {
        return nil
    }

    result := map[string]any{"wake": wakes}

    if target != nil {
        result["activate"] = target.DesktopPID()
        result["window"] = hwnd
    }

    return result
}

// close releases a single guest. An interrupted run prevents the common
// volume from replacing a good checkpoint, even if its peers finish later.
func (d *browserDesktop) close(id int, completed bool) {
    p := d.processes[id]

    if p == nil {
        return
    }

    delete(d.processes, id)

    if !completed || !p.started || !p.m.Stopped() {
        d.interrupted = true
    }

    closeCommandWindows(p.m)
    p.m.Close()
}

// finish releases outstanding reservations and returns at most one drive
// image after every program has finished normally.
func (d *browserDesktop) finish(completed bool) any {
    if d.drive == nil {
        return nil
    }

    defer func() {
        d.drive.Close()

        *d = browserDesktop{}
    }()

    for id := range d.processes {
        d.close(id, false)
    }

    if !completed {
        return nil
    }

    if d.interrupted {
        return map[string]any{"interrupted": true}
    }

    image, err := d.drive.SnapshotVolume("C")

    if err != nil {
        return err.Error()
    }

    return workplaceImage(d.drive, image)
}
