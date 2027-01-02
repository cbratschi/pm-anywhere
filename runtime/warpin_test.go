package pm

import (
    "bytes"
    "crypto/sha256"
    "fmt"
    "os"
    "strings"
    "testing"
    "time"

    "pmanywhere/internal/vio"
)

// checkedInstallerFile reads a private test file and verifies its SHA-256
// before any installer or interpreter code is loaded into a guest.
func checkedInstallerFile(t *testing.T, dir, name, hash string) []byte {
    t.Helper()

    data := privateGuestFile(t, dir, name)

    if fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
        t.Fatalf("unexpected %s fixture", name)
    }

    return data
}

// installerTools prepares WIC 1.0.26 and the project-built PM Cmd shell
// for installation on a disposable drive.
func installerTools(t *testing.T, dir string) map[string][]byte {
    t.Helper()

    files := map[string][]byte{
        "C:\\CMD.EXE": privateGuestFile(t, dir, "CMD.EXE"),
    }

    for name, hash := range map[string]string{
        "WIC.EXE":    "8885b4edca2804b6316aaa51c52c07b7fd6168f44fd338a897de47b775c6a426",
        "WPIRTL.DLL": "2824232892b1e7096cdd160c15dd7850b2a7e0532e3a64427f9f598d16c29764",
        "WARPIN.HLP": "c87e594a05d37d5fd24317bb93c8bdefb392244418b439bda3ce4ec120c87414",
        "WARPIN.TMF": "7634bed02b5b19e0c8d99c76b3d3f7c1befec0ac1ee2c7e94e775d21bffebf5d",
    } {
        files["C:\\WIC\\" + name] = checkedInstallerFile(t, dir, name, hash)
    }

    return files
}

// shellInstallPath is the expected guest destination. shellPackage and
// shellPackageHash identify the private, unmodified WPI used for both
// command-line and graphical installations.
const (
    shellInstallPath = "C:\\TOOLS\\4OS2\\"
    shellPackage     = "4os2_5.00.0.wpi"
    shellPackageHash = "5acb2ae5d456ae0f0cf5f680581493224d90094ccba4dac83d4daa1cd6599fc4"
)

// TestWarpINInstallation runs the original WIC 1.0.26 and 4OS/2 5.00.0
// on a disposable guest drive. No WPI parsing or installer actions take
// place on the host. The private directory also needs PM Cmd as CMD.EXE.
func TestWarpINInstallation(t *testing.T) {
    dir := os.Getenv("PMANYWHERE_TEST_WARPIN")

    if dir == "" {
        t.Skip("set PMANYWHERE_TEST_WARPIN to the private WIC, WPI and PM Cmd fixtures")
    }

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    const config = "REM WarpIN test\r\nSET PATH=C:\\;C:\\WIC;\r\nLIBPATH=C:\\WIC;\r\n"

    files := installerTools(t, dir)
    files["C:\\CONFIG.SYS"] = []byte(config)
    files["C:\\4OS2.WPI"] = checkedInstallerFile(t, dir, shellPackage, shellPackageHash)

    for name, data := range files {
        if _, err := drive.Put(name, data); err != nil {
            t.Fatal(err)
        }
    }

    const install = "-i C:\\INSTALL.XCD"

    runInstaller(t, drive, "C:\\4OS2.WPI -g C:\\INSTALL.XCD")

    //WIC returns zero even when package commands fail
    //without a guest interpreter it must show the system error instead of faulting
    t.Run("no command interpreter", func(t *testing.T) {
        empty, err := NewSystemDrive()

        if err != nil {
            t.Fatal(err)
        }

        defer empty.Close()

        for name, data := range drive.files {
            if name != "C:\\CMD.EXE" {
                if _, err := empty.Put(name, data); err != nil {
                    t.Fatal(err)
                }
            }
        }

        screen := runInstaller(t, empty, install)

        if !strings.Contains(screen, "SYS0002:") || empty.HasPath(shellInstallPath + "4START.CMD") {
            t.Fatal("failed package command did not produce the expected diagnostic", screen)
        }
    })

    runInstaller(t, drive, install)
    runInstaller(t, drive, "C:\\4OS2.WPI -q")
    runInstaller(t, drive, "-L")
    runInstaller(t, drive, "-?")

    verifyShellInstallation(t, drive, config)
}

// verifyShellInstallation checks extracted binaries, command actions, the
// boot configuration and the installed interpreter after a snapshot restore.
func verifyShellInstallation(t *testing.T, drive *Drive, config string) {
    t.Helper()

    const (
        shellHash = "a1e3aa5c821fbc73b3ad6f064d607bd8cb0a441c8c3d9ed9025687d4d915387a"
        dllHash   = "5d40ba3b505ee06a6c7b477803824e7f140fff1961d1f1c5fc109fcdda505bfd"
    )

    for name, hash := range map[string]string{"4OS2.EXE": shellHash, "JPOS2DLL.DLL": dllHash} {
        if fmt.Sprintf("%x", sha256.Sum256(drive.files[shellInstallPath + name])) != hash {
            t.Fatalf("installed %s differs from the original", name)
        }
    }

    for _, name := range []string{"4OS2.INI", "4START.CMD"} {
        data := drive.files[shellInstallPath + name]

        if len(data) == 0 || !bytes.Equal(data, drive.files[shellInstallPath + name + ".SAMPLE"]) {
            t.Fatalf("the command interpreter did not copy %s", name)
        }
    }

    if string(drive.files["C:\\CONFIG.001"]) != config ||
        !bytes.Contains(drive.files["C:\\CONFIG.SYS"], []byte("SET BOOKSHELF=C:\\TOOLS\\4OS2;")) {
        t.Fatal("missing backup or guest CONFIG.SYS updates")
    }

    snapshot, err := drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    fresh := NewDrive()

    defer fresh.Close()

    if err := fresh.RestoreWorkspace(snapshot); err != nil {
        t.Fatal(err)
    }

    checkInstalledShell(t, fresh)
    checkShellShortcut(t, fresh)
}

