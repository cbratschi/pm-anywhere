package pm

import (
    "os"
    "strings"
    "testing"
    "time"
)

// privateREXXDirectory selects only explicitly supplied guest binaries.
func privateREXXDirectory(t *testing.T) string {
    t.Helper()

    dir := os.Getenv("PMANYWHERE_TEST_VXREXX")

    if dir == "" {
        t.Skip("set PMANYWHERE_TEST_VXREXX to a private OS/2 calculator and interpreter directory")
    }

    useTestEngine(t)

    return dir
}

// reginaLibraries reads the OS/2 interpreter and its two runtime imports.
// All three modules execute inside the guest CPU.
func reginaLibraries(t *testing.T, dir string) map[string][]byte {
    t.Helper()

    libs := make(map[string][]byte)

    for _, name := range []string{"REGINA.DLL", "LIBCN0.DLL", "GCC1.DLL"} {
        libs[name] = privateGuestFile(t, dir, name)
    }

    return libs
}

// settleCalculator runs immediately pending work only. The calculator
// normally sleeps on a timed semaphore while the PM thread handles input.
func settleCalculator(t *testing.T, m *Machine) {
    t.Helper()

    const responseTime = 10 * time.Second // Allow for interpreted guest startup on Wasm.

    until := time.Now().Add(responseTime)

    for !m.Stopped() && (m.Busy() || m.BackgroundReady() || m.WakeDelay() == nextTurn) {
        if time.Now().After(until) {
            t.Fatalf("calculator did not return to input at %s", m.LastAPI)
        }

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }
}

// calculatorLabel requires the visible result or caption in the host's
// client drawing. A PM control that exists only in guest memory cannot pass.
func calculatorLabel(t *testing.T, m *Machine, text string) {
    t.Helper()

    if view := m.Canvas(); view != nil {
        for _, run := range view.Runs {
            if run.Text == text {
                return
            }
        }
    }

    t.Fatalf("calculator did not display %q after %s", text, m.LastAPI)
}

// pressCalculatorKey delivers the same client coordinates and press/release
// sequence as the desktop, including a test for feedback on button down.
func pressCalculatorKey(t *testing.T, m *Machine, key string) {
    t.Helper()

    calculatorLabel(t, m, key)

    for handle, control := range m.controls {
        if control.Class != wcButton || m.titles[handle] != key {
            continue
        }

        origin, size := m.origins[handle], m.sizes[handle]
        x := origin[0] + size[0] / 2
        y := m.sizes[m.clientHWND][1] - origin[1] - size[1] / 2

        if !m.PressButton(x, y) || m.pressed != handle {
            t.Fatalf("no press feedback on %q", key)
        }

        if err := m.Click(x, y); err != nil {
            t.Fatal(err)
        }

        settleCalculator(t, m)

        return
    }

    t.Fatalf("no calculator key %q", key)
}

// TestVXREXXCalculator runs the original application with the optional
// guest interpreter and PM Anywhere's own SOM. No IBM DLL, host mount,
// application patch or host arithmetic is required.
func TestVXREXXCalculator(t *testing.T) {
    const program = "CALC.EXE"

    dir := privateREXXDirectory(t)
    libs := reginaLibraries(t, dir)
    libs["VROBJ.DLL"] = privateGuestFile(t, dir, "VROBJ.DLL")

    m, err := NewWithLibraries(program, privateGuestFile(t, dir, program), "", libs)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.StandardDialogs = true

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    settleCalculator(t, m)

    if m.network.transport != nil || m.Title() != "Calculator" || m.Stopped() || m.ConsoleIOWaiting() {
        t.Fatalf("expected offline PM input, got %q at %s", m.Title(), m.LastAPI)
    }

    calculatorLabel(t, m, "0.")

    m.AsyncWorkers = true

    m.EnableInteractiveScheduling()

    //exercise every key including entry clearing, decimal input, percent and the memory register
    for _, step := range []struct {
        keys, display string
    }{
        {"6", "6."},
        {"*", "6."},
        {"7", "7."},
        {"=", "42."},
        {"C", "0."},
        {"9 + 3 =", "12."},
        {"C 4 2 CE", "0."},
        {"9 - 5 =", "4."},
        {"C 1 2 . 5 / 5 =", "2.5"},
        {"C 2 0 0 * 1 0 %", "0.1"},
        {"=", "20."},
        {"MC C 8 M+ C MR", "8."},
        {"3 M- C MR", "5."},
        {"MC C MR", "0."},
    } {
        for _, key := range strings.Fields(step.keys) {
            pressCalculatorKey(t, m, key)
        }

        calculatorLabel(t, m, step.display)
    }

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    settleCalculator(t, m)

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatalf("calculator close returned %d at %s", m.ExitCode, m.LastAPI)
    }
}

// TestInstalledVXREXX starts an executable from PATH with its interpreter
// and support libraries reachable only through the guest's LIBPATH.
func TestInstalledVXREXX(t *testing.T) {
    const program = "CALC.EXE"

    dir := privateREXXDirectory(t)
    drive := installedTestDrive(t)

    if _, err := drive.Put("C:\\BIN\\" + program, privateGuestFile(t, dir, program)); err != nil {
        t.Fatal(err)
    }

    modules := reginaLibraries(t, dir)
    modules["VROBJ.DLL"] = privateGuestFile(t, dir, "VROBJ.DLL")

    for name, data := range modules {
        if _, err := drive.Put("C:\\LIB\\" + name, data); err != nil {
            t.Fatal(err)
        }
    }

    m, err := drive.StartProgram(program, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    settleCalculator(t, m)

    if m.network.transport != nil || m.moduleHandle("REXX") != rexxModule ||
        m.moduleHandle("REXXAPI") != rexxAPIModule || m.rexxProvider() == nil {
        t.Fatal("installed calculator did not bind the guest interpreter offline")
    }

    for _, key := range []string{"6", "*", "7", "="} {
        pressCalculatorKey(t, m, key)
    }

    calculatorLabel(t, m, "42.")

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    settleCalculator(t, m)

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatalf("installed calculator close returned %d at %s", m.ExitCode, m.LastAPI)
    }
}
