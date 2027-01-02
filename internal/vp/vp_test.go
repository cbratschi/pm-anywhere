package vp

import (
    "bytes"
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "testing"

    "pmanywhere/internal/vio"
    pm "pmanywhere/runtime"
)

// TestCompilerInputs keeps invalid editor submissions outside the emulator.
func TestCompilerInputs(t *testing.T) {
    for _, src := range []string{"", "a\x00b", strings.Repeat("x", MaxSource + 1)} {
        if _, err := Compile(nil, src); err == nil || !strings.Contains(err.Error(), "source") {
            t.Fatal(err)
        }
    }

    if _, err := unpack([]byte("bad archive")); err == nil {
        t.Fatal("accepted invalid VP package")
    }
}

// testDistribution reads the original installation media and selects the
// local CPU library for native tests in a Windows source checkout.
func testDistribution(t testing.TB) []byte {
    t.Helper()

    if runtime.GOOS == "windows" && os.Getenv("PMANYWHERE_UNICORN") == "" {
        path, err := filepath.Abs("../../release/unicorn.dll")

        if err != nil {
            t.Fatal(err)
        }

        t.Setenv("PMANYWHERE_UNICORN", path)
    }

    archive, err := os.ReadFile("../../web/pascal/vp21b279.zip")

    if err != nil {
        t.Fatal(err)
    }

    return archive
}

// testInstallation builds the compiler kit directly from the shipped distribution.
func testInstallation(t testing.TB) []byte {
    t.Helper()

    archive := testDistribution(t)
    pack, err := Prepare(archive, nil, true)

    if err != nil {
        t.Fatal(err)
    }

    return pack
}

// TestDistributionIdentity rejects a changed installer before starting a guest.
func TestDistributionIdentity(t *testing.T) {
    archive := make([]byte, DistributionSize)

    if _, err := Prepare(archive, nil, true); err == nil {
        t.Fatal("accepted a replacement VP archive")
    }
}

// TestLocalVPC verifies diagnostics and boots each freshly linked program.
func TestLocalVPC(t *testing.T) {
    var units builtUnits

    archive := testDistribution(t)
    pack, err := PrepareWithProgress(archive, nil, true, units.record)

    if err != nil || !IncludesIDE(pack) {
        t.Fatalf("prepare compiler and IDE: %v", err)
    }

    if usable, ide := CacheStatus(pack, false); !usable || !ide {
        t.Fatal("compiler preparation did not retain the bundled VP recipe")
    }

    units.check(t)

    bad, err := Compile(pack, "program Broken;\nbegin BadName end.")

    if err != nil ||
        bad.Code == 0 ||
        len(bad.EXE) > 0 ||
        !strings.Contains(bad.Output, "MAIN.PAS(2): Error") ||
        !strings.Contains(bad.Output, "BadName") {
        t.Fatal(err, bad.Output)
    }

    for _, name := range []string{"CONSOLE", "HELLO", "COAST", "LIFE", "UTF8"} {
        t.Run(name, func(t *testing.T) {
            source, err := os.ReadFile("../../web/demos/pascal/" + name + ".PAS")

            if err != nil {
                t.Fatal(err)
            }

            r, err := Compile(pack, string(source))

            if err != nil || r.Code != 0 {
                t.Fatal(err, r.Output)
            }

            m, err := pm.New(name + ".EXE", r.EXE, "")

            if err != nil {
                t.Fatal(err)
            }

            defer m.Close()

            if err := m.Run(); err != nil {
                t.Fatal(err)
            }

            if len(m.Documents()) != 0 {
                t.Fatal("compiler inputs leaked into the program drive")
            }

            if name == "CONSOLE" {
                if m.Console() != "Hello World!\n" || m.ExitCode != 0 {
                    t.Fatal(m.Console(), m.ExitCode)
                }

                return
            }

            if err := m.Resize(500, 320); err != nil {
                t.Fatal(err)
            }

            before := m.Canvas()

            if before == nil || len(before.Runs) == 0 || before.Width != 500 || before.Height != 320 {
                t.Fatal("missing resized PM client")
            }

            if err := m.Click(120, 120); err != nil {
                t.Fatal(err)
            }

            after := m.Canvas()

            switch name {
                case "UTF8":
                    const (
                        swiss    = "Zürich  ·  Genève"
                        euro     = "Preis  € 12.50"
                        tokyo    = "Tokyo  東京"
                        hexTokyo = "54 6F 6B 79 6F 20 20 E6 9D B1 E4 BA AC"
                        rows     = 5 // Heading, three results and the click hint.
                    )

                    if len(before.Runs) < rows || len(after.Runs) < rows ||
                        before.Runs[1].Text != swiss || before.Runs[2].Text != euro || before.Runs[3].Text != tokyo ||
                        after.Runs[3].Text != hexTokyo {
                        t.Fatal(before.Runs, after.Runs)
                    }

                case "HELLO":
                    if after.Runs[0].Text != "Hallo Welt!" || !strings.Contains(after.Runs[1].Text, "für") {
                        t.Fatal(after.Runs)
                    }

                case "COAST":
                    if len(after.Marks) < 150 || after.Marks[120].X == before.Marks[120].X {
                        t.Fatal("sun did not move")
                    }

                case "LIFE":
                    count := func(v *pm.ClientView) int {
                        n := 0

                        for _, mark := range v.Marks {
                            if mark.RGB == 0x8af6a5 {
                                n++
                            }
                        }

                        return n
                    }

                    if count(before) != 15 || count(after) != 16 {
                        t.Fatal("cell edit", count(before), count(after))
                    }

                    if err := m.Click(20, 310); err != nil || count(m.Canvas()) == 16 {
                        t.Fatal("advance", err)
                    }

                    if err := m.Click(450, 310); err != nil || count(m.Canvas()) != 15 {
                        t.Fatal("reset", err)
                    }
            }

            if err := m.Quit(); err != nil || m.ExitCode != 0 {
                t.Fatal(err, m.ExitCode)
            }
        })
    }
}

