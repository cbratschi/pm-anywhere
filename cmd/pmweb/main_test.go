package main

import (
    "net/http"
    "net/http/httptest"
    "os"
    "testing"
)

// TestLocalServer verifies the static allowlist and the root document.
func TestLocalServer(t *testing.T) {
    dir := t.TempDir()

    if err := os.WriteFile(dir + "/index.html", []byte("PM Anywhere"), 0600); err != nil {
        t.Fatal(err)
    }

    root, err := os.OpenRoot(dir)

    if err != nil {
        t.Fatal(err)
    }

    defer root.Close()

    h := handler(root, "127.0.0.1:8888", demoSet{}, nil)

    for _, tc := range []struct {
        method, url string
        code        int
    }{
        {"GET", "http://127.0.0.1:8888/", 200},
        {"GET", "http://127.0.0.1:8888/.git/config", 404},
        {"GET", "http://127.0.0.1:8888/demos/bitmap-viewer/bitmap.zip", 404},
        {"GET", "http://127.0.0.1:8888/demos/file-browser/fbrowser.zip", 404},
        {"GET", "http://example.org/", 403},
        {"POST", "http://127.0.0.1:8888/", 403},
    } {
        w := httptest.NewRecorder()

        h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.url, nil))

        if w.Code != tc.code {
            t.Errorf("%s %s = %d", tc.method, tc.url, w.Code)
        }
    }
}

// TestLauncherAssets checks that stale archives and their extracted icons
// cannot be requested after rebuilding without the corresponding demo.
func TestLauncherAssets(t *testing.T) {
    active := demoSet{Editor: true, Mixomat: true, Sysbench: true}
    disabled := demoSet{}

    for _, file := range []string{
        "editor.png",
        "edp101b2.zip",
        "mixomat.png",
        "mixom200.zip",
        "sysbench.png",
        "sysb095d.zip",
    } {
        name := "demos/launcher/" + file

        if !active.allows(name) || disabled.allows(name) {
            t.Errorf("wrong manifest gate for %s", name)
        }
    }
}

// TestLocalFont ensures only the local page can request a private font from
// a browser. A static build and the forced fallback have no font endpoint.
func TestLocalFont(t *testing.T) {
    root, err := os.OpenRoot(t.TempDir())

    if err != nil {
        t.Fatal(err)
    }

    defer root.Close()

    const host = "127.0.0.1:8888"

    for _, tc := range []struct {
        font, header, site string
        code               int
    }{
        {"", "1", "same-origin", 404},
        {"font", "", "same-origin", 403},
        {"font", "1", "cross-site", 403},
        {"font", "1", "same-origin", 200},
    } {
        h := handler(root, host, demoSet{}, []byte(tc.font))
        r := httptest.NewRequest("GET", "http://" + host + "/local/fonts", nil)

        r.Header.Set("X-PM-Font", tc.header)
        r.Header.Set("Sec-Fetch-Site", tc.site)

        w := httptest.NewRecorder()

        h.ServeHTTP(w, r)

        if w.Code != tc.code ||
            w.Code == 200 && (w.Body.String() != tc.font || w.Header().Get("Cache-Control") != "no-store") {
            t.Errorf("request %+v returned %d", tc, w.Code)
        }
    }
}

// TestLocalCompiler confirms the private archive is opt-in, read-only,
// scoped to the loopback host and inaccessible to cross-site requests.
func TestLocalCompiler(t *testing.T) {
    h := playground(http.NotFoundHandler(), "127.0.0.1:8888", []byte("kit"))

    for _, tc := range []struct {
        method, host, site, header string
        code                       int
    }{
        {"GET", "127.0.0.1:8888", "same-origin", "1", 200},
        {"GET", "127.0.0.1:8888", "cross-site", "1", 403},
        {"GET", "127.0.0.1:8888", "", "", 403},
        {"GET", "example.org", "same-origin", "1", 403},
        {"POST", "127.0.0.1:8888", "same-origin", "1", 403},
    } {
        r := httptest.NewRequest(tc.method, "http://" + tc.host + "/local/vp", nil)

        r.Header.Set("Sec-Fetch-Site", tc.site)
        r.Header.Set("X-PM-Compiler", tc.header)

        w := httptest.NewRecorder()

        h.ServeHTTP(w, r)

        if w.Code != tc.code ||
            (w.Code == 200 && (w.Body.String() != "kit" || w.Header().Get("Cache-Control") != "no-store")) {
            t.Fatal(tc, w)
        }
    }
}

