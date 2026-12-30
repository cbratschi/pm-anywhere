package main

import (
    "bytes"
    "io"
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "testing"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// useNativeTestEngine selects the checkout DLL for a Windows test process.
// Respect an explicit library selection on every platform.
func useNativeTestEngine(t *testing.T) {
    t.Helper()

    if runtime.GOOS == "windows" && os.Getenv("PMANYWHERE_UNICORN") == "" {
        path, err := filepath.Abs("../../release/unicorn.dll")

        if err != nil {
            t.Fatal(err)
        }

        t.Setenv("PMANYWHERE_UNICORN", path)
    }
}

// TestConsolePrompts checks the original PMM2NS keyboard prompts without
// attaching a physical keyboard. A failed read must leave the prompt active.
func TestConsolePrompts(t *testing.T) {
    const archive = "../../apps/pmm2ns.zip"

    if _, err := os.Stat(archive); os.IsNotExist(err) {
        t.Skip("optional PMM2NS fixture is unavailable")
    }

    useNativeTestEngine(t)

    name, data, err := program.Read(archive, "")

    if err != nil {
        t.Fatal(err)
    }

    m, err := pm.New(name, data, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    for _, file := range []string{"ONE.MSG", "TWO.MSG"} {
        if _, err := m.Drive.Put(file, []byte("Subject: Test\r\n\r\nBody\r\n")); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Run(); err != nil || !m.ConsoleWaiting() {
        t.Fatal("no input prompt", err)
    }

    if _, err := answerPrompts(m, strings.NewReader(""), io.Discard); err == nil ||
        m.ConsoleKey('☃') == nil || !m.ConsoleWaiting() {
        t.Fatal("EOF or an unencodable character consumed the read")
    }

    var output bytes.Buffer

    input := strings.NewReader("C:\\*.MSG\r\nC:\\INBOX\n")
    printed, err := answerPrompts(m, input, &output)

    if err != nil || m.ExitCode != 0 || m.ConsoleWaiting() || m.ConsoleKey('X') == nil {
        t.Fatal("failed to finish console input", err, m.ExitCode)
    }

    transcript := output.String() + m.Console()[printed:]

    if transcript != m.Console() || !strings.Contains(transcript, "Source: C:\\*.MSG") ||
        !strings.Contains(transcript, "Dest:") || !strings.Contains(transcript, "2/2 converted") {
        t.Fatal("unexpected prompt output", transcript)
    }

    mail, err := m.Drive.CopyFile("C:\\INBOX")

    if err != nil || bytes.Count(mail, []byte("Subject: Test")) != 2 {
        t.Fatal("expected a mailbox with both messages", err)
    }
}
