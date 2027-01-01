package main

import (
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/vio"
    pm "pmanywhere/runtime"
)

// runPromptCommand enters a line through the same VIO interface as the
// desktop and advances idle turns until the guest returns to the prompt.
func runPromptCommand(t *testing.T, p *pm.Machine, line string) string {
    t.Helper()

    const (
        plain   = 0           // No VIO key modifiers.
        noTimer = 0           // No pending VIO timer.
        idle    = 0           // No pending key when resuming a suspended job.
        timeout = time.Minute // A short build must return before the batch deadline.
    )

    for _, ch := range line {
        if err := p.TerminalKey(vio.Key(string(ch), plain)); err != nil {
            t.Fatal(err)
        }
    }

    if err := p.TerminalKey(vio.Key("Enter", plain)); err != nil {
        t.Fatal(err)
    }

    deadline := time.Now().Add(timeout)

    for p.WakeDelay() > noTimer {
        if time.Now().After(deadline) {
            t.Fatal("command did not return", line)
        }

        if err := p.TerminalKey(idle); err != nil {
            t.Fatal(err)
        }
    }

    cells, cursor, err := p.TerminalScreen()

    if err != nil {
        t.Fatal(err)
    }

    var screen strings.Builder

    for _, run := range vio.Render(cells, cursor) {
        screen.WriteString(run.Text)
    }

    return screen.String()
}

// TestBuiltinPrompt uses only files shipped in a native package. The
// command interpreter and the file it creates stay on the guest drive.
func TestBuiltinPrompt(t *testing.T) {
    root := filepath.Join("..", "..")
    prompt, err := builtinPrompt(root, options{}, nil, nil)

    if err != nil {
        t.Fatal(err)
    }

    defer prompt.Drive.Close()
    defer prompt.Close()

    if err := prompt.Run(); err != nil {
        t.Fatal(err)
    }

    runPromptCommand(t, prompt, "echo READY>PROMPT.TXT")

    data, err := prompt.Drive.CopyFile("PROMPT.TXT")

    if err != nil || strings.TrimSpace(string(data)) != "READY" {
        t.Fatalf("PM Cmd file %q: %v", data, err)
    }
}

// TestPromptCompiler runs the project-owned sample using private EMX tools.
// It checks the command file, a second process, redirected output and recovery.
func TestPromptCompiler(t *testing.T) {
    const variable = "PMANYWHERE_TEST_PROMPT"

    dir := os.Getenv(variable)

    if dir == "" || os.Getenv("PMANYWHERE_TEST_INTERPRETER") == "" {
        t.Skip("set " + variable + " and PMANYWHERE_TEST_INTERPRETER to the guest folder and Pascal EXE")
    }

    useNativeTestEngine(t)

    compiler := filepath.Join(dir, "gcc")
    o := options{
        mounts: []string{"D=" + filepath.Join(compiler, "drive")},
        environment: []string{
            "GCC_EXEC_PREFIX=C:/",
            "EMXPATH=C:/",
            "C_INCLUDE_PATH=D:/include",
            "LIBRARY_PATH=D:/lib",
        },
    }
    tools := []string{
        "GCC.EXE=CPP.EXE",
        "GCC.EXE=CC1.EXE",
        "GCC.EXE=AS.EXE",
        "GCC.EXE=LD.EXE",
        "LD.EXE=EMXBIND.EXE",
    }
    files := []string{
        filepath.Join(dir, "lib", "EMX.DLL"),
        "../../examples/text/HELLO.C",
        "../../examples/text/BUILD.CMD",
    }

    for _, file := range []string{"gcc", "cpp", "cc1", "as", "ld", "emxbind", "emxl"} {
        files = append(files, filepath.Join(compiler, "bin", file + ".exe"))
    }

    p, err := preparePrompt(os.Getenv("PMANYWHERE_TEST_INTERPRETER"), o, tools, files)

    if err != nil {
        t.Fatal(err)
    }

    defer p.Close()

    if err := p.Run(); err != nil {
        t.Fatal(err)
    }

    const greeting = "Hello from OS/2!"

    if screen := runPromptCommand(t, p, "build"); !strings.Contains(screen, greeting) {
        t.Fatalf("build did not run the sample\n%s", screen)
    }

    screen := runPromptCommand(t, p, "hello > out.txt")
    data, err := p.Drive.CopyFile("out.txt")

    if err != nil || string(data) != greeting + "\r\n" {
        t.Fatalf("redirected guest output %q, %v\n%s", data, err, screen)
    }

    screen = runPromptCommand(t, p, "gcc -include absent.h hello.c -o invalid.exe")

    if !strings.Contains(screen, "absent.h:") || p.Drive.HasPath("invalid.exe") {
        t.Fatalf("missing helper error or unexpected output\n%s", screen)
    }

    runPromptCommand(t, p, "cls")

    if screen := runPromptCommand(t, p, "hello"); !strings.Contains(screen, greeting) {
        t.Fatalf("cannot resume after an error\n%s", screen)
    }
}

// TestCompletedVIOCommand verifies that -headless prints a VIO program's
// final screen even when it exits before requesting a keyboard event.
func TestCompletedVIOCommand(t *testing.T) {
    executable := os.Getenv("PMANYWHERE_TEST_INTERPRETER")

    if executable == "" {
        t.Skip("set PMANYWHERE_TEST_INTERPRETER to the local Pascal command interpreter")
    }

    useNativeTestEngine(t)

    path := filepath.Join(t.TempDir(), "screen.txt")
    screen, err := os.Create(path)

    if err != nil {
        t.Fatal(err)
    }

    o := options{
        Options: desktop.Options{
            Theme:    "warp4",
            Language: "en",
        },
        path:      executable,
        guestArgs: "/C DIR",
        headless:  true,
        terminal:  true,
    }
    original := os.Stdout

    defer func() {
        os.Stdout = original
    }()

    os.Stdout = screen

    code, err := start(o)
    os.Stdout = original

    if closeErr := screen.Close(); closeErr != nil {
        t.Fatal(closeErr)
    }

    if err != nil || code != launchSuccess {
        t.Fatalf("VIO command returned %d: %v", code, err)
    }

    data, err := os.ReadFile(path)

    if err != nil || strings.Count(string(data), " bytes free") != 1 {
        t.Fatalf("expected one final VIO screen, got %q: %v", data, err)
    }
}

// TestPromptImports rejects duplicate names and grants for absent files
// before the interpreter exposes a command line.
func TestPromptImports(t *testing.T) {
    const sample = "../../examples/text/HELLO.C"

    useNativeTestEngine(t)

    executable := os.Getenv("PMANYWHERE_TEST_INTERPRETER")

    if executable == "" {
        t.Skip("set PMANYWHERE_TEST_INTERPRETER to the local Pascal command interpreter")
    }

    if _, err := preparePrompt(executable, options{}, nil, []string{sample, sample}); err == nil {
        t.Fatal("a duplicate file replaced the original")
    }

    if _, err := preparePrompt(executable, options{}, []string{"CC.EXE=AS.EXE"}, nil); err == nil {
        t.Fatal("unavailable tool received permission")
    }
}
