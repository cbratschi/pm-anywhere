package main

import (
    "fmt"
    "os"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/workspace"
)

// recoverLauncherWorkspace keeps the exclusive profile lock across the
// confirmation and the selected operation, including on a damaged database.
func recoverLauncherWorkspace(base string, app launcherApp, theme string) error {
    active, err := workspace.RunningSessions(base)

    if err != nil {
        return err
    }

    for _, session := range active {
        if session.Key == app.key && session.Private {
            return fmt.Errorf("close %s before resetting its workspace", app.name)
        }
    }

    recovery, err := workspace.OpenRecovery(base, app.key)

    if os.IsNotExist(err) {
        return fmt.Errorf("%s has no saved workspace yet", app.name)
    }

    if err != nil {
        return err
    }

    defer recovery.Close()

    command, saved, err := desktop.SelectRecovery(
        app.name,
        theme,
        recovery.Current,
        recovery.Interrupted(),
        recovery.Saved,
    )

    if err != nil {
        return err
    }

    switch command {
        case "reset":
            return recovery.Reset()

        case "restore":
            return recovery.Restore(saved)

        case "finish":
            return recovery.Finish()
    }

    return nil
}