// runInstaller starts a separate, offline guest process for each WIC
// command and returns its final screen. Idle turns let the VIO adapter
// resume long decompression jobs.
func runInstaller(t *testing.T, drive *Drive, args string) string {
    t.Helper()

    const (
        turns   = 300 // Bound idle resumes even if a guest waits for input.
        success = 0   // WarpIN command completed.
    )

    m, err := drive.StartProgram("wic", args)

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

    for range turns {
        if err := m.TerminalKey(noQueuedKey); err != nil {
            t.Fatalf("wic %s: %v", args, err)
        }

        if m.Stopped() {
            break
        }

        //follow the VIO timer instead of consuming the turn budget during DosSleep
        time.Sleep(time.Duration(m.TerminalWakeDelay()) * time.Millisecond)
    }

    if !m.Stopped() || m.ExitCode != success || m.network.transport != nil || m.command.related != 0 {
        t.Fatalf("wic %s stopped=%t exit=%d, last API %s", args, m.Stopped(), m.ExitCode, m.LastAPI)
    }

    t.Logf("wic %s completed in %d API calls", args, m.Calls)

    return shellScreen(t, m)
}

// checkInstalledShell verifies a clean boot, persistent WPS registrations,
// dynamic DLL loading and guest keyboard, file and exit operations.
func checkInstalledShell(t *testing.T, drive *Drive) {
    t.Helper()

    const (
        modifiers    = 0 // Plain VIO keys.
        success      = 0 // Explicit EXIT status.
        libraryCount = 1 // The shell loads JPOS2DLL on demand.
    )

    m, err := drive.StartProgram("4os2", "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if m.Name != shellInstallPath + "4OS2.EXE" || len(m.Image.libraries) != 0 {
        t.Fatal("unexpected executable path or premature DLL initialization", m.Name)
    }

    for _, id := range []string{
        "<WP_4OS2FOLDER>", "<WP_4OS2WIN>", "<WP_4OS2FS>",
        "<SHADOW_4OS2WIN>", "<SHADOW_4OS2FS>", "<WP_4OS2MANUAL>",
    } {
        if m.queryObject(id) == nullHandle {
            t.Fatal("missing WPS registration", id)
        }
    }

    if err := m.EnableWindowedTerminal(); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    screen := shellScreen(t, m)

    if !strings.Contains(screen, "4OS2 5.00.0") || strings.Contains(screen, "Warning:") ||
        len(m.Image.libraries) != libraryCount || m.Image.libraries[0].name != shellInstallPath + "JPOS2DLL.DLL" {
        t.Fatal("installed shell failed to initialize", screen)
    }

    press := func(key string) {
        t.Helper()

        if err := m.TerminalKey(vio.Key(key, modifiers)); err != nil {
            t.Fatal(key, err)
        }
    }

    if strings.Contains(screen, "[E/A/S]") {
        //skip editing the original 4START.CMD sample
        press("s")
    }

    for _, line := range []string{"ver", "dir c:\\tools\\4os2\\*.exe", "echo verified > c:\\check.txt", "exit 0"} {
        for _, key := range line {
            press(string(key))
        }

        press("Enter")

        if strings.HasPrefix(line, "dir ") && !strings.Contains(shellScreen(t, m), "KEYSTACK.EXE") {
            t.Fatal("installed program listing", shellScreen(t, m))
        }
    }

    if !m.Stopped() || m.ExitCode != success || string(drive.files["C:\\CHECK.TXT"]) != "verified\r\n" {
        t.Fatal("shell output or exit status", m.ExitCode)
    }
}

// checkShellShortcut launches the exact WPProgram generated by the package.
// The two shadow objects in Command Prompts must not duplicate the entries.
func checkShellShortcut(t *testing.T, drive *Drive) {
    t.Helper()

    const (
        window        = "4OS/2 (Window)"
        shellPrograms = 2 // Windowed and full-screen program objects.
    )

    rows, err := drive.WorkplacePrograms("")

    if err != nil {
        t.Fatal(err)
    }

    var key string

    count := 0

    for _, item := range rows {
        if item.Executable == shellInstallPath + "4OS2.EXE" {
            count++
        }

        if item.Title == window {
            key = item.Key
        }
    }

    if key == "" || count != shellPrograms {
        t.Fatalf("missing or duplicate shell programs: %+v", rows)
    }

    m, row, err := drive.StartWorkplaceProgram(key, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if !row.Terminal || row.Arguments != "" || row.Directory != "C:\\" ||
        m.Name != shellInstallPath + "4OS2.EXE" || m.command != nil || m.network.transport != nil {
        t.Fatalf("unsafe or incorrect installed target: %+v", row)
    }

    if err := m.EnableWindowedTerminal(); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if text := shellScreen(t, m); !strings.Contains(text, "4OS2 5.00.0") {
        t.Fatal("no prompt from installed object", text)
    }
}
