// Package catalog supplies pinned guest archives to explicit native and
// loopback launches. Nothing is downloaded when the package is initialized.
package catalog

import (
    "context"
    "crypto/sha256"
    "fmt"
    "io"
    "net/http"
    "os"
    "time"
)

// Archive holds a verified original package and the executable to select.
// Member is empty for a standalone installer.
type Archive struct {
    Name   string
    Member string
    Data   []byte
}

// entry binds a single launch choice to the exact original bytes on Hobbes.
type entry struct {
    file   string
    member string
    url    string
    size   int64 // Archive bytes before extracting any members.
    digest string
}

// entries mirrors the pins in scripts/get-apps.ps1. Callers can select a key
// but cannot supply a target URL, filename, member or expected hash.
var entries = map[string]entry{
    "pmview": {
        file:   "pmvos2e_323.exe",
        url:    "https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe",
        size:   4571708,
        digest: "ee4af351f3a68621e1b77ee7e8ddaf8976555287f5b1b9b9c25614516a690f80",
    },
    "sysbench": {
        file:   "sysb095d.zip",
        member: "SYSBENCH.EXE",
        url:    "https://hobbes.os2voice.org/sw/util/benchmark/sysb095d.zip",
        size:   697534,
        digest: "c817d9b439001d6ec938807301d4432d10ed62bc3383ae214efd982d3eb2f054",
    },
}

// Load checks the installed apps directory and the user cache for name.
// Only an explicit request for a known example can download a missing copy.
// It returns an error for unknown keys, network failures or invalid downloads.
func Load(ctx context.Context, apps, name string) (Archive, error) {
    item, ok := entries[name]

    if !ok {
        return Archive{}, fmt.Errorf("unknown example %q, choose pmview or sysbench", name)
    }

    cache, _ := os.UserCacheDir()

    if data, err := item.load(ctx, apps, cache, nil); err != nil {
        return Archive{}, fmt.Errorf("cannot get %s from Hobbes: %w", item.file, err)
    } else {
        return Archive{
            Name:   item.file,
            Member: item.member,
            Data:   data,
        }, nil
    }
}

// load returns the verified bytes directly so callers never need to reopen
// a file after checking it. An unavailable cache does not prevent a launch.
func (e entry) load(
    ctx context.Context,
    apps string,
    cache string,
    transport http.RoundTripper,
) ([]byte, error) {
    if root, err := os.OpenRoot(apps); err == nil {
        data := e.read(root)

        root.Close()

        if data != nil {
            return data, nil
        }
    }

    root := openCache(cache)

    if root != nil {
        defer root.Close()

        if data := e.read(root); data != nil {
            return data, nil
        }
    }

    data, err := e.download(ctx, transport)

    if err == nil && root != nil {
        store(root, e.file, data)
    }

    return data, err
}

// download fetches the fixed HTTPS address and rejects redirects, partial
// responses and unverified content. The timeout covers the entire transfer.
func (e entry) download(ctx context.Context, transport http.RoundTripper) ([]byte, error) {
    client := http.Client{
        Transport:     transport,
        Timeout:       90 * time.Second,
        CheckRedirect: rejectRedirect,
    }

    if req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.url, nil); err != nil {
        return nil, err
    } else {
        req.Header.Set("Accept-Encoding", "identity")

        return e.receive(&client, req)
    }
}

// receive checks the response status and advertised size before reading the
// bounded body. It closes the response even if the headers are invalid.
func (e entry) receive(client *http.Client, req *http.Request) ([]byte, error) {
    if response, err := client.Do(req); err != nil {
        return nil, err
    } else {
        defer response.Body.Close()

        if response.StatusCode != http.StatusOK {
            return nil, fmt.Errorf("unexpected HTTP status %d", response.StatusCode)
        }

        if response.ContentLength >= 0 && response.ContentLength != e.size {
            return nil, fmt.Errorf(
                "expected %d bytes, server offered %d",
                e.size,
                response.ContentLength,
            )
        }

        return e.verify(response.Body)
    }
}

// rejectRedirect leaves the original response for the status check.
func rejectRedirect(*http.Request, []*http.Request) error {
    return http.ErrUseLastResponse
}

// verify caps a read at one byte past the expected end, even with chunked
// encoding or a concurrent file write. It returns only a complete hash match.
func (e entry) verify(source io.Reader) ([]byte, error) {
    data, err := io.ReadAll(io.LimitReader(source, e.size + 1))

    switch {
        case err != nil:
            return nil, err

        case int64(len(data)) != e.size:
            return nil, fmt.Errorf("expected exactly %d bytes", e.size)

        case fmt.Sprintf("%x", sha256.Sum256(data)) != e.digest:
            return nil, fmt.Errorf("SHA-256 mismatch for %s", e.file)

        default:
            return data, nil
    }
}
