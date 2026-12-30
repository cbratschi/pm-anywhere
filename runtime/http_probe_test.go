package pm

import (
    "bufio"
    "fmt"
    "io"
    "net"
    "net/http"
    "strings"
    "testing"
    "time"
)

// httpAddressID and the other control IDs come from PMHTTP.PAS. The test
// host belongs to the reserved .test domain and has no public website.
const (
    httpAddressID = 101
    httpProxyID   = 102
    httpPageID    = 103
    httpStatusID  = 104
    httpProbeHost = "page.test"
    httpProbePort = 80
    httpProbeURL  = "http://" + httpProbeHost + "/start/index.html"
)

// httpProbeField resolves the original entry by ID, not tab or paint order.
func httpProbeField(t *testing.T, m *Machine, id int) FieldView {
    t.Helper()

    for _, f := range m.Canvas().Fields {
        if m.windowID(f.Handle) == id {
            return f
        }
    }

    t.Fatalf("missing entry %d", id)

    return FieldView{}
}

// httpInput commits a URL or proxy through the normal PM entry adapter.
func httpInput(t *testing.T, m *Machine, id int, value string) {
    t.Helper()

    if err := m.SetField(httpProbeField(t, m, id).Handle, value, litNone); err != nil {
        t.Fatal(err)
    }
}

// httpStatus reads the visible footer after a guest turn.
func httpStatus(m *Machine) string {
    var text []string

    for _, run := range m.Canvas().Runs {
        if m.windowID(run.Window) == httpStatusID {
            text = append(text, run.Text)
        }
    }

    return strings.Join(text, " ")
}

