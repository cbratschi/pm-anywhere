package pm

import (
    "bufio"
    "fmt"
    "net"
    "net/http"
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"

    "pmanywhere/internal/vio"
    "pmanywhere/program"
)

// privateGuestFile reads an explicitly selected test fixture, never a host DLL
// search path. An incomplete private set is a configuration error.
func privateGuestFile(t *testing.T, dir, name string) []byte {
    t.Helper()

    data, err := os.ReadFile(filepath.Join(dir, name))

    if err != nil {
        t.Fatal(err)
    }

    return data
}

// textBrowser opens an unmodified text browser with the shared EMX runtime.
// The guest sees only the required files and a controlled HTTP peer.
func textBrowser(t *testing.T, name string) *Machine {
    t.Helper()

    base := os.Getenv("PMANYWHERE_TEST_BROWSERS")

    if base == "" {
        t.Skip("set PMANYWHERE_TEST_BROWSERS to the private guest directory")
    }

    app := filepath.Join(base, name)
    shared := filepath.Join(base, "lib")
    executable := strings.ToUpper(name) + ".EXE"
    data := privateGuestFile(t, app, executable)
    libs := make(program.Libraries)
    args := "-no-g -no-connect "

    if name == "lynx" {
        args = "-cfg=C:\\PM.CFG -lss=C:\\LYNX.LSS "

        for _, module := range []string{"EMCRPT10.DLL", "EMSSL10.DLL"} {
            libs[module] = privateGuestFile(t, app, module)
        }
    }

    libs, err := program.SharedLibraries(shared, data, libs, LibraryImports)

    if err != nil {
        t.Fatal(err)
    }

    for _, module := range []string{"EMX.DLL", "EMXLIBCM.DLL"} {
        if len(libs[module]) == 0 {
            t.Fatal("missing shared module", module)
        }
    }

    m, err := NewWithLibraries(executable, data, args + httpProbeURL, libs)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    if _, err := m.Drive.Put("TERMCAP.DAT", privateGuestFile(t, shared, "TERMCAP.DAT")); err != nil {
        t.Fatal(err)
    }

    if err := m.EnableTerminal(); err != nil {
        t.Fatal(err)
    }

    if name == "lynx" {
        if _, err := m.Drive.Put("PM.CFG", privateGuestFile(t, "../examples/text", "PM.CFG")); err != nil {
            t.Fatal(err)
        }

        if _, err := m.Drive.Put("LYNX.LSS", privateGuestFile(t, app, "LYNX.LSS")); err != nil {
            t.Fatal(err)
        }

        entries := map[string][]byte{"terminfo/a/ansi": privateGuestFile(t, app, "data/terminfo/a/ansi")}

        if err := m.Drive.Mount("T", entries); err != nil {
            t.Fatal(err)
        }

        if err := m.SetEnvironment([]string{"TERMINFO=T:/terminfo"}); err != nil {
            t.Fatal(err)
        }
    }

    m.network.transport = socketPeer{
        name:    httpProbeHost,
        network: "tcp4",
        port:    httpProbePort,
        serve:   serveBrowserPage,
    }

    return m
}

// serveBrowserPage requires the browser to resolve a relative URL and
// issue a second HTTP request. Both replies are confined to net.Pipe.
func serveBrowserPage(conn net.Conn) {
    request, err := http.ReadRequest(bufio.NewReader(conn))

    if err != nil {
        return
    }

    defer request.Body.Close()

    if request.Method != http.MethodGet || request.Host != httpProbeHost {
        return
    }

    var body string

    switch request.URL.Path {
        case "/start/index.html":
            body = "<html><body>First document <a href=\"next.html\">Follow link</a></body></html>"

        case "/start/next.html":
            body = "<html><body>Second document</body></html>"

        default:
            return
    }

    fmt.Fprintf(conn, "HTTP/1.0 200 OK\r\nContent-Type: text/html\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
}

// browserStep sends one key and waits for a visible result or a clean exit.
// Only a scheduled wake may advance the guest without further input.
func browserStep(t *testing.T, m *Machine, key, expected string) {
    t.Helper()

    const unmodified = 0 // No Shift, Ctrl or Alt.

    if key != "" {
        code := vio.Key(key, unmodified)

        if code == noQueuedKey {
            t.Fatal("unknown terminal key", key)
        }

        if err := m.TerminalKey(code); err != nil {
            t.Fatal(err)
        }
    }

    deadline := time.Now().Add(socketTestTimeout)

    for {
        if m.Stopped() {
            if expected != "" || m.ExitCode != rcOK {
                t.Fatalf("unexpected exit %d waiting for %q after %q", m.ExitCode, expected, key)
            }

            return
        }

        cells, cursor, err := m.TerminalScreen()

        if err != nil {
            t.Fatal(err)
        }

        var screen strings.Builder

        for _, run := range vio.Render(cells, cursor) {
            screen.WriteString(run.Text)
        }

        if expected != "" && strings.Contains(screen.String(), expected) {
            return
        }

        delay := time.Duration(m.WakeDelay()) * time.Millisecond

        if delay == noWake || time.Now().Add(delay).After(deadline) {
            t.Fatalf("no timely wake for %q after %q at %s: %s", expected, key, m.LastAPI, screen.String())
        }

        time.Sleep(delay)

        if err := m.TerminalKey(noQueuedKey); err != nil {
            t.Fatal(err)
        }
    }
}

// TestTextBrowsers covers startup, the original keyboard worker, EMX
// socket readiness, navigation, history and orderly process termination.
func TestTextBrowsers(t *testing.T) {
    for _, name := range []string{"links", "lynx"} {
        t.Run(name, func(t *testing.T) {
            checkTextBrowser(t, name)
        })
    }
}

// checkTextBrowser follows a link and returns to the first page using the
// original browser's keys, then confirms its normal exit prompt.
func checkTextBrowser(t *testing.T, name string) {
    t.Helper()

    m := textBrowser(t, name)

    //keep the English startup and exit prompts stable on localized hosts
    m.nls.fallback = makeGuestLocale("en_US")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if name == "links" {
        browserStep(t, m, "", "Welcome to links!")
        browserStep(t, m, "Enter", "Follow link")
    } else {
        browserStep(t, m, "", "Follow link")
    }

    browserStep(t, m, "Enter", "Second document")

    if name == "links" {
        browserStep(t, m, "Backspace", "First document")
        browserStep(t, m, "q", "Exit Links")
        browserStep(t, m, "Enter", "")
    } else {
        browserStep(t, m, "ArrowLeft", "First document")
        browserStep(t, m, "q", "sure you want to quit")
        browserStep(t, m, "y", "")
    }
}
