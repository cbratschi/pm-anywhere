package main

import (
    "fmt"
    "math"
    "os"
    "path/filepath"
    "slices"
    "time"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/workspace"
)

// workplaceDirectory resolves the same application support folder for
// standalone interactive launches and the default Workplace.
func workplaceDirectory() (string, error) {
    config, err := os.UserConfigDir()

    if err != nil {
        return "", err
    }

    return filepath.Join(config, "PM Anywhere", "workspaces"), nil
}

// trackSession registers one interactive native host, including its startup
// phase. The watcher remains independent of guest queues, Tk and exit lists.
// A bookkeeping failure cannot prevent the user from opening the program.
func (o options) trackSession(name string) func() {
    if o.headless || o.apis || o.inspect || o.audit != nil || o.stdin ||
        o.systemDir != "" && o.path == "" && !o.workspaceCommand {
        return func() {}
    }

    var base, key string

    if os.Getenv("PMANYWHERE_LAUNCHER_CHILD") == "1" {
        base = os.Getenv(launchActivityBase)
        key = os.Getenv(launchActivityKey)
    }

    if base == "" {
        var err error

        base, err = workplaceDirectory()

        if err != nil {
            fmt.Fprintln(os.Stderr, "Running programs:", err)

            return func() {}
        }
    }

    if name == "" {
        name = filepath.Base(o.path)

        if name == "." {
            name = "PM Anywhere"
        }
    }

    if o.LiveDesktop {
        key = liveHostKey
        name = "Live desktop (all programs)"
    }

    session := workspace.RunningSession{
        Key:     key,
        Name:    name,
        Private: o.workspaceDir != "",
        Shared:  o.systemDir != "",
    }
    lease, err := workspace.StartSession(base, session)

    if err != nil {
        fmt.Fprintln(os.Stderr, "Running programs:", err)

        return func() {}
    }

    return watchSession(lease, endCurrentSession)
}

// endCurrentSession implements a confirmed Workplace emergency stop. Only
// the requesting launch's own process can exit. Never signal a stored PID,
// enter a potentially blocked guest callback or sync unsaved host files.
func endCurrentSession() {
    os.Exit(launchSuccess)
}

// watchSession listens for a request addressed to this one launch. The
// returned cleanup waits for the watcher to release its lock on normal exit.
func watchSession(lease *workspace.SessionLease, end func()) func() {
    const interval = 250 * time.Millisecond // Limit idle metadata probes, even for hung guests.

    stop := make(chan struct{})
    done := make(chan struct{})

    go func() {
        defer close(done)

        ticker := time.NewTicker(interval)

        defer ticker.Stop()

        for {
            select {
            case <-stop:
                lease.Close()

                return

            case <-ticker.C:
                if lease.EndRequested() {
                    lease.Close()
                    end()

                    return
                }
            }
        }
    }()

    return func() {
        close(stop)

        <-done
    }
}

// sharedSessionActive detects an installed session left running when a
// Workplace was closed. Reading the installed catalog must wait for its lock.
func sharedSessionActive(rows []desktop.SessionRow) bool {
    return slices.ContainsFunc(rows, func(row desktop.SessionRow) bool {
        return row.Shared
    })
}

// unavailableMemory distinguishes a missing reading from a real byte count.
const unavailableMemory = 0

// sessionMemory reports resident host memory once per process. Members
// of a live desktop run inside the host and have no separate working set.
func sessionMemory(app workspace.RunningSession) string {
    const unknown = "—" // Missing measurement, including a concurrent exit.

    if app.Key == liveMemberKey {
        return "Shared"
    }

    if app.PID <= 0 || app.PID > math.MaxInt32 {
        return unknown
    }

    size := residentBytes(app.PID)

    if size <= unavailableMemory {
        return unknown
    }

    return desktop.FormatFileSize(size)
}

// launcherSessions formats live times separately from completed usage.
// Displaying a row never requires opening its locked guest file system.
func launcherSessions(base string) ([]desktop.SessionRow, error) {
    const startFormat = "Jan 02 15:04:05" // Local wall time, with seconds to tell simultaneous launches apart.

    sessions, err := workspace.RunningSessions(base)

    if err != nil {
        return nil, err
    }

    rows := make([]desktop.SessionRow, 0, len(sessions))
    now := time.Now()

    for _, app := range sessions {
        drive := "Temporary C:"

        if app.Key == liveHostKey {
            drive = "Desktop host"
        } else if app.Key == liveMemberKey {
            drive = "Live C:"
        } else if app.Shared {
            drive = "Shared C:"
        } else if app.Private {
            drive = "Private C:"
        }

        elapsed := max(0, now.Sub(app.Started)).Truncate(time.Second)

        rows = append(rows, desktop.SessionRow{
            ID:      app.ID,
            Key:     app.Key,
            Name:    app.Name,
            Drive:   drive,
            Shared:  app.Shared,
            Started: app.Started.Local().Format(startFormat),
            Elapsed: elapsed.String(),
            Memory:  sessionMemory(app),
            PID:     app.PID,
            Ending:  app.Ending,
        })
    }

    return rows, nil
}