// TestOriginalIDE edits MAIN.PAS in the guest and lets the IDE dispatch
// F9 to the original compiler via DosExecPgm and the sandboxed pipe.
// It also checks mouse menus, arrow keys, build progress and Ctrl+F9 launch.
func TestOriginalIDE(t *testing.T) {
    pack := testInstallation(t)

    m, err := OpenIDE(pack, "program Hello;\nbegin WriteLn('Hello World!'); end.\n")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    screen := func() string {
        cells, _, err := m.TerminalScreen()

        if err != nil {
            t.Fatal(err)
        }

        var s strings.Builder

        for i := 0; i < len(cells); i += 2 {
            s.WriteByte(cells[i])
        }

        return s.String()
    }

    press := func(k int) {
        if err := m.TerminalKey(k); err != nil {
            t.Fatal(err)
        }
    }

    if !strings.Contains(screen(), "MAIN.PAS") {
        t.Fatal(screen())
    }

    for _, buttons := range []int{1, 0} {
        if err := m.TerminalMouse(8, 0, buttons); err != nil {
            t.Fatal(err)
        }
    }

    if !strings.Contains(screen(), "Undo previous editor operation") {
        t.Fatal(screen())
    }

    press(0x4d00)
    press(0x5000)

    if !strings.Contains(screen(), "Search for text and replace") {
        t.Fatal(screen())
    }

    press(0x011b)
    press(0x4400)
    press(0x2e63)

    if !strings.Contains(screen(), "Target platform") {
        t.Fatal(screen())
    }

    press(0x011b)
    press(0x011b)
    press(0x3920)
    press(0x3c00)

    src, err := m.Drive.CopyFile("MAIN.PAS")

    if err != nil || !strings.HasPrefix(string(src), " program") {
        t.Fatal(string(src), err)
    }

    compiling := false

    m.TerminalRefresh = func() {
        compiling = strings.Contains(screen(), "Compiling...")
    }

    for range 2 {
        compiling = false

        press(0x4300)
        waitForIDE(t, m, func() bool {
            return compiling && strings.Contains(screen(), "Success.")
        })

        if !compiling {
            t.Fatal("missing VPC progress screen")
        }

        if !strings.Contains(screen(), "Success.") {
            t.Fatal(screen())
        }
    }

    exe, err := m.Drive.CopyFile("MAIN.EXE")

    if err != nil {
        t.Fatal(err)
    }

    var launched []byte

    for range 2 {
        press(vio.Key("F9", 4))

        launched = waitForIDELaunch(t, m)

        if !bytes.Equal(launched, exe) || m.TakeTerminalLaunch() != nil {
            t.Fatal("Ctrl+F9 did not launch the current MAIN.EXE exactly once")
        }

        text := screen()

        if strings.Contains(text, "Error") ||
            strings.Contains(text, "Loading program") {
            t.Fatal(text)
        }

        //a failed debugger handshake can leave a stale screen after VP2 exits
        press(0x4400)

        if !strings.Contains(screen(), "Compile, Make and Build") {
            t.Fatal(screen())
        }

        press(0x011b)
    }

    h, err := pm.New("MAIN.EXE", launched, "")

    if err != nil {
        t.Fatal(err)
    }

    defer h.Close()

    if err := h.Run(); err != nil || h.Console() != "Hello World!\n" {
        t.Fatal(err, h.Console())
    }
}
