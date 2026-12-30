package catalog

import (
    "context"
    "io"
    "time"
)

// Progress describes actual archive transfer and verification, not an
// estimated launch percentage.
type Progress struct {
    Phase           string
    Received, Total int64
}

// progressKey identifies the archive progress callback in a load context.
type progressKey struct{}

// LoadWithProgress loads the same pinned original archive as Load. The
// callback receives verified cache hits or bounded HTTP transfer progress.
func LoadWithProgress(ctx context.Context, apps, name string, notify func(Progress)) (Archive, error) {
    if notify == nil {
        return Load(ctx, apps, name)
    }

    return Load(context.WithValue(ctx, progressKey{}, notify), apps, name)
}

// reportProgress is a no-op for ordinary catalog callers.
func reportProgress(ctx context.Context, value Progress) {
    if notify, ok := ctx.Value(progressKey{}).(func(Progress)); ok {
        notify(value)
    }
}

// progressReader reports only received bytes and throttles persistent
// notifications while still delivering the final byte count.
type progressReader struct {
    reader          io.Reader
    context         context.Context
    received, total int64
    last            time.Time
}

// Read preserves ordinary bounded reader semantics and emits real progress.
func (r *progressReader) Read(p []byte) (int, error) {
    const interval = 200 * time.Millisecond

    if err := r.context.Err(); err != nil {
        return 0, err
    }

    n, err := r.reader.Read(p)
    r.received += int64(n)

    if n > 0 && (time.Since(r.last) >= interval || err != nil || r.received >= r.total) {
        reportProgress(r.context, Progress{Phase: "Downloading", Received: r.received, Total: r.total})

        r.last = time.Now()
    }

    return n, err
}
