package main

import (
    "io"
    "os"
    "path/filepath"
    "runtime"
    "slices"
    "strings"
    "testing"
    "time"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
)

// TestLivePipe accepts only complete Workplace IDs and verifies that
// unrelated launch modes cannot reach the live controller.
func TestLivePipe(t *testing.T) {
    key := strings.Repeat("a", objectKeyBytes)
    pipe := newLaunchPipe()
    input, output := io.Pipe()
    exited := make(chan struct{})

    defer close(exited)
    defer input.Close()

    go pipe.forward(output, exited)

    for _, value := range []string{"", key + "\n", strings.ToUpper(key), "C:\\PROGRAM.EXE"} {
        if pipe.send(value) == nil {
            t.Fatalf("accepted invalid launch %q", value)
        }
    }

    if err := pipe.send(key); err != nil {
        t.Fatal(err)
    }

    if got := <-desktopKeys(input); got != key {
        t.Fatalf("sent %q, received %q", key, got)
    }

    if _, ok := <-desktopKeys(strings.NewReader(key[1:])); ok {
        t.Fatal("truncated request reached the program loader")
    }

    opts := desktop.Options{LiveDesktop: true}
    row := launcherApp{installed: &systemSelection{key: key}}

    args := row.arguments("base", opts)

    if !slices.Contains(args, "-live-desktop") {
        t.Fatal("missing shared PM opt-in", args)
    }

    if slices.Contains(args, "-guest-commands") {
        t.Fatal("live desktop inherited the shared drive command policy", args)
    }

    for _, app := range []launcherApp{
        {installed: &systemSelection{key: key, document: "C:\\DATA.TXT"}},
        {installed: row.installed, terminal: true},
        {example: "files"},
    } {
        if app.liveSelection() || slices.Contains(app.arguments("base", opts), "-live-desktop") {
            t.Fatal("incompatible app joined the live desktop")
        }
    }
}

// liveTestPrograms prepares an original panel and browser under a disposable
// locked profile, then releases it before starting the separate native host.
func liveTestPrograms(t *testing.T, base string) map[string]launcherApp {
    t.Helper()

    profile, drive, err := openSystemDrive(sharedDirectory(base), storageOptions{})

    if err != nil {
        t.Fatal(err)
    }

    defer profile.Close()
    defer drive.Close()

    const archive = "../../apps/fbrowser.zip"

    packed, err := program.ReadFile(archive)

    if err != nil {
        t.Fatal(err)
    }

    for _, member := range []string{"FBCENTER.EXE", "FBROWSER.EXE"} {
        name, data, err := program.Decode(archive, packed, member)

        if err != nil {
            t.Fatal(err)
        }

        path, err := drive.Put(name, data)

        if err != nil {
            t.Fatal(err)
        }

        inputs, err := program.ArchiveInputs(packed, member)

        if err != nil {
            t.Fatal(err)
        }

        for dll, payload := range inputs.Libraries {
            if _, err := drive.Put(dll, payload); err != nil {
                t.Fatal(err)
            }
        }

        if err := drive.RegisterWorkplaceProgram(path, member); err != nil {
            t.Fatal(err)
        }
    }

    programs, err := drive.WorkplacePrograms("")

    if err != nil {
        t.Fatal(err)
    }

    apps := make(map[string]launcherApp)

    for _, row := range programs {
        apps[row.Title] = installedApp(row, "")
    }

    if err := profile.Checkpoint(drive, false); err != nil {
        t.Fatal(err)
    }

    return apps
}

// TestLiveWorkplaceProcess runs a separately built local PM Anywhere
// executable. One host must survive stopping either of its two guests.
func TestLiveWorkplaceProcess(t *testing.T) {
    const (
        deadline    = 20 * time.Second      // Includes a cold Tk and CPU load.
        poll        = 40 * time.Millisecond // Several samples per Workplace refresh.
        oneProgram  = 1                     // The host control row is counted separately.
        twoPrograms = 2
    )

    if os.Getenv("PMANYWHERE_TEST_LIVE_UI") != "1" {
        t.Skip("requires a native window server and release/pm-live-test")
    }

    path := "../../release/pm-live-test"

    if runtime.GOOS == "windows" {
        path += ".exe"
    }

    executable, err := filepath.Abs(path)

    if err != nil {
        t.Fatal(err)
    }

    base := t.TempDir()
    apps := liveTestPrograms(t, base)
    opts := desktop.Options{Theme: "warp4", Language: "en", LiveDesktop: true}
    first := apps["FBCENTER.EXE"]
    second := apps["FBROWSER.EXE"]
    first.forwarding = newLaunchPipe()
    done := make(chan struct{})

    if err := first.launch(executable, base, opts, storageOptions{}, func() { close(done) }); err != nil {
        t.Fatal(err)
    }

    //emergency cleanup can only address this temporary directory's host
    defer func() {
        rows, _ := launcherSessions(base)

        for _, row := range rows {
            if row.Key == liveHostKey {
                _ = workspace.RequestSessionEnd(base, row.ID)

                select {
                case <-done:

                case <-time.After(deadline):
                    t.Error("temporary desktop did not exit")
                }
            }
        }
    }()

    var host, panel, browser desktop.SessionRow

    timeout := time.After(deadline)
    tick := time.NewTicker(poll)

    defer tick.Stop()

    for {
        select {
        case <-done:
            if browser.ID == "" || !browser.Ending {
                t.Fatal("guest host ended before the independent stop requests")
            }

            rows, err := launcherSessions(base)

            if err != nil || len(rows) != 0 {
                t.Fatal("stale session after the host exited", rows, err)
            }

            return

        case <-timeout:
            t.Fatal("timeout waiting for live PM programs", host.Name, panel.Name, browser.Name)

        case <-tick.C:
        }

        rows, err := launcherSessions(base)

        if err != nil {
            t.Fatal(err)
        }

        var programs []desktop.SessionRow

        for _, row := range rows {
            if row.Key == liveHostKey {
                host = row
            } else if row.Key == liveMemberKey {
                programs = append(programs, row)
            }
        }

        if host.ID == "" || len(programs) == 0 {
            continue
        }

        if panel.ID == "" {
            panel = programs[0]

            if err := first.forwarding.send(second.installed.key); err != nil {
                t.Fatal(err)
            }

            continue
        }

        if browser.ID == "" && len(programs) == twoPrograms {
            for _, row := range programs {
                if row.ID != panel.ID {
                    browser = row
                }
            }

            if browser.ID == "" || browser.PID != host.PID || panel.PID != host.PID ||
                !strings.Contains(browser.Name, "File Browser") {
                t.Fatal("the two programs did not reach the same live host", programs)
            }

            if err := workspace.RequestSessionEnd(base, panel.ID); err != nil {
                t.Fatal(err)
            }

            continue
        }

        if len(programs) == oneProgram && programs[0].ID == browser.ID && !browser.Ending {
            if err := workspace.RequestSessionEnd(base, browser.ID); err != nil {
                t.Fatal(err)
            }

            browser.Ending = true
        }
    }
}
