package pm

import (
    "os"
    "strings"
    "testing"
    "time"

    "pmanywhere/internal/vio"
)

// TestOriginal4OS2 exercises the unmodified OS/2 command processor through
// its keyboard and video APIs using only a temporary virtual drive.
func TestOriginal4OS2(t *testing.T) {
    const (
        unmodifiedKey = 0 // No keyboard modifiers.
        normalExit    = 0 // Successful EXIT status.
    )

    dir := os.Getenv("PMANYWHERE_TEST_4OS2")

    if dir == "" {
        t.Skip("set PMANYWHERE_TEST_4OS2 to a private 4OS2 5.00.0 directory")
    }

    exe := privateGuestFile(t, dir, "4OS2.EXE")
    libs := map[string][]byte{
        "JPOS2DLL.DLL": privateGuestFile(t, dir, "JPOS2DLL.DLL"),
    }
    m, err := NewWithLibraries("4OS2.EXE", exe, "", libs)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if _, err := m.Drive.Put("4OS2H.MSG", privateGuestFile(t, dir, "4OS2H.MSG")); err != nil {
        t.Fatal(err)
    }

    settings, err := os.ReadFile("../examples/text/4OS2.INI")

    if err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put("4OS2.INI", settings); err != nil {
        t.Fatal(err)
    }

    //use an unambiguous date so a US date order cannot pass as Swiss
    stamp, err := time.Parse(time.DateTime, "2023-11-27 14:35:00")

    if err != nil {
        t.Fatal(err)
    }

    m.nls.fallback = regionalLocale("de_CH")

    m.Drive.SetModified("4OS2H.MSG", stamp)

    if err := m.EnableWindowedTerminal(); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    press := func(key string) {
        t.Helper()

        if err := m.TerminalKey(vio.Key(key, unmodifiedKey)); err != nil {
            t.Fatal(key, err)
        }
    }

    submit := func(line string) {
        t.Helper()

        for _, ch := range line {
            press(string(ch))
        }

        press("Enter")
    }

    screen := shellScreen(t, m)

    if !strings.Contains(screen, "4OS2 5.00.0 OS/2 Version is 4.50") ||
        !strings.HasSuffix(screen, `[c:\]`) ||
        strings.Contains(screen, "Warning:") {
        t.Fatal(screen)
    }

    submit("md test")
    submit("cd test")

    if !strings.EqualFold(m.Title(), "C:\\TEST") {
        t.Fatal("directory title", m.Title())
    }

    submit("title live")
    submit("history /?")

    if m.Title() != "live" || !strings.Contains(shellScreen(t, m), "Usage: HISTORY") {
        t.Fatal(m.Title(), shellScreen(t, m))
    }

    submit("cd ..")
    submit("dir")

    cells, cursor, err := m.TerminalScreen()

    if err != nil {
        t.Fatal(err)
    }

    if screen := shellScreen(t, m); !strings.Contains(screen, "27.11.23 14:35") {
        t.Fatal("incorrect regional directory date", screen)
    }

    colors := map[string]string{"4OS2.EXE": "#ffff55", "4OS2.INI": "#ff55ff"}

    for _, run := range vio.Render(cells, cursor) {
        for name, color := range colors {
            if strings.Contains(strings.ToUpper(run.Text), name) && run.Fore == color {
                delete(colors, name)
            }
        }
    }

    if len(colors) != 0 {
        t.Fatal("missing DIR colors", colors)
    }

    submit("echo works > shell.txz")

    for _, key := range []string{"ArrowUp", "Backspace", "t", "Enter"} {
        press(key)
    }

    for _, path := range []string{`C:\SHELL.TXZ`, `C:\SHELL.TXT`} {
        if data, err := m.Drive.CopyFile(path); err != nil || string(data) != "works\r\n" {
            t.Fatalf("history and redirection %s: %q, %v", path, data, err)
        }
    }

    submit("echo restored")

    if output := shellScreen(t, m); !strings.Contains(output, "echo restored restored") {
        t.Fatal("standard output was not restored", output)
    }

    submit("exit 0")

    if !m.Stopped() || m.ExitCode != normalExit {
        t.Fatal("exit", m.ExitCode)
    }
}

// shellScreen joins visible runs, ignoring the padding at the end of VIO lines.
func shellScreen(t *testing.T, m *Machine) string {
    t.Helper()

    cells, cursor, err := m.TerminalScreen()

    if err != nil {
        t.Fatal(err)
    }

    var text strings.Builder

    for _, run := range vio.Render(cells, cursor) {
        text.WriteString(run.Text)
    }

    return strings.Join(strings.Fields(text.String()), " ")
}
