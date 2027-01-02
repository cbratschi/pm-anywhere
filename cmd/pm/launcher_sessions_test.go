package main

import (
    "context"
    "os"
    "os/exec"
    "testing"
    "time"

    "pmanywhere/internal/workspace"
)

// TestSessionWatcher keeps the main goroutine out of the PM event loop.
// A busy guest cannot prevent its own host from receiving a confirmed stop.
func TestSessionWatcher(t *testing.T) {
    const deadline = 5 * time.Second // Allow several watcher ticks on loaded CI hosts.

    base := t.TempDir()
    lease, err := workspace.StartSession(base, workspace.RunningSession{Name: "Busy guest", Shared: true})

    if err != nil {
        t.Fatal(err)
    }

    ended := make(chan struct{})
    stop := watchSession(lease, func() { close(ended) })

    defer stop()

    rows, err := workspace.RunningSessions(base)

    if err != nil || len(rows) != 1 || !rows[0].Shared {
        t.Fatalf("active workspace: %+v, %v", rows, err)
    }

    if err = workspace.RequestSessionEnd(base, rows[0].ID); err != nil {
        t.Fatal(err)
    }

    select {
    case <-ended:
        rows, err = workspace.RunningSessions(base)

        if err != nil || len(rows) != 0 {
            t.Fatalf("ended session still listed: %+v, %v", rows, err)
        }

    case <-time.After(deadline):
        t.Fatal("session watcher required the guest event loop")
    }
}

// TestStopBlockedProcess exercises a genuine process exit, including lock
// release. The disposable child deliberately never services a PM event.
func TestStopBlockedProcess(t *testing.T) {
    const (
        fixture = "PMANYWHERE_TEST_BLOCKED_HOST"
        name    = "Blocked document"
        key     = "blocked"
        timeout = 12 * time.Second      // Bound a slow child startup as well as the stop request.
        poll    = 25 * time.Millisecond // Check several times per watcher tick.
    )

    if base := os.Getenv(fixture); base != "" {
        o := options{workspaceDir: base}
        finish := o.trackSession(name)

        defer finish()

        //represent an unresponsive main loop without consuming a CPU
        time.Sleep(timeout)
        t.Fatal("blocked guest survived the launcher request")
    }

    base := t.TempDir()
    ctx, cancel := context.WithTimeout(t.Context(), timeout)

    defer cancel()

    host := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStopBlockedProcess$")
    host.Env = append(
        os.Environ(),
        fixture + "=" + base,
        "PMANYWHERE_LAUNCHER_CHILD=1",
        launchActivityBase + "=" + base,
        launchActivityKey + "=" + key,
    )

    if err := host.Start(); err != nil {
        t.Fatal(err)
    }

    done := make(chan error, 1)

    go func() {
        done <- host.Wait()
    }()

    ticker := time.NewTicker(poll)

    defer ticker.Stop()

    requested := false

    for {
        select {
        case err := <-done:
            if err != nil || !requested {
                t.Fatalf("session ended before a successful request: %v", err)
            }

            rows, err := workspace.RunningSessions(base)

            if err != nil || len(rows) != 0 {
                t.Fatalf("blocked host remained active: %+v %v", rows, err)
            }

            return

        case <-ticker.C:
            if requested {
                continue
            }

            rows, err := launcherSessions(base)

            if err != nil {
                t.Fatal(err)
            }

            if len(rows) == 0 {
                continue
            }

            if len(rows) != 1 || rows[0].PID != host.Process.Pid || rows[0].Key != key ||
                rows[0].Name != name || rows[0].Drive != "Private C:" || sharedSessionActive(rows) {
                t.Fatalf("unexpected registered child: %+v", rows)
            }

            if err := workspace.RequestSessionEnd(base, rows[0].ID); err != nil {
                t.Fatal(err)
            }

            requested = true
        }
    }
}
