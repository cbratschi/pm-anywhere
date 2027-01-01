package vp

import (
    "bytes"
    "os"
    "strings"
    "testing"

    "pmanywhere/internal/drivequota"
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

// compilePrompt builds PM Cmd with the OS/2 compiler from the bundled kit.
func compilePrompt(t *testing.T) []byte {
    t.Helper()

    const success = 0 // Normal compiler exit status.

    source, err := os.ReadFile("../../examples/pascal/PMCMD.PAS")

    if err != nil {
        t.Fatal(err)
    }

    result, err := Compile(testInstallation(t), string(source))

    if err != nil || result.Code != success {
        t.Fatal(err, result.Output)
    }

    return result.EXE
}

// TestCommandProcessor compares the boot image with the one produced by
// the ordinary IDE kit. Supply only the verified VP installation archive.
func TestCommandProcessor(t *testing.T) {
    if _, err := CommandProcessor(nil); err == nil {
        t.Fatal("accepted missing compiler media")
    }

    expected := compilePrompt(t)
    image, err := CommandProcessor(testDistribution(t))

    if err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(image, expected) {
        t.Fatal("standalone compilation changed the PM Cmd executable")
    }
}

// TestPascalPrompt builds the OS/2 interpreter from source and exercises
// keyboard input, VIO, file handles, drive selection and batch processing.
func TestPascalPrompt(t *testing.T) {
    const success = 0 // PM Cmd normal exit code.

    image := compilePrompt(t)
    m, err := pm.New("PMCMD.EXE", image, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.EnableWindowedTerminal(); err != nil {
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

    if m.Title() != "PM Cmd" || !strings.HasPrefix(ideText(t, m), "PM Cmd 1.0") {
        t.Fatal("command prompt caption or welcome line", m.Title(), ideText(t, m))
    }

    checkPromptConditions(t, image)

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
    checkPromptListing(t, m)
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
    checkPromptLongName(t, m)
    enterCommand(t, m, "exit")

    if !m.Stopped() || m.ExitCode != success {
        t.Fatal("interpreter did not exit cleanly", m.ExitCode)
    }
}

// checkPromptConditions runs separate noninteractive shells with the
// original OS/2 command tail. A skipped branch must not truncate a file.
func checkPromptConditions(t *testing.T, image []byte) {
    t.Helper()

    const (
        source  = "settings file.sample"
        target  = "settings.ini"
        sample  = "from template"
        edited  = "user settings"
        success = 0 // A completed or skipped condition exits normally.
    )

    drive, err := pm.NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    for name, data := range map[string][]byte{
        "CMD.EXE": image,
        source:    []byte(sample),
    } {
        if _, err := drive.Put(name, data); err != nil {
            t.Fatal(err)
        }
    }

    run := func(line string) {
        t.Helper()

        shell, err := drive.StartProgram("cmd", "/C " + line)

        if err != nil {
            t.Fatal(err)
        }

        defer shell.Close()

        if err := shell.EnableTerminal(); err != nil {
            t.Fatal(err)
        }

        if err := shell.RunBatch(); err != nil || !shell.Stopped() || shell.ExitCode != success {
            t.Fatalf("%s returned %d: %v", line, shell.ExitCode, err)
        }
    }

    const copyIfMissing = `if not exist settings.ini copy "settings file.sample" settings.ini`

    run(copyIfMissing)

    if data, err := drive.CopyFile(target); err != nil || string(data) != sample {
        t.Fatal("initial copy", string(data), err)
    }

    if _, err := drive.Put(target, []byte(edited)); err != nil {
        t.Fatal(err)
    }

    run(copyIfMissing)
    run("if exist missing.txt echo skipped > settings.ini")

    if data, err := drive.CopyFile(target); err != nil || string(data) != edited {
        t.Fatal("a skipped command replaced the user's file", string(data), err)
    }

    run("if exist *.ini del settings.ini")

    if drive.HasPath(target) {
        t.Fatal("wildcard condition did not execute the command")
    }
}

// checkPromptListing verifies the US OS/2 command layout in redirected
// output so a host text renderer cannot mask missing spaces or line ends.
func checkPromptListing(t *testing.T, m *pm.Machine) {
    t.Helper()

    enterCommand(t, m, "ver > version.txt")
    enterCommand(t, m, "dir work > listing.txt")

    version, err := m.Drive.CopyFile("C:\\VERSION.TXT")

    if err != nil || string(version) != "\r\nThe Operating System/2 Version is 4.50\r\n\r\n" {
        t.Fatalf("VER %q: %v", version, err)
    }

    data, err := m.Drive.CopyFile("C:\\LISTING.TXT")
    listing := string(data)

    if err != nil ||
        !strings.HasPrefix(listing, "\r\n The volume label in drive C is PMANYWRE.\r\n The Volume Serial Number is ") ||
        !strings.Contains(listing, ".\r\n Directory of C:\\WORK\r\n\r\n") ||
        !strings.Contains(listing, "     <DIR>           0  ..\r\n") ||
        !strings.Contains(listing, "        18           0  THIRD.TXT\r\n") ||
        !strings.Contains(listing, "        3 file(s)         18 bytes used\r\n") ||
        !strings.HasSuffix(listing, " bytes free\r\n\r\n") {
        t.Fatalf("DIR %q: %v", listing, err)
    }
}

// checkPromptLongName checks the longest portable root name. DIR must
// preserve the entire length-prefixed name after the FILEFINDBUF4L fields.
func checkPromptLongName(t *testing.T, m *pm.Machine) {
    t.Helper()

    const suffix = ".DAT"

    name := strings.Repeat("A", drivequota.RelativePathUnits - len(suffix)) + suffix

    if _, err := m.Drive.Put(name, nil); err != nil {
        t.Fatal(err)
    }

    enterCommand(t, m, "dir *.dat > names.txt")

    data, err := m.Drive.CopyFile("NAMES.TXT")

    if err != nil || !strings.Contains(string(data), "  " + name + "\r\n") {
        t.Fatalf("DIR lost a long name %q: %v", data, err)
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
