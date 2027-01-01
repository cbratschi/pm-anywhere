package catalog

import (
    "context"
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

// TestCatalogKeys checks the allowed third-party archives and confirms
// the selected executable in each ZIP before any network operation.
func TestCatalogKeys(t *testing.T) {
    const (
        programs  = 3       // Two ZIP distributions and one trial installer.
        doomBytes = 2437561 // Complete OS/2 beta including the shareware data.
    )

    if len(entries) != programs ||
        entries["doom"].file != "dmos219s.zip" ||
        entries["doom"].member != "DOOM.EXE" ||
        entries["doom"].size != doomBytes ||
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

// TestSaveLocal checks that an explicit download never replaces a user's
// file. A preexisting target must verify before any cache or network read.
func TestSaveLocal(t *testing.T) {
    const (
        key         = "doom"
        invalid     = "local file"
        privateMode = 0600
    )

    apps := t.TempDir()
    path := filepath.Join(apps, entries[key].file)

    if err := os.WriteFile(path, []byte(invalid), privateMode); err != nil {
        t.Fatal(err)
    }

    if _, err := Save(t.Context(), apps, key); err == nil {
        t.Fatal("accepted a different archive")
    }

    if _, err := Save(t.Context(), apps, "../doom"); err == nil {
        t.Fatal("accepted a path as a catalog key")
    }

    contents, err := os.ReadFile(path)

    if err != nil || string(contents) != invalid {
        t.Fatalf("changed the existing file: %q, %v", contents, err)
    }
}

// TestSaveCache keeps a read-only install's explicit download in the same
// verified cache as a normal launch. A conflicting file must survive intact.
func TestSaveCache(t *testing.T) {
    const (
        key         = "offline-test"
        privateMode = 0o600
    )

    home := t.TempDir()

    for _, variable := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
        t.Setenv(variable, home)
    }

    entries[key] = testEntry()

    defer delete(entries, key)

    dir, err := CacheDirectory()

    if err != nil {
        t.Fatal(err)
    }

    root, err := saveRoot("")

    if err != nil {
        t.Fatal(err)
    }

    store(root, entries[key].file, []byte("abc"))
    root.Close()

    want := filepath.Join(dir, entries[key].file)

    if got, err := Save(t.Context(), "", key); err != nil || got != want {
        t.Fatalf("cached path = %q, want %q: %v", got, want, err)
    }

    if err := os.WriteFile(want, []byte("user"), privateMode); err != nil {
        t.Fatal(err)
    }

    if _, err := Save(t.Context(), "", key); err == nil {
        t.Fatal("unverified cache hit")
    }

    if data, err := os.ReadFile(want); err != nil || string(data) != "user" {
        t.Fatalf("existing cache file changed: %q, %v", data, err)
    }
}

// TestDownloadProgress verifies actual byte reporting with an offline response.
func TestDownloadProgress(t *testing.T) {
    item := testEntry()
    server := &testTransport{status: http.StatusOK, length: item.size, body: "abc"}

    var events []Progress

    ctx := context.WithValue(t.Context(), progressKey{}, func(value Progress) { events = append(events, value) })

    data, err := item.load(ctx, t.TempDir(), t.TempDir(), server)

    if err != nil || string(data) != "abc" || len(events) < 2 || events[0].Received != 0 ||
        events[len(events) - 1].Received != item.size || events[len(events) - 1].Total != item.size {
        t.Fatal(events, string(data), err)
    }
}

// TestCanceledLoad checks both a verified local hit and cancellation from
// the last transfer notification before an archive could reach the cache.
func TestCanceledLoad(t *testing.T) {
    const privateFile = 0600

    item := testEntry()
    apps := t.TempDir()
    cache := t.TempDir()
    server := &testTransport{status: http.StatusOK, length: item.size, body: "abc"}

    if err := os.WriteFile(filepath.Join(apps, item.file), []byte(server.body), privateFile); err != nil {
        t.Fatal(err)
    }

    ctx, cancel := context.WithCancel(t.Context())

    cancel()

    if data, err := item.load(ctx, apps, cache, server); err != context.Canceled || data != nil || len(server.calls) != 0 {
        t.Errorf("canceled local load returned %q, %v, requests %v", data, err, server.calls)
    }

    transfer, stop := context.WithCancel(t.Context())

    defer stop()

    notified := context.WithValue(transfer, progressKey{}, func(p Progress) {
        if p.Received == item.size {
            stop()
        }
    })

    if data, err := item.load(notified, t.TempDir(), cache, server); err != context.Canceled || data != nil {
        t.Errorf("canceled download returned %q, %v", data, err)
    }

    if _, err := os.Stat(filepath.Join(cache, "pm-anywhere", item.file)); !os.IsNotExist(err) {
        t.Fatalf("canceled transfer populated the cache: %v", err)
    }
}

// TestPreviewCache checks that browsing does not populate the cache and
// that a bad installed copy cannot mask a valid or missing cached package.
func TestPreviewCache(t *testing.T) {
    const (
        privateFile      = 0600
        privateDirectory = 0700
    )

    item := testEntry()
    apps := t.TempDir()
    cache := t.TempDir()
    folder := filepath.Join(cache, "pm-anywhere")

    if err := os.WriteFile(filepath.Join(apps, item.file), []byte("bad"), privateFile); err != nil {
        t.Fatal(err)
    }

    if data := item.local(apps, cache); data != nil {
        t.Fatalf("preview accepted a changed package: %q", data)
    }

    if _, err := os.Stat(folder); !os.IsNotExist(err) {
        t.Fatalf("preview created the cache: %v", err)
    }

    if err := os.Mkdir(folder, privateDirectory); err != nil {
        t.Fatal(err)
    }

    if err := os.WriteFile(filepath.Join(folder, item.file), []byte("abc"), privateFile); err != nil {
        t.Fatal(err)
    }

    if data := item.local(apps, cache); string(data) != "abc" {
        t.Fatalf("missing cached preview: %q", data)
    }
}
