package main

import (
    "context"
    "errors"
    "net/http"
    "net/http/httptest"
    "os"
    "strings"
    "testing"

    "pmanywhere/internal/catalog"
)

// testCatalog records allowed lookups and can simulate a network failure.
type testCatalog struct {
    calls int
    err   error
}

// load returns the requested key as a stand-in for the complete archive.
func (c *testCatalog) load(_ context.Context, _, name string) (catalog.Archive, error) {
    c.calls++

    return catalog.Archive{Data: []byte(name)}, c.err
}

// TestDownloadDiscovery verifies that opening the desktop or the static
// download assets never contacts a remote archive or advertises to a foreign host.
func TestDownloadDiscovery(t *testing.T) {
    const host = "127.0.0.1:8888"

    source := &testCatalog{}
    handler := downloadHandler{
        next: http.NotFoundHandler(),
        host: host,
        load: source.load,
    }

    for _, tc := range []struct {
        method, host, path, want string
    }{
        {"GET", host, "/demos/index.json", "1"},
        {"HEAD", host, "/demos/index.json", ""},
        {"GET", "example.org", "/demos/index.json", ""},
        {"GET", host, "/downloads.js", ""},
        {"GET", host, "/icons/doom.png", ""},
        {"GET", host, "/icons/pmview.png", ""},
        {"GET", host, "/icons/sysbench.png", ""},
    } {
        request := httptest.NewRequest(tc.method, "http://" + tc.host + tc.path, nil)
        response := httptest.NewRecorder()

        handler.ServeHTTP(response, request)

        if response.Header().Get("X-PM-Catalog") != tc.want ||
            response.Header().Get("X-PM-Installers") != tc.want || source.calls != 0 {
            t.Fatalf("unexpected catalog discovery for %+v", tc)
        }
    }

    if assets["downloads.js"] != "text/javascript" ||
        assets["icons/doom.png"] != "image/png" ||
        assets["icons/pmview.png"] != "image/png" ||
        assets["icons/sysbench.png"] != "image/png" {
        t.Fatal("missing download assets")
    }
}

// TestBrowserScripts serves the CPU, audio and archive scripts through
// the local host. These scripts must work even with all optional apps disabled.
func TestBrowserScripts(t *testing.T) {
    const (
        host       = "127.0.0.1:8888"
        scriptType = "text/javascript"
    )

    root, err := os.OpenRoot("../../web")

    if err != nil {
        t.Fatal(err)
    }

    defer root.Close()

    server := handler(root, host, demoSet{}, nil)

    for _, name := range []string{
        "wasm.js",
        "x86-decode.js",
        "x86.js",
        "x86-wasm.js",
        "processors.js",
        "cpu-worker.js",
        "audio.js",
        "unpack.js",
    } {
        request := httptest.NewRequest(http.MethodGet, "http://" + host + "/" + name, nil)
        response := httptest.NewRecorder()

        server.ServeHTTP(response, request)

        if response.Code != http.StatusOK || response.Header().Get("Content-Type") != scriptType ||
            response.Body.Len() == 0 {
            t.Errorf("%s was not served as JavaScript (status %d)", name, response.Code)
        }
    }
}

// TestDownloadRequests checks the exact route, host, origin and explicit
// request header before any catalog lookup. Responses cannot be cached.
func TestDownloadRequests(t *testing.T) {
    const host = "127.0.0.1:8888"
    const origin = "http://" + host

    source := &testCatalog{}
    handler := downloadHandler{
        next: http.NotFoundHandler(),
        host: host,
        load: source.load,
    }

    for _, tc := range []struct {
        method, host, name, header, site, origin string
        status                                   int
    }{
        {"GET", host, "pmview", "1", "same-origin", "", 200},
        {"GET", host, "sysbench", "1", "same-origin", origin, 200},
        {"GET", host, "doom", "1", "same-origin", origin, http.StatusOK},
        {"GET", host, "warpin-setup", "1", "same-origin", origin, http.StatusOK},
        {"GET", host, "4os2-wpi", "1", "same-origin", origin, http.StatusOK},
        {"GET", host, "4os2-wpi", "1", "cross-site", origin, http.StatusForbidden},
        {"GET", host, "warpin-setup", "", "same-origin", origin, http.StatusForbidden},
        {"GET", host, "4os2_5.00.0.wpi", "1", "same-origin", origin, http.StatusNotFound},
        {"GET", host, "doom", "", "same-origin", origin, http.StatusForbidden},
        {"GET", host, "doom", "1", "cross-site", origin, http.StatusForbidden},
        {"GET", host, "dmos219s.zip", "1", "same-origin", origin, http.StatusNotFound},
        {"GET", host, "pmview", "", "same-origin", origin, 403},
        {"GET", host, "pmview", "1", "same-origin", "https://example.org", 403},
        {"GET", "example.org", "pmview", "1", "same-origin", "", 403},
        {"GET", host, "pmview", "1", "cross-site", origin, 403},
        {"GET", host, "pmview", "1", "", origin, 403},
        {"HEAD", host, "pmview", "1", "same-origin", origin, 403},
        {"POST", host, "pmview", "1", "same-origin", origin, 403},
        {"GET", host, "other", "1", "same-origin", origin, 404},
        {"GET", host, "pmview?url=other", "1", "same-origin", origin, 404},
        {"GET", host, "sysbench/other", "1", "same-origin", origin, 404},
    } {
        url := "http://" + tc.host + "/local/download/" + tc.name
        request := httptest.NewRequest(tc.method, url, nil)
        response := httptest.NewRecorder()
        previous := source.calls

        request.Header.Set("X-PM-Download", tc.header)
        request.Header.Set("Sec-Fetch-Site", tc.site)

        if tc.origin != "" {
            request.Header.Set("Origin", tc.origin)
        }

        handler.ServeHTTP(response, request)

        if response.Code != tc.status || response.Header().Get("Cache-Control") != "no-store" {
            t.Fatalf("unexpected response for %+v: %d", tc, response.Code)
        }

        if tc.status != http.StatusOK {
            if source.calls != previous {
                t.Fatalf("denied request reached the catalog: %+v", tc)
            }

            continue
        }

        if source.calls != previous + 1 ||
            response.Body.String() != tc.name ||
            response.Header().Get("Content-Type") != "application/octet-stream" ||
            response.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
            t.Fatalf("unexpected archive response for %+v", tc)
        }
    }
}

// TestDownloadFailure verifies that host paths and unverified bytes cannot
// reach the browser after a failed lookup.
func TestDownloadFailure(t *testing.T) {
    const host = "127.0.0.1:8888"

    source := &testCatalog{err: errors.New("private path")}
    handler := downloadHandler{
        next: http.NotFoundHandler(),
        host: host,
        load: source.load,
    }
    request := httptest.NewRequest("GET", "http://" + host + "/local/download/pmview", nil)
    response := httptest.NewRecorder()

    request.Header.Set("X-PM-Download", "1")
    request.Header.Set("Sec-Fetch-Site", "same-origin")

    handler.ServeHTTP(response, request)

    if response.Code != http.StatusBadGateway ||
        strings.Contains(response.Body.String(), "private path") ||
        strings.Contains(response.Body.String(), "pmview") ||
        response.Header().Get("Cache-Control") != "no-store" {
        t.Fatal(response)
    }
}
