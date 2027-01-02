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
    "path/filepath"
    "time"

    "pmanywhere/internal/installkit"
)

// Archive holds a verified original package and an optional executable
// member. A standalone installer or a WPI document has no member.
type Archive struct {
    Name   string
    Member string
    Data   []byte
}

// entry binds a single launch choice to a verified original archive.
type entry struct {
    file     string
    member   string
    url      string
    size     int64 // Archive bytes before extracting any members.
    digest   string
    recorded string // Original archive listing date, when documented for this exact pin.
}

// entries mirrors the pins in scripts/get-apps.ps1. Callers can select a key
// but cannot supply a target URL, filename, member or expected hash.
var entries = map[string]entry{
    "pmview": {
        //English 3.23 trial archive record at https://hobbes.os2voice.org/sw/graphics/viewer/old/index.html
        recorded: "2006-01-17",
        file:     "pmvos2e_323.exe",
        url:      "https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe",
        size:     4571708,
        digest:   "ee4af351f3a68621e1b77ee7e8ddaf8976555287f5b1b9b9c25614516a690f80",
    },
    "doom": {
        file:   "dmos219s.zip",
        member: "DOOM.EXE",
        url:    "https://ecsoft2.org/system/files/repository/dmos219s.zip",
        size:   2437561,
        digest: "cb2f8ef6e806dc7b05d156c5f0a148966e5d49e4b4b6e990fd654238f4bc81d5",
    },
    "sysbench": {
        file:   "sysb095d.zip",
        member: "SYSBENCH.EXE",
        url:    "https://hobbes.os2voice.org/sw/util/benchmark/sysb095d.zip",
        size:   697534,
        digest: "c817d9b439001d6ec938807301d4432d10ed62bc3383ae214efd982d3eb2f054",
    },
}

// Known reports whether name selects a launchable example program.
func Known(name string) bool {
    _, ok := entries[name]

    return ok
}

// KnownDownload includes installers only for explicit download requests.
// Keep them out of the executable example list and command-line launches.
func KnownDownload(name string) bool {
    _, installer := installkit.Lookup(name)

    return installer || Known(name)
}

// Download returns verified original bytes from the fixed catalog. Installers
// use the same bounded transport and private cache as launchable examples.
func Download(ctx context.Context, apps, name string) (Archive, error) {
    kit, ok := installkit.Lookup(name)

    if !ok {
        return Load(ctx, apps, name)
    }

    item := entry{
        file:   kit.File,
        member: kit.Member,
        url:    kit.URL,
        size:   int64(kit.Size),
        digest: kit.SHA256,
    }

    return item.archive(ctx, apps)
}

// Save returns the path to a verified archive in apps or, when apps is empty,
// the private user cache. It never replaces an existing file.
func Save(ctx context.Context, apps, name string) (string, error) {
    item, ok := entries[name]

    if !ok {
        return "", fmt.Errorf("unknown example %q, choose doom, pmview or sysbench", name)
    }

    if err := ctx.Err(); err != nil {
        return "", err
    }

    root, err := saveRoot(apps)

    if err != nil {
        return "", err
    }

    defer root.Close()

    dest := filepath.Join(root.Name(), item.file)

    if _, err := root.Lstat(item.file); !os.IsNotExist(err) {
        if item.read(root) == nil {
            return "", fmt.Errorf("cannot verify existing %s, left untouched", item.file)
        }

        return dest, nil
    }

    archive, err := Load(ctx, apps, name)

    if err != nil {
        return "", err
    }

    if err := ctx.Err(); err != nil {
        return "", err
    }

    //Load already attempts to store every download in the private cache
    if apps != "" {
        store(root, archive.Name, archive.Data)
    }

    if item.read(root) == nil {
        return "", fmt.Errorf("cannot save a verified copy of %s", dest)
    }

    return dest, nil
}

// Load checks the installed apps directory and the user cache for name.
// Only an explicit request for a known example can download a missing copy.
// It returns an error for unknown keys, network failures or invalid downloads.
func Load(ctx context.Context, apps, name string) (Archive, error) {
    item, ok := entries[name]

    if !ok {
        return Archive{}, fmt.Errorf("unknown example %q, choose doom, pmview or sysbench", name)
    }

    return item.archive(ctx, apps)
}

// archive reads a pinned archive and reports its final verification status.
func (item entry) archive(ctx context.Context, apps string) (Archive, error) {
    cache, _ := os.UserCacheDir()

    if data, err := item.load(ctx, apps, cache, nil); err != nil {
        reportProgress(ctx, Progress{Phase: "Failed", Total: item.size})

        return Archive{}, fmt.Errorf("cannot get %s: %w", item.file, err)
    } else {
        reportProgress(ctx, Progress{Phase: "Verified", Received: item.size, Total: item.size})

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
    if err := ctx.Err(); err != nil {
        return nil, err
    }

    data := e.local(apps, cache)

    if err := ctx.Err(); err != nil {
        return nil, err
    }

    if data != nil {
        return data, nil
    }

    data, err := e.download(ctx, transport)

    if err != nil {
        return nil, err
    }

    //a progress observer can cancel even on the last body read
    if err := ctx.Err(); err != nil {
        return nil, err
    }

    if root := openCache(cache, true); root != nil {
        defer root.Close()

        store(root, e.file, data)
    }

    return data, nil
}

// local returns the first verified installed or cached copy, without
// creating files, contacting a server, or trusting an unchecked file path.
func (e entry) local(apps, cache string) []byte {
    if root, err := os.OpenRoot(apps); err == nil {
        data := e.read(root)

        root.Close()

        if data != nil {
            return data
        }
    }

    root := openCache(cache, false)

    if root == nil {
        return nil
    }

    defer root.Close()

    return e.read(root)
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

        reportProgress(req.Context(), Progress{Phase: "Downloading", Total: e.size})

        reader := &progressReader{reader: response.Body, context: req.Context(), total: e.size}

        return e.verify(reader)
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

// Describe returns the package pin, its optional archive listing date and
// verified local bytes for the launcher. Missing files never trigger a download.
func Describe(apps, name string) (archive Archive, size int64, recorded string, ok bool) {
    item, ok := entries[name]

    if !ok {
        return Archive{}, 0, "", false
    }

    cache, _ := os.UserCacheDir()
    archive = Archive{
        Name:   item.file,
        Member: item.member,
        Data:   item.local(apps, cache),
    }

    return archive, item.size, item.recorded, true
}