// httpWait pumps the guest with the same wakeups as the native host.
// A missing timer must fail the test instead of being masked by polling.
func httpWait(t *testing.T, m *Machine, expected string) {
    t.Helper()

    limit := time.Now().Add(socketTestTimeout)

    for time.Now().Before(limit) {
        if strings.Contains(httpStatus(m), expected) {
            return
        }

        delay := m.WakeDelay()

        if !m.Busy() && delay == noWake {
            break
        }

        time.Sleep(time.Duration(delay) * time.Millisecond)

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    t.Fatalf("expected %q, got %q after %s, pending %d", expected, httpStatus(m), m.LastAPI, len(m.network.pending))
}

// TestHTTPProbeOffline checks startup, explicit denial and scheme checks
// through the same compiled PMApp program as the native network tests.
func TestHTTPProbeOffline(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMHTTP")

    if m.Title() != "PM HTTP 1.0" || m.network.transport != nil ||
        !strings.Contains(httpStatus(m), "Ready") || len(m.network.sockets) != 0 {
        t.Fatalf("unexpected startup %q %q", m.Title(), httpStatus(m))
    }

    clickTrace(t, m, "Go")
    httpWait(t, m, "Access denied")
    httpInput(t, m, httpAddressID, "https://page.test/")
    clickTrace(t, m, "Go")
    httpWait(t, m, "HTTPS requires TLS")
    httpInput(t, m, httpAddressID, "http://user:password@page.test/")
    clickTrace(t, m, "Go")
    httpWait(t, m, "Enter an http:// address")
}

// TestHTTPProbeStalled verifies that a blocked worker leaves the PM event
// loop usable and that closing the process releases the connection immediately.
func TestHTTPProbeStalled(t *testing.T) {
    const closeLimit = time.Second // Well below the peer and socket deadlines.

    m := runControlSample(t, "PMANYWHERE_TEST_PMHTTP")
    reading := make(chan struct{})
    closed := make(chan error, peerResultCapacity)
    serve := func(conn net.Conn) {
        r, err := http.ReadRequest(bufio.NewReader(conn))

        if err != nil {
            closed <- err

            return
        }

        defer r.Body.Close()

        //net.Pipe writes complete only after the guest has started reading
        if _, err := io.WriteString(conn, "HTTP/1.0 200 OK\r\n"); err != nil {
            closed <- err

            return
        }

        close(reading)

        //leave the header incomplete until the guest closes its connection
        _, err = io.Copy(io.Discard, conn)

        closed <- err
    }

    m.network.transport = socketPeer{name: httpProbeHost, network: "tcp4", port: httpProbePort, serve: serve}

    httpInput(t, m, httpAddressID, httpProbeURL)
    clickTrace(t, m, "Go")

    limit := time.After(socketTestTimeout)
    waiting := true

    for waiting {
        select {
        case <-reading:
            waiting = false

        case err := <-closed:
            t.Fatalf("premature close: %v", err)

        case <-limit:
            t.Fatalf("no HTTP read after %s", m.LastAPI)

        case <-time.After(socketPollInterval):
            if err := m.Run(); err != nil {
                t.Fatal(err)
            }
        }
    }

    if len(m.network.pending) == 0 || m.NetworkWaiting() ||
        !strings.Contains(httpStatus(m), "Loading") {
        t.Fatalf("expected a pending worker receive, got %s (%s)", m.LastAPI, httpStatus(m))
    }

    clickTrace(t, m, "Help")

    if !m.Modal() || len(m.network.pending) == 0 {
        t.Fatal("no help dialog during pending HTTP request")
    }

    m.Close()

    select {
    case err := <-closed:
        if err != nil || len(m.network.pending) != 0 || len(m.network.sockets) != 0 {
            t.Fatalf("incomplete network shutdown: %v", err)
        }

    case <-time.After(closeLimit):
        t.Fatal("closing the process left the HTTP connection open")
    }
}

// TestHTTPProbe loads a fragmented HTML response, follows a relative link
// and uses Back. The proxy case must resolve only the proxy, leave the
// archive year in the authority and send an absolute request target.
func TestHTTPProbe(t *testing.T) {
    const (
        proxyHost   = "archive.test"
        proxyPort   = 8080
        archiveSite = "page.test:1997"
        archiveURL  = "http://" + archiveSite + "/"
        // The closing HEAD is optional. The last word crosses a display row.
        paragraph = "Text on this web page spans more than one line and wraps before the last"
        html      = "<html><head><style>hide me</style><body><h1>OS/2 &amp; PM</h1>" +
            "<p>" + paragraph + " longwordexample</p>" +
            "<a href='../next?one=1&amp;two=2'>Next page</a>.<script>hide me</script></body></html>"
        target      = "/next?one=1&two=2"
        success     = "HTTP/1.0 200 OK\r\n"
        maxRequests = 4 // First page, link, Back, proxy.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMHTTP")
    requests := make(chan string, maxRequests)
    serve := func(conn net.Conn) {
        r, err := http.ReadRequest(bufio.NewReader(conn))

        if err != nil {
            requests <- err.Error()

            return
        }

        defer r.Body.Close()

        requests <- r.Method + " " + r.RequestURI + " " + r.Proto + " " + r.Host

        io.WriteString(conn, success)

        if r.RequestURI == target {
            io.WriteString(conn, "Content-Type: text/plain\r\n\r\nHello <reader>")

            return
        }

        io.WriteString(conn, "Content-Type: text/html\r\n\r\n")
        io.WriteString(conn, html)
    }
    checkRequest := func(path, host string) {
        t.Helper()

        want := "GET " + path + " HTTP/1.0 " + host

        select {
        case got := <-requests:
            if want != got {
                t.Fatalf("expected %q, got %q", want, got)
            }

        case <-time.After(socketTestTimeout):
            t.Fatal("missing HTTP request")
        }

        if len(m.network.sockets) != 0 || len(m.network.pending) != 0 {
            t.Fatal("leaked guest socket or request")
        }
    }

    m.network.transport = socketPeer{name: httpProbeHost, network: "tcp4", port: httpProbePort, serve: serve}

    httpInput(t, m, httpAddressID, httpProbeURL)
    clickTrace(t, m, "Go")
    httpWait(t, m, "1 link")
    checkRequest("/start/index.html", httpProbeHost)

    page := listProbeField(t, m, httpPageID)
    expected := "HTTP/1.0 200 OK|OS/2 & PM|" + paragraph + "|longwordexample|> Next page."

    if got := strings.Join(page.Choices, "|"); got != expected {
        t.Fatalf("unexpected HTML output %q", got)
    }

    link := len(page.Choices) - 1

    if err := m.SelectListRow(page.Handle, link, noVirtualKey, noModifiers); err != nil {
        t.Fatal(err)
    }

    if err := m.SelectListRow(page.Handle, link, vkEnter, noModifiers); err != nil {
        t.Fatal(err)
    }

    httpWait(t, m, "0 link")
    checkRequest(target, httpProbeHost)

    if got := strings.Join(listProbeField(t, m, httpPageID).Choices, "|"); got != "HTTP/1.0 200 OK|Hello <reader>" {
        t.Fatalf("unexpected plain text %q", got)
    }

    clickTrace(t, m, "Back")
    httpWait(t, m, "1 link")
    checkRequest("/start/index.html", httpProbeHost)

    m.network.transport = socketPeer{name: proxyHost, network: "tcp4", port: proxyPort, serve: serve}

    httpInput(t, m, httpAddressID, archiveURL)
    httpInput(t, m, httpProxyID, fmt.Sprintf("%s:%d", proxyHost, proxyPort))
    clickTrace(t, m, "Go")
    httpWait(t, m, "1 link")
    checkRequest(archiveURL, archiveSite)
}
