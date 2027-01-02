package pm

import (
    "crypto/sha256"
    "fmt"
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "testing"
    "time"

    "pmanywhere/program"
)

// installerTurns bounds CPU continuations and startup or progress timers.
// WarpIN uses a two-second splash timer and a shorter worker sleep.
const installerTurns = 1500

// startInstaller drives synchronous desktop startup or the sliced browser
// entry point, including any transfer from the self-extractor to its child.
func startInstaller(t *testing.T, m *Machine) *Machine {
    t.Helper()

    m.StandardDialogs = true

    if runtime.GOOS == "js" {
        m.AsyncStartup = true
        m.AsyncFrames = true
        m.AsyncFiles = true

        m.EnableInteractiveScheduling()
    }

    for range installerTurns {
        next, err := m.RunStartup()

        if err != nil {
            t.Fatal(err)
        }

        m = next

        if !m.Busy() {
            m.AsyncStartup = false
            m.AsyncWorkers = true

            m.EnableInteractiveScheduling()

            return m
        }

        time.Sleep(time.Duration(m.ResumeDelay()) * time.Millisecond)
    }

    t.Fatal("installer startup did not yield a window", m.LastAPI)

    return nil
}

// installerScreen advances actual PM timers and workers until the requested
// text is painted. The test never injects a timer or an owner notification.
func installerScreen(t *testing.T, m *Machine, expected string) *ClientView {
    t.Helper()

    const (
        deadline    = 30 * time.Second // Allow for WASM startup on a slower test host.
        latestTimer = 3 * time.Second  // Slightly longer than the splash screen.
    )

    end := time.Now().Add(deadline)
    text := ""

    for i := 0; i < installerTurns && !m.Stopped() && time.Now().Before(end); i++ {
        if m.Busy() {
            //wait for the caller's timer before consuming another continuation
            time.Sleep(time.Duration(max(nextTurn, m.ResumeDelay())) * time.Millisecond)

            if err := m.Run(); err != nil {
                t.Fatal(err)
            }

            continue
        }

        if view := m.Canvas(); view != nil {
            var runs strings.Builder

            for _, run := range view.Runs {
                runs.WriteString(run.Text)
            }

            text = runs.String()

            if strings.Contains(text, expected) {
                return view
            }
        }

        if !m.BackgroundReady() {
            delay := time.Duration(m.WakeDelay()) * time.Millisecond

            if delay <= noWake || delay > latestTimer {
                break
            }

            time.Sleep(delay)
        }

        if _, err := m.WakeWorker(); err != nil {
            t.Fatal(err)
        }
    }

    t.Fatalf(
        "missing %q on %q, last API %s, exit %d, text %q",
        expected,
        m.Title(),
        m.LastAPI,
        m.ExitCode,
        text,
    )

    return nil
}

