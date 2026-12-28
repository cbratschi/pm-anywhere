package pm

import (
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "testing"

    "pmanywhere/program"
)

// useTestEngine finds the repository DLL when Go builds tests in a temporary
// directory. A user-supplied absolute library path always takes precedence.
func useTestEngine(t testing.TB) {
    t.Helper()

    if runtime.GOOS != "windows" || os.Getenv("PMANYWHERE_UNICORN") != "" {
        return
    }

    path, err := filepath.Abs("../release/unicorn.dll")

    if err != nil {
        t.Fatal(err)
    }

    t.Setenv("PMANYWHERE_UNICORN", path)
}

// loadTest starts a fresh fixture and registers emulator cleanup. Local OS/2
// programs are optional so the source tree can be shared without their binaries.
func loadTest(t testing.TB, archive, member, args string) *Machine {
    t.Helper()
    useTestEngine(t)

    path := "../apps/" + archive

    if _, err := os.Stat(path); os.IsNotExist(err) {
        t.Skip("missing local archive " + archive)
    }

    name, data, err := program.Read(path, member)

    if err != nil {
        t.Fatal(err)
    }

    m, err := New(name, data, args)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    if os.Getenv("TRACE") != "" {
        m.Trace = os.Stderr
    }

    return m
}

// TestBitmap drives real menu IDs through the viewer's own window procedure.
func TestBitmap(t *testing.T) {
    m := loadTest(t, "bitmap.zip", "", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Title() != "Bitmap Viewer 1.20" || len(m.Buttons) != 3 || len(m.Menu) != 3 {
        t.Fatal(m.Title(), m.Menu, m.Buttons)
    }

    if err := m.Command(999); err != nil {
        t.Fatal(err)
    }

    dialogs := m.TakeDialogs()

    if len(dialogs) != 1 || !strings.Contains(dialogs[0].Text, "Christoph Bratschi") {
        t.Fatal(dialogs)
    }

    p, err := m.Drive.Put("image.bmp", m.Image.Resource(2, 100))

    if err != nil {
        t.Fatal(err)
    }

    m.Choose = func() string { return p }

    if err := m.Command(24330); err != nil {
        t.Fatal(err)
    }

    if m.Drawing == nil || m.Drawing.W != 16 || m.Drawing.H != 15 {
        t.Fatal(m.Drawing, m.Title(), m.dialogs)
    }

    if err := m.Command(201); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(355, 221); err != nil {
        t.Fatal(err)
    }

    if m.Drawing == nil || m.Drawing.W != 355 || m.Drawing.H != 221 || !m.Drawing.Stretch {
        t.Fatal(m.Drawing)
    }

    if err := m.Command(24329); err != nil {
        t.Fatal(err)
    }

    if m.Drawing != nil {
        t.Fatal("New did not clear")
    }

    if err := m.Quit(); err != nil || m.ExitCode != 0 {
        t.Fatal(err, m.ExitCode)
    }
}

// TestXML runs the original command-line parser and checks redirected VIO text.
func TestXML(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "SDK/XMLCHECK.EXE", "TEST.XML")
    _, err := m.Drive.Put("test.xml", []byte("<?xml version=\"1.0\"?><hello>PM Anywhere</hello>"))

    if err != nil {
        t.Fatal(err)
    }

    if err = m.Run(); err != nil {
        t.Fatal(err)
    }

    t.Log(m.Console())

    if m.ExitCode != 0 ||
        !strings.Contains(m.Console(), "PM Anywhere") ||
        !strings.Contains(m.Console(), "Done.") {
        t.Fatal(m.ExitCode)
    }
}

// TestFileBrowserStartup requires the original guest to create the primary
// frame, address field, toolbar and status text before yielding to WinGetMsg.
func TestFileBrowserStartup(t *testing.T) {
    const pendingExit = -1 // No exit code before the guest terminates.

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    checkBrowserDrives(t, m, "ABC")

    if len(m.Image.Imports) != 254 || !strings.HasPrefix(m.Title(), "File Browser") ||
        m.ExitCode != pendingExit || len(m.Labels) == 0 ||
        !m.InBrowser() || !strings.EqualFold(m.Browser().Address, "C:\\") {
        t.Fatal(m.Title(), m.Buttons, m.Labels, m.ExitCode)
    }

    if m.DeniedThreads != 0 ||
        m.Buttons[0].X != m.Browser().Field.X + m.Browser().Field.W + 10 ||
        m.Buttons[0].Y != 3 {
        t.Fatal("unexpected worker or toolbar state", m.DeniedThreads, m.Buttons)
    }

    if err := m.Resize(716, 440); err != nil {
        t.Fatal(err)
    }
}