// TestIDEInstallation checks discovery and private archive access for both
// desktop sessions and existing direct links to the playground.
func TestIDEInstallation(t *testing.T) {
    const host = "127.0.0.1:7788"

    h := ideHandler{
        next: http.NotFoundHandler(),
        host: host,
        pack: []byte("test kit"),
    }
    manifest := httptest.NewRecorder()
    request := httptest.NewRequest("GET", "http://" + host + "/demos/index.json", nil)

    h.ServeHTTP(manifest, request)

    if manifest.Header().Get("X-PM-VP") != "VP2" {
        t.Fatal("missing desktop IDE registration")
    }

    foreign := httptest.NewRequest("GET", "http://example.org/local/vp", nil)
    denied := httptest.NewRecorder()

    foreign.Header.Set("X-PM-Compiler", "VP2")
    foreign.Header.Set("Sec-Fetch-Site", "same-origin")

    h.ServeHTTP(denied, foreign)

    if denied.Code != http.StatusForbidden {
        t.Fatalf("foreign host returned %d", denied.Code)
    }

    for _, test := range []struct {
        method, origin, site, header string
        status                       int
    }{
        {"GET", "", "same-origin", "VP2", 200},
        {"GET", "", "cross-site", "VP2", 403},
        {"GET", "", "", "VP2", 403},
        {"GET", "http://example.org", "same-origin", "VP2", 403},
        {"GET", "", "same-origin", "", 404},
        {"POST", "http://" + host, "same-origin", "install", 200},
        {"POST", "http://example.org", "same-origin", "install", 403},
        {"POST", "http://" + host, "cross-site", "install", 403},
        {"POST", "http://" + host, "same-origin", "", 403},
        {"GET", "http://" + host, "same-origin", "install", 404},
    } {
        req := httptest.NewRequest(test.method, "http://" + host + "/local/vp", nil)
        response := httptest.NewRecorder()

        req.Header.Set("Origin", test.origin)
        req.Header.Set("Sec-Fetch-Site", test.site)
        req.Header.Set("X-PM-Compiler", test.header)

        h.ServeHTTP(response, req)

        if response.Code != test.status ||
            response.Code == 200 && (response.Body.String() != "test kit" ||
                response.Header().Get("Cache-Control") != "no-store") {
            t.Fatal(test, response)
        }
    }
}

// TestTrialHandler ensures a local installation never exposes the installer
// or trial assets through ordinary links, foreign hosts or cross-site requests.
func TestTrialHandler(t *testing.T) {
    const host = "127.0.0.1:8888"
    const base = "http://" + host

    handler := trialHandler{
        host:    host,
        next:    http.NotFoundHandler(),
        program: []byte("trial"),
        help:    []byte("private book"),
        icon:    []byte("icon"),
    }

    for _, tc := range []struct {
        url, site, guest string
        status           int
    }{
        {base + "/local/pmview", "same-origin", "PMView", 200},
        {base + "/local/pmview.tip", "same-origin", "PMView", 200},
        {base + "/local/pmview.tip", "cross-site", "PMView", 403},
        {base + "/local/pmview.tip", "same-origin", "", 403},
        {base + "/local/pmview.hlp", "same-origin", "PMView", 200},
        {base + "/local/pmview.hlp", "cross-site", "PMView", 403},
        {base + "/local/pmview.hlp", "same-origin", "", 403},
        {base + "/local/pmview", "same-origin", "", 403},
        {base + "/local/pmview", "cross-site", "PMView", 403},
        {"http://example.org/local/pmview", "same-origin", "PMView", 403},
        {base + "/demos/launcher/pmview.zip", "same-origin", "PMView", 404},
        {base + "/demos/launcher/pmview.png", "same-origin", "", 200},
    } {
        req := httptest.NewRequest(http.MethodGet, tc.url, nil)

        req.Header.Set("Sec-Fetch-Site", tc.site)
        req.Header.Set("X-PM-Guest", tc.guest)

        response := httptest.NewRecorder()

        handler.ServeHTTP(response, req)

        if response.Code != tc.status {
            t.Errorf("%s (%s) returned %d", tc.url, tc.site, response.Code)
        }

        if tc.url == base + "/local/pmview.hlp" &&
            (response.Body.String() == "private book") != (tc.status == 200) {
            t.Error("unexpected help library response")
        }

        if response.Code == 200 && response.Header().Get("Cache-Control") != "no-store" {
            t.Error("private response permits caching")
        }
    }
}
