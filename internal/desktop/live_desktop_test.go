package desktop

import (
    "fmt"
    "os"
    "slices"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkLivePanel opens the original bar and its companion as registered
// objects in one disposable system. The host profile stays closed.
func checkLivePanel() error {
    const (
        archive = "../../apps/fbrowser.zip"
        panel   = "FBCENTER.EXE"
        browser = "FBROWSER.EXE"
    )

    packed, err := program.ReadFile(archive)

    if os.IsNotExist(err) {
        return nil
    }

    if err != nil {
        return err
    }

    d, err := pm.NewSystemDrive()

    if err != nil {
        return err
    }

    defer d.Close()

    for _, member := range []string{panel, browser} {
        name, data, err := program.Decode(archive, packed, member)

        if err != nil {
            return err
        }

        path, err := d.Put(name, data)

        if err != nil {
            return err
        }

        inputs, err := program.ArchiveInputs(packed, member)

        if err != nil {
            return err
        }

        for dll, payload := range inputs.Libraries {
            if _, err := d.Put(dll, payload); err != nil {
                return err
            }
        }

        if err := d.RegisterWorkplaceProgram(path, member); err != nil {
            return err
        }
    }

    rows, err := d.WorkplacePrograms("")

    if err != nil {
        return err
    }

    for _, row := range rows {
        if row.Title == panel {
            m, _, err := d.StartDesktopProgram(row.Key, "")

            if err != nil {
                return err
            }

            defer m.Close()

            call("buildWindow")

            return checkPMWindow(m, (*window).checkCompanionProgram)
        }
    }

    return fmt.Errorf("missing panel in disposable desktop")
}

// checkTaskSwitch minimizes the real companion window and clicks its PM
// icon from the other interpreter. Check restoration, then task removal.
func (g *sessionGroup) checkTaskSwitch(d *pm.Drive, originalIcons int) error {
    const (
        parent = 0 // Desktop bar.
        child  = 1 // Browser launched through the bar's editor.
    )

    source, target := g.sessions[parent], g.sessions[child]
    panel := source.window.guest

    if target.window.guest.DesktopDrive() != d || !target.window.SharedDrive {
        return fmt.Errorf("companion opened outside the live desktop")
    }

    before := slices.Clone(panel.Canvas().Icons)

    if err := g.checkTaskWake(parent); err != nil {
        return err
    }

    for _, icon := range panel.Canvas().Icons {
        existing := slices.ContainsFunc(before, func(prior pm.IconRun) bool {
            return prior.Resource == icon.Resource
        })

        if existing {
            continue
        }

        selectInterpreter(target.interp)
        call("wm", "iconify", ".")
        call("update")
        selectInterpreter(source.interp)

        if err := panel.Click(icon.X + icon.W / 2, icon.Y + icon.H / 2); err != nil {
            return err
        }

        if err := g.activateDesktop(d); err != nil {
            return err
        }

        call("update")

        if activeInterpreter() != target.interp || call("wm", "state", ".") != "normal" ||
            call("winfo", "ismapped", ".") != "1" {
            return fmt.Errorf("switch did not restore the requested PM window")
        }

        target.close()

        g.sessions = g.sessions[:child]

        if err := g.checkTaskWake(parent); err != nil {
            return err
        }

        if len(panel.Canvas().Icons) != originalIcons {
            return fmt.Errorf("closing a task left its icon on the desktop")
        }

        return nil
    }

    return fmt.Errorf("missing task button for the running companion")
}

// checkTaskWake services an idle PM queue through the normal input path
// without waiting for a timer or moving the pointer.
func (g *sessionGroup) checkTaskWake(index int) error {
    event := g.sessions[index].nextInput()

    if len(event) == 0 || event[0] != "workerWake" {
        return fmt.Errorf("missing desktop wake for window change")
    }

    starts, closing, err := g.dispatch(index, event, g.nextID)

    if err != nil || closing || len(starts) != 0 {
        return fmt.Errorf("unexpected desktop wake result, closing=%t, starts=%d, error=%v", closing, len(starts), err)
    }

    return nil
}