// installerClick sends a pointer gesture in logical client coordinates.
func installerClick(t *testing.T, m *Machine, x, y int) {
    t.Helper()

    if _, err := m.PressControl(x, y, noModifiers); err != nil {
        t.Fatal(err)
    }

    if err := m.Click(x, y); err != nil {
        t.Fatal(err)
    }

    for range installerTurns {
        if !m.Busy() {
            return
        }

        time.Sleep(time.Duration(m.ResumeDelay()) * time.Millisecond)

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    t.Fatal("installer did not finish processing a click", m.LastAPI)
}

// installerButton clicks the displayed caption including any arrow glyph.
// An unexpected page must fail the test rather than advance to another step.
func installerButton(t *testing.T, m *Machine, caption string) {
    t.Helper()

    view := installerScreen(t, m, caption)

    for _, run := range view.Runs {
        if run.Text != caption {
            continue
        }

        x := run.Left() + run.Width() / 2
        y := run.Y + run.Font.Metrics().Height() / 2

        for _, button := range view.Buttons {
            if x >= button.X && x < button.X + button.W && y >= button.Y && y < button.Y + button.H {
                installerClick(t, m, x, y)

                return
            }
        }
    }

    t.Fatalf("missing installer button %q on %q", caption, m.Title())
}

// installerChoices checks the guest's owner-drawn checkbox and toggles it
// back on before installing. Both image and hit point come from the tree.
func installerChoices(t *testing.T, m *Machine) {
    t.Helper()

    const option = "Modify CONFIG.SYS"

    installerScreen(t, m, option)

    for h, view := range m.containers {
        if len(view.tree) == 0 || view.tree[0].label != option {
            continue
        }

        row := view.tree[0]
        origin := m.origin(h)
        client := m.origin(m.clientHWND)
        middle := row.icon.Min.Add(row.icon.Size().Div(2))
        x := origin[0] - client[0] + middle.X
        y := m.sizes[m.clientHWND][1] - origin[1] + client[1] - m.sizes[h][1] + middle.Y

        if row.pixels == nil {
            t.Fatal("missing checkbox pixels")
        }

        before := sha256.Sum256(row.pixels.Pix)

        for _, selected := range []bool{false, true} {
            installerClick(t, m, x, y)
            installerScreen(t, m, option)

            if len(view.tree) == 0 || view.tree[0].pixels == nil ||
                (sha256.Sum256(view.tree[0].pixels.Pix) == before) != selected {
                t.Fatalf("unchanged or missing checkbox, expected selected=%v", selected)
            }
        }

        return
    }

    t.Fatal("missing configuration records")
}

// TestWarpINUI launches the original ZIP in a private drive and checks that
// the guest displays the license page, goes back and exits without accepting
// any terms. The optional package test reuses the extracted guest files.
func TestWarpINUI(t *testing.T) {
    const (
        archive     = "warpin-1-0-26.zip"
        archiveHash = "87f68e4cce4a8a6d87505b7f90ed1c5b7dddfdf72a8e2cc0f8a9378d0b9b2199"
        welcome     = "Welcome to WarpIN!"
        installer   = "C:\\TEMP\\WARPIN.EXE"
        binaryHash  = "34d0b4ed49d202add20b3a4c58377352b8768e437100abdf07393fac2394bc5b"
    )

    dir := os.Getenv("PMANYWHERE_TEST_WARPIN")

    if dir == "" {
        t.Skip("set PMANYWHERE_TEST_WARPIN to the private WarpIN fixtures")
    }

    if _, err := os.Stat(filepath.Join(dir, archive)); os.IsNotExist(err) {
        t.Skip("optional WarpIN graphical installer ZIP unavailable")
    }

    data := checkedInstallerFile(t, dir, archive, archiveHash)
    name, executable, err := program.Decode(archive, data, "")

    if err != nil {
        t.Fatal(err)
    }

    parent, err := New(name, executable, "")

    if err != nil {
        t.Fatal(err)
    }

    defer parent.Close()

    child := startInstaller(t, parent)

    if child == parent || parent.Stopped() || child.Name != installer ||
        parent.network.transport != nil || child.network.transport != nil || child.command != nil {
        t.Fatal("expected an independent offline graphical child while the launcher waits", child.Name)
    }

    installerScreen(t, child, welcome)

    extracted := child.Drive.files[installer]

    if fmt.Sprintf("%x", sha256.Sum256(extracted)) != binaryHash {
        t.Fatal("unexpected graphical installer image")
    }

    installerButton(t, child, "Next \x10")
    installerScreen(t, child, "GNU GENERAL PUBLIC LICENSE")
    installerButton(t, child, "\x11 Back")
    installerScreen(t, child, welcome)
    installerButton(t, child, "Cancel")
    installerButton(t, child, "Yes")

    if !child.Stopped() || !parent.Stopped() || child.ExitCode != rcOK ||
        parent.ExitCode != rcOK || parent.Drive.HasPath(installer) {
        t.Fatalf("unfinished installer cleanup, parent %d, child %d", parent.ExitCode, child.ExitCode)
    }

    if _, err := child.SnapshotSystem(); err == nil {
        t.Fatal("a temporary installer acquired a persistent system snapshot")
    }

    t.Run("package", func(t *testing.T) {
        testGraphicalPackage(t, dir, extracted)
    })
}

// testGraphicalPackage registers the standalone installer on a different
// disposable drive and installs 4OS/2 with its original graphical script.
// Only this selected root may use the supplied guest command interpreter.
func testGraphicalPackage(t *testing.T, dir string, executable []byte) {
    t.Helper()

    const (
        database = "C:\\DATBAS_C.INI"
        argument = "C:\\" + shellPackage
    )

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    files := installerTools(t, dir)
    files["C:\\WARPIN.EXE"] = executable
    files[argument] = checkedInstallerFile(t, dir, shellPackage, shellPackageHash)

    for path, data := range files {
        name := strings.Replace(path, "C:\\WIC\\", "C:\\", 1)

        if _, err := drive.Put(name, data); err != nil {
            t.Fatal(err)
        }
    }

    //an existing Workplace shortcut must not become a second launcher entry
    if err := drive.RegisterWorkplaceProgram("C:\\WARPIN.EXE", "WarpIN"); err != nil {
        t.Fatal(err)
    }

    registerInstaller(t, drive)

    installer := installerShortcut(t, drive)

    config := string(drive.files["C:\\CONFIG.SYS"])
    empty := len(drive.files[database])

    const oneHandler = 1 // Only the installer registered a WPI filename filter.

    handlers, err := drive.WorkplacePrograms(argument)

    if err != nil || len(handlers) != oneHandler || handlers[0].Title != "WarpIN" ||
        handlers[0].Terminal || !strings.EqualFold(handlers[0].Arguments, argument) {
        t.Fatalf("guest archive association: %+v %v", handlers, err)
    }

    m, _, err := drive.StartWorkplaceProgram(handlers[0].Key, argument)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.EnableCommandSession(); err != nil {
        t.Fatal(err)
    }

    startInstaller(t, m)
    installerScreen(t, m, "4OS/2 Base")
    installerButton(t, m, "Next \x10")
    installerButton(t, m, "Yes")
    installerChoices(t, m)
    installerButton(t, m, "Next \x10")
    installerButton(t, m, "Install \x10")
    installerButton(t, m, "Yes")
    installerScreen(t, m, "Installation has completed")
    installerButton(t, m, "OK")

    if !m.Stopped() || m.ExitCode != rcOK || m.network.transport != nil ||
        m.command.related != 0 || len(drive.files[database]) <= empty {
        t.Fatalf("package installation failed at %s with exit %d", m.LastAPI, m.ExitCode)
    }

    verifyShellInstallation(t, drive, config)
    checkInstallerDatabase(t, drive, installer)
}

// installerShortcut checks the two independent WPProgram objects left by
// manual registration and the installer. The picker combines identical
// launches without removing either guest object or its associations.
func installerShortcut(t *testing.T, drive *Drive) string {
    t.Helper()

    const (
        shortcuts = 2 // Launcher registration and the guest-created program.
        visible   = 1 // Equal title, executable, directory and launch arguments.
    )

    objects, err := drive.workplaceObjects("")

    if err != nil || len(objects) != shortcuts || objects[0].Key == objects[1].Key {
        t.Fatalf("installer object identities: %v, %v", objects, err)
    }

    programs, err := drive.WorkplacePrograms("")

    if err != nil || len(programs) != visible || programs[0].Title != "WarpIN" {
        t.Fatalf("expected one installer in Programs: %v, %v", programs, err)
    }

    return programs[0].Key
}

// checkInstallerDatabase launches the original program without a document
// after the wizard has installed a package. Selecting a row lets the guest's
// own timer populate the file list in the opposite pane.
func checkInstallerDatabase(t *testing.T, drive *Drive, key string) {
    t.Helper()

    const (
        packageName = "4OS/2"
        fileName    = "4os2.exe"
        panel       = "Selected package"
        wider       = 240 // Additional logical pels to exercise the split client.
    )

    m, _, err := drive.StartWorkplaceProgram(key, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    startInstaller(t, m)

    view := installerScreen(t, m, packageName)
    row, ok := stripCaption(view, packageName)

    if !ok || row.Width() < row.Font.Metrics().Width(packageName) {
        t.Fatal("the database did not show the complete package name")
    }

    installerClick(t, m, row.Left() + row.Width() / 2, row.Y + row.Font.Metrics().Height() / 2)

    selected := installerScreen(t, m, fileName)
    before, ok := stripCaption(selected, panel)

    if !ok {
        t.Fatal("missing package details")
    }

    if err := m.Resize(selected.Width + wider, selected.Height); err != nil {
        t.Fatal(err)
    }

    resized := installerScreen(t, m, fileName)
    after, ok := stripCaption(resized, panel)

    if !ok || after.Left() <= before.Left() {
        t.Fatal("the package details did not move with the resized client")
    }

    closeDesktopTool(t, m)

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatal("the database window did not close", m.LastAPI)
    }
}

// registerInstaller runs the program's own registration prompts before the
// package is opened on the same disposable system drive.
func registerInstaller(t *testing.T, drive *Drive) {
    t.Helper()

    const application = "C:\\WARPIN.EXE"

    launch, err := drive.WorkplacePrograms(application)

    if err != nil || len(launch) == 0 {
        t.Fatal("missing installer executable", err)
    }

    setup, _, err := drive.StartWorkplaceProgram(launch[0].Key, application)

    if err != nil {
        t.Fatal(err)
    }

    defer setup.Close()

    startInstaller(t, setup)
    installerScreen(t, setup, "registered as the active WarpIN installation")
    installerButton(t, setup, "Yes")
    installerScreen(t, setup, "Workplace Shell folder and objects")
    installerButton(t, setup, "OK")

    if !setup.Stopped() || setup.ExitCode != rcOK {
        t.Fatal("registration failed", setup.LastAPI)
    }
}
