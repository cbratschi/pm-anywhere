package pm

import (
    "crypto/sha256"
    "fmt"
    "os"
    "slices"
    "strings"
    "testing"
    "time"

    "pmanywhere/program"
)

// desktopTool identifies one optional original binary and the interaction
// that must succeed on a disposable drive before the user closes it.
type desktopTool struct {
    source, member, digest, arguments string
    exercise                          func(*testing.T, *Machine)
}

// TestDesktopTools opens real documents or OS/2 profiles. A successful
// import audit or a painted splash alone cannot pass this test.
func TestDesktopTools(t *testing.T) {
    dir := os.Getenv("PMANYWHERE_TEST_DESKTOP_TOOLS")

    if dir == "" {
        t.Skip("set PMANYWHERE_TEST_DESKTOP_TOOLS to the private OS/2 tool fixtures")
    }

    cases := []desktopTool{{
        source:   "pmhexed.zip",
        member:   "HEXEDIT.EXE",
        digest:   "6250dc982a82687c4842c1a52522daa36563f2a4c4ac8c1689bafe20e198d73e",
        exercise: checkHexDocument,
    }, {
        source:   "hexedit2.zip",
        member:   "HEXEDIT2.EXE",
        digest:   "12e29df83805520445e9486660b163afb07de17a734e4ce8586911567008fbd7",
        exercise: checkHexDocument,
    }, {
        source:    "fm2-3_02.zip",
        member:    "fm3.exe",
        digest:    "3019344eda9f98db5f6d47568d78540a6ac81869e5d316b9d730fdcf710c37bb",
        arguments: "C:\\FM3",
        exercise:  checkDirectoryWindow,
    }, {
        source:    "INIEDIT.EXE",
        digest:    "6617276c57c0a1d28530f46d6b0d71b47ef766f69d95998dc5edaf7f0f31cc5d",
        arguments: "C:\\OS2\\OS2.INI",
        exercise:  checkProfileWindows,
    }}

    for _, tool := range cases {
        t.Run(tool.source, func(t *testing.T) {
            m := tool.start(t, dir)

            tool.exercise(t, m)
            closeDesktopTool(t, m)

            if !m.Stopped() || m.ExitCode != rcOK {
                t.Fatalf("Close left %v running or returned %d at %s", m.Frames(), m.ExitCode, m.LastAPI)
            }
        })
    }
}

// start loads the original package layout with one synthetic document.
// No host drive, network transport or saved profile is attached.
func (tool desktopTool) start(t *testing.T, dir string) *Machine {
    t.Helper()
    useTestEngine(t)

    packed := privateGuestFile(t, dir, tool.source)

    if fmt.Sprintf("%x", sha256.Sum256(packed)) != tool.digest {
        t.Fatal("unexpected desktop tool version")
    }

    name, data, err := program.Decode(tool.source, packed, tool.member)

    if err != nil {
        t.Fatal(err)
    }

    const document = "DEMO.BIN"

    var inputs program.Companions

    if tool.member == "" {
        inputs.Libraries = reginaLibraries(t, privateREXXDirectory(t))
    } else {
        inputs, err = program.ArchiveFolder(packed, tool.member)

        if err != nil {
            t.Fatal(err)
        }

        if tool.arguments == "" {
            tool.arguments = inputs.DocumentArgument(document)
        }
    }

    m, err := NewWithDirectory(name, data, tool.arguments, inputs.Libraries, inputs.Directory)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Drive.Close)
    t.Cleanup(m.Close)

    if m.network.transport != nil {
        t.Fatal("desktop fixture must stay offline")
    }

    if err := inputs.ApplyMetadata(m.Drive); err != nil {
        t.Fatal(err)
    }

    if tool.member != "" {
        const sample = "\x00\x01PM Anywhere\x10\xfe\xff0123456789ABCDEF\r\n"

        if _, err := m.Drive.Put(document, []byte(sample)); err != nil {
            t.Fatal(err)
        }
    }

    return startInstaller(t, m)
}

// closeDesktopTool requests an ordinary PM close and pumps the original
// guest's teardown threads until the next idle frame or process exit.
func closeDesktopTool(t *testing.T, m *Machine) {
    t.Helper()

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    const budget = 5 * time.Second // Allow the original worker and exit list to finish in WASM.

    until := time.Now().Add(budget)

    for !m.Stopped() && (m.Busy() || m.BackgroundReady() || m.WakeDelay() == nextTurn) {
        if time.Now().After(until) {
            t.Fatalf("Close did not complete at %s", m.LastAPI)
        }

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }
}

// checkHexDocument verifies that both hex editors actually painted the
// imported bytes after any initial registration dialog.
func checkHexDocument(t *testing.T, m *Machine) {
    t.Helper()

    if m.Modal() {
        installerButton(t, m, "OK")
    }

    installerScreen(t, m, "00 01 50 4D")

    if !strings.Contains(m.Title(), "DEMO.BIN") {
        t.Fatalf("unexpected open document %q", m.Title())
    }
}

// checkDirectoryWindow verifies both containers and a round trip through
// the file manager's original directory chooser.
func checkDirectoryWindow(t *testing.T, m *Machine) {
    t.Helper()

    const (
        openDirectory = 1019 // FM/2 3.02 directory chooser command.
        width         = 1144 // Logical client area of a 1728-point display at 150%.
        height        = 636
    )

    installerScreen(t, m, "Drive Tree")

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    installerScreen(t, m, "DEMO.BIN")

    if err := m.Command(openDirectory); err != nil {
        t.Fatal(err)
    }

    installerButton(t, m, "Okay")
    installerScreen(t, m, "DEMO.BIN")
}

// checkProfileList verifies the guest frame hosts the dialog in its client.
// Detached copies leave a blank main window behind after a selection.
func checkProfileList(t *testing.T, m *Machine, field int) {
    t.Helper()

    dialog := m.windowParent(field)

    if m.templateWindow || dialog == nullHandle || m.windowParent(dialog) != m.clientHWND ||
        m.windowParent(m.frameHWND) != hwndDesktop || m.sizes[dialog] != m.sizes[m.clientHWND] {
        t.Fatalf("profile list %#x outside its frame: %v", field, m.Frames())
    }
}

// checkProfileWindows opens a section and closes the guest's Keys frame.
// Both frames must embed their controls, leaving Applications usable again.
func checkProfileWindows(t *testing.T, m *Machine) {
    t.Helper()

    const (
        path    = "C:\\OS2\\OS2.INI"
        section = "PM_ControlPanel"
        key     = "Beep"
    )

    view := installerScreen(t, m, path)
    original := m.FrameHandle()

    for _, field := range view.Fields {
        row := slices.Index(field.Choices, section)

        if row < 0 {
            continue
        }

        checkProfileList(t, m, field.Handle)

        if err := m.SelectListRow(field.Handle, row, noVirtualKey, noModifiers); err != nil {
            t.Fatal(err)
        }

        if err := m.SelectListRow(field.Handle, row, vkNewline, noModifiers); err != nil {
            t.Fatal(err)
        }

        keys := installerScreen(t, m, section)
        found := false

        for _, list := range keys.Fields {
            if slices.Contains(list.Choices, key) {
                checkProfileList(t, m, list.Handle)

                found = true
            }
        }

        if !found || m.FrameHandle() == original {
            t.Fatal("selected section did not open its keys")
        }

        closeDesktopTool(t, m)
        installerScreen(t, m, path)

        if m.FrameHandle() != original {
            t.Fatalf("expected Applications after Close, got %v", m.Frames())
        }

        return
    }

    t.Fatal("missing original application list")
}
