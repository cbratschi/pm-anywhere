package vp

import (
    "os"
    "strings"
    "testing"

    "pmanywhere/internal/vio"
    pm "pmanywhere/runtime"
)

// promptModifiers sends plain keyboard events without Shift, Ctrl or Alt.
const promptModifiers = 0

// enterCommand submits an OS/2 command through KbdCharIn, including the
// same scan codes for editing and recall as the native terminal.
func enterCommand(t *testing.T, m *pm.Machine, line string) {
    t.Helper()

    for _, ch := range line {
        if err := m.TerminalKey(vio.Key(string(ch), promptModifiers)); err != nil {
            t.Fatal(line, err)
        }
    }

    if err := m.TerminalKey(vio.Key("Enter", promptModifiers)); err != nil {
        t.Fatal(line, err)
    }
}

// TestPascalPrompt builds the OS/2 interpreter from source and exercises
// keyboard input, VIO, file handles, drive selection and batch processing.
func TestPascalPrompt(t *testing.T) {
    const success = 0 // Virtual Pascal and PMCmd normal exit code.

    source, err := os.ReadFile("../../examples/pascal/PMCMD.PAS")

    if err != nil {
        t.Fatal(err)
    }

    result, err := Compile(testInstallation(t), string(source))

    if err != nil || result.Code != success {
        t.Fatal(err, result.Output)
    }

    m, err := pm.New("PMCMD.EXE", result.EXE, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.EnableTerminal(); err != nil {
        t.Fatal(err)
    }

    if err := m.EnableCommandSession(); err != nil {
        t.Fatal(err)
    }

    if err := m.Drive.Mount("D", map[string][]byte{"a.txt": []byte("original")}); err != nil {
        t.Fatal(err)
    }

    const batch = "@echo off\r\nset msg=from batch\r\necho %msg% > ran.txt\r\n"

    if _, err := m.Drive.Put("test.cmd", []byte(batch)); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    for _, line := range []string{
        "md work", "cd work", "set msg=kept", "cmd /c test",
        "echo %msg% >> ran.txt", "ren ran.txt third.txt", "dir *.txt",
        "D:", "echo no > a.txt", "C:", "type third.txt",
    } {
        enterCommand(t, m, line)
    }

    screen := ideText(t, m)
    data, err := m.Drive.CopyFile("C:\\WORK\\THIRD.TXT")

    if err != nil || string(data) != "from batch\r\nkept\r\n" ||
        !strings.Contains(screen, "THIRD.TXT") || !strings.Contains(screen, "[C:\\WORK]") {
        t.Fatalf("command file %q, %v\n%s", data, err, screen)
    }

    if data, err := m.Drive.CopyVolumeFile("D:\\A.TXT"); err != nil || string(data) != "original" {
        t.Fatal("read-only snapshot changed", err)
    }

    enterCommand(t, m, "cd ..")
    enterCommand(t, m, "echo edited > history.txx")

    for _, key := range []string{"ArrowUp", "Home", "End", "Backspace", "t", "Enter"} {
        if err := m.TerminalKey(vio.Key(key, promptModifiers)); err != nil {
            t.Fatal(err)
        }
    }

    if data, err := m.Drive.CopyFile("C:\\HISTORY.TXT"); err != nil || string(data) != "edited\r\n" {
        t.Fatal("parent directory or history", err, ideText(t, m))
    }

    checkPromptHistory(t, m)
    enterCommand(t, m, "exit")

    if !m.Stopped() || m.ExitCode != success {
        t.Fatal("interpreter did not exit cleanly", m.ExitCode)
    }
}

// checkPromptHistory checks prefix search, exact duplicate suppression
// and restoration of the unfinished draft through the guest keyboard API.
func checkPromptHistory(t *testing.T, m *pm.Machine) {
    t.Helper()

    for _, line := range []string{"echo first", "echo second", "echo second", "ver"} {
        enterCommand(t, m, line)
    }

    for _, key := range []string{"E", "c", "ArrowUp", "ArrowUp"} {
        if err := m.TerminalKey(vio.Key(key, promptModifiers)); err != nil {
            t.Fatal(err)
        }
    }

    if screen := strings.TrimRight(ideText(t, m), " "); !strings.HasSuffix(screen, "[C:\\] echo first") {
        t.Fatal("prefix history", screen)
    }

    for _, key := range []string{"ArrowDown", "ArrowDown", "h", "o", " ", "o", "k", "Enter"} {
        if err := m.TerminalKey(vio.Key(key, promptModifiers)); err != nil {
            t.Fatal(err)
        }
    }

    if screen := ideText(t, m); !strings.Contains(screen, "[C:\\] Echo ok") {
        t.Fatal("draft restoration", screen)
    }
}
