package catalog

import (
    "io"
    "net/http"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

// testEntry pins the three ASCII bytes abc for offline transport tests.
func testEntry() entry {
    return entry{
        file:   "original.zip",
        url:    "https://hobbes.os2voice.org/test/original.zip",
        size:   3,
        digest: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
    }
}

// testTransport records requests and supplies the complete test response
// in memory, including a redirect target that must never be followed.
type testTransport struct {
    status int
    length int64
    body   string
    calls  []string
}

// RoundTrip captures the requested method, URL and content encoding.
func (s *testTransport) RoundTrip(r *http.Request) (*http.Response, error) {
    call := r.Method + " " + r.URL.String() + " " + r.Header.Get("Accept-Encoding")
    s.calls = append(s.calls, call)

    headers := make(http.Header)

    headers.Set("Location", "https://example.org/other")

    return &http.Response{
        StatusCode:    s.status,
        ContentLength: s.length,
        Header:        headers,
        Body:          io.NopCloser(strings.NewReader(s.body)),
    }, nil
}

// TestCatalogKeys checks that only the pinned trial and benchmark can be
// selected and that the original ZIP opens the benchmark executable.
func TestCatalogKeys(t *testing.T) {
    if len(entries) != 2 ||
        entries["sysbench"].file != "sysb095d.zip" ||
        entries["sysbench"].member != "SYSBENCH.EXE" ||
        entries["sysbench"].size != 697534 ||
        entries["pmview"].file != "pmvos2e_323.exe" ||
        entries["pmview"].size != 4571708 {
        t.Fatal("unexpected catalog entries")
    }

    for _, name := range []string{"", "sysbench.exe", "../pmview", "https://example.org/file.zip"} {
        if _, err := Load(t.Context(), t.TempDir(), name); err == nil {
            t.Fatalf("accepted %q", name)
        }
    }
}

// TestVerifiedDownload checks the HTTP status, decoded length and SHA-256.
// An overlong body must fail even without a Content-Length header.
func TestVerifiedDownload(t *testing.T) {
    item := testEntry()

    for _, tc := range []struct {
        status int
        length int64
        body   string
    }{
        {302, 3, "abc"},
        {206, 3, "abc"},
        {404, 3, "abc"},
        {200, 4, "abc"},
        {200, -1, "ab"},
        {200, -1, "abcd"},
        {200, 3, "xyz"},
    } {
        server := &testTransport{
            status: tc.status,
            length: tc.length,
            body:   tc.body,
        }
        cache := t.TempDir()

        data, err := item.load(t.Context(), t.TempDir(), cache, server)

        if err == nil || data != nil || len(server.calls) != 1 {
            t.Fatalf("unexpected result for %+v: %q, %v, %v", tc, data, err, server.calls)
        }

        path := filepath.Join(cache, "pm-anywhere", item.file)

        if _, err := os.Stat(path); !os.IsNotExist(err) {
            t.Fatalf("invalid response populated the cache for %+v", tc)
        }
    }
}

// TestLocalAndCachedArchives verifies the original package before each use.
// A changed local or cache file is ignored and never replaced or executed.
func TestLocalAndCachedArchives(t *testing.T) {
    item := testEntry()
    apps := t.TempDir()
    cache := t.TempDir()
    local := filepath.Join(apps, item.file)
    cached := filepath.Join(cache, "pm-anywhere", item.file)
    server := &testTransport{
        status: 200,
        length: -1,
        body:   "abc",
    }

    if err := os.WriteFile(local, []byte("abc"), 0600); err != nil {
        t.Fatal(err)
    }

    checkLoad(t, item, apps, cache, server, 0)

    if err := os.WriteFile(local, []byte("bad"), 0600); err != nil {
        t.Fatal(err)
    }

    checkLoad(t, item, apps, cache, server, 1)
    checkLoad(t, item, apps, cache, server, 1)

    if server.calls[0] != "GET " + item.url + " identity" {
        t.Fatal(server.calls)
    }

    if err := os.WriteFile(cached, []byte("bad"), 0600); err != nil {
        t.Fatal(err)
    }

    checkLoad(t, item, apps, cache, server, 2)

    for _, path := range []string{local, cached} {
        if data, err := os.ReadFile(path); err != nil || string(data) != "bad" {
            t.Fatalf("user file changed: %q, %v", data, err)
        }
    }
}

// checkLoad confirms the returned bytes and cumulative download count.
func checkLoad(
    t *testing.T,
    item entry,
    apps string,
    cache string,
    server *testTransport,
    calls int,
) {
    t.Helper()

    data, err := item.load(t.Context(), apps, cache, server)

    if err != nil || string(data) != "abc" || len(server.calls) != calls {
        t.Fatalf("wanted %d requests, got %v with %q, %v", calls, server.calls, data, err)
    }
}

// TestCacheLocation checks that invalid cache locations cannot redirect
// writes and an explicit launch can still use the verified response.
func TestCacheLocation(t *testing.T) {
    server := &testTransport{
        status: 200,
        length: 3,
        body:   "abc",
    }
    cache := t.TempDir()
    target := filepath.Join(cache, "pm-anywhere")

    if err := os.WriteFile(target, []byte("user"), 0600); err != nil {
        t.Fatal(err)
    }

    checkLoad(t, testEntry(), t.TempDir(), cache, server, 1)
    checkLoad(t, testEntry(), t.TempDir(), "", server, 2)

    if data, err := os.ReadFile(target); err != nil || string(data) != "user" {
        t.Fatalf("unexpected cache location contents: %q, %v", data, err)
    }
}
